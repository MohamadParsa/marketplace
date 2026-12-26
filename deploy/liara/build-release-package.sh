#!/usr/bin/env bash
set -euo pipefail

surface=${1:?surface required}
commit=${2:?commit required}
output_dir=${3:?output directory required}
case "$surface" in storefront|backoffice) ;; *) exit 2 ;; esac
[[ "$commit" =~ ^[0-9a-f]{40}$ ]]

repo=$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)
cd "$repo"
[[ $(git rev-parse HEAD) == "$commit" ]]
package_dir=$(mktemp -d)
api_container=''
cleanup() {
  if [[ -n "$api_container" ]]; then docker rm "$api_container" >/dev/null; fi
  rm -rf -- "$package_dir"
}
trap cleanup EXIT

app="apps/$surface-web"
npm --prefix "$app" ci --no-audit --no-fund
case "$surface" in
  storefront) VITE_CATALOG_ONLY=false VITE_PDP_ADD_TO_CART=true npm --prefix "$app" run build ;;
  backoffice) VITE_BACKOFFICE_REVIEW_LABELS=false npm --prefix "$app" run build ;;
esac

mkdir -p "$package_dir"/{bin,web,data,deploy/liara}
cp -R "$app/build/." "$package_dir/web/"
find "$package_dir/web/assets" -type f \( -name '*.js' -o -name '*.css' \) \
  -exec sh -c 'for f do gzip -n -9 -c "$f" > "$f.gz" || exit; done' sh {} +
printf '{"commit":"%s","surface":"%s","mode":"full"}\n' "$commit" "$surface" > "$package_dir/web/release.json"

api_image="cherriva:release-api-$commit"
DOCKER_BUILDKIT=1 docker build --platform linux/amd64 --target api \
  --file deploy/liara/Dockerfile --tag "$api_image" .
api_container=$(docker create --platform linux/amd64 "$api_image")
for binary in server migrate bootstrap-admin catalog-import catalog-curate home-sections-import geography-import; do
  docker cp "$api_container:/$binary" "$package_dir/bin/$binary"
  strip --strip-debug "$package_dir/bin/$binary"
done

cp -R db/migrations "$package_dir/migrations"
cp data/iran-geography/iran-provinces-cities.json "$package_dir/data/"
if [[ "$surface" == backoffice ]]; then
  docker cp "$api_container:/category-product-seo-import" "$package_dir/bin/category-product-seo-import"
  cp data/catalog-updates/category-product-seo-templates.json "$package_dir/data/"
fi
cp deploy/liara/{Dockerfile.runtime,start-server.sh,"$surface.json"} "$package_dir/deploy/liara/"

# Export the prepared Alpine filesystem so Liara can assemble the image offline.
DOCKER_BUILDKIT=1 docker build --platform linux/amd64 --target runtime-base \
  --file deploy/liara/Dockerfile --output "type=tar,dest=$package_dir/runtime-base.tar" .

# Test the artifact's runtime context before preserving it for the deploy job.
runtime_image="cherriva:release-$surface-$commit"
runtime_user=app
if [[ "$surface" == backoffice ]]; then runtime_user=root; fi
docker build --platform linux/amd64 --file "$package_dir/deploy/liara/Dockerfile.runtime" \
  --build-arg "WEB_SURFACE=$surface" --build-arg "RUNTIME_USER=$runtime_user" --tag "$runtime_image" "$package_dir"
bash deploy/liara/smoke-image.sh "$runtime_image" "$surface" "$commit"

mkdir -p "$output_dir"
# Keep executable bits on the Go programs through the Actions artifact upload.
tar -czf "$output_dir/release-$surface.tar.gz" -C "$package_dir" .
