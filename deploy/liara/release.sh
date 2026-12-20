#!/usr/bin/env bash
set -euo pipefail

usage() {
  printf '%s\n' 'Usage: bash deploy/liara/release.sh [storefront|backoffice|finance|all] [--build-only]'
}

target=storefront
case ${1:-} in
  storefront|backoffice|finance|all) target=$1; shift ;;
  -h|--help) usage; exit 0 ;;
esac
build_only=false
if [[ ${1:-} == --build-only ]]; then build_only=true; shift; fi
if [[ $# != 0 ]]; then usage >&2; exit 2; fi

liara_cli() {
  if [[ -n ${LIARA_API_TOKEN:-} ]]; then
    npx --yes --package @liara/cli@9.7.0 liara "$@" --api-token "$LIARA_API_TOKEN"
  else
    npx --yes --package @liara/cli@9.7.0 liara "$@"
  fi
}
command -v node >/dev/null
command -v npm >/dev/null
if $build_only; then
  docker info >/dev/null
else
  # احراز هویت پیش از دریافت و بسته‌بندی سورس؛ هیچ secret چاپ نمی‌شود.
  liara_cli whoami
fi

repo=$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)
git -C "$repo" fetch origin main
main=$(git -C "$repo" rev-parse FETCH_HEAD)
temp_root=$(cd "${TMPDIR:-/tmp}" && pwd -P)
release_dir=$(mktemp -d "$temp_root/marketplace-liara.XXXXXX")
# تنها پوشه‌ای که همین اجرا ساخته پاک می‌شود؛ checkout و worktreeها دست نمی‌خورند.
cleanup() {
  [[ "$release_dir" == "$temp_root"/marketplace-liara.* && -d "$release_dir" ]] || return
  [[ $(cd "$release_dir" && pwd -P) == "$release_dir" ]] || return
  rm -rf -- "$release_dir"
}
trap cleanup EXIT
source_dir="$release_dir/source"
mkdir "$source_dir"
# Keep the Liara upload context limited to files required by the shared Docker
# image. The repository also contains large review artifacts that are not part
# of a production build and can exceed Liara's source-size limit.
git -C "$repo" archive "$main" \
  .dockerignore \
  apps/api apps/backoffice-web apps/finance-web apps/storefront-web \
  packages/commerce-client packages/date-controls packages/identity-client \
  docs/user-guides db/migrations data/iran-geography \
  deploy/liara/Dockerfile deploy/liara/check-env.mjs deploy/liara/verify-release.mjs \
  deploy/liara/storefront.json deploy/liara/backoffice.json deploy/liara/finance.json \
  | tar -x -C "$source_dir"
printf 'Source: %s (origin/main); full application, production defaults.\n' "$main"

if ! $build_only; then
  # مقصدها پیش از اولین تغییر بررسی می‌شوند؛ secret مستقیم به validator می‌رود.
  if [[ $target == storefront || $target == all ]]; then
    liara_cli env:list --app cherriva-store-review --output json | node "$source_dir/deploy/liara/check-env.mjs" storefront
  fi
  if [[ $target == backoffice || $target == all ]]; then
    liara_cli env:list --app marketplace-bo-review --output json | node "$source_dir/deploy/liara/check-env.mjs" backoffice
  fi
  if [[ $target == finance || $target == all ]]; then
    liara_cli env:list --app marketplace-finance-review --output json | node "$source_dir/deploy/liara/check-env.mjs" finance
  fi
fi

publish() {
  local surface=$1 app=$2 domain=$3
  local image="cherriva:$surface-${main:0:12}"
  if $build_only; then
    docker build --file "$source_dir/deploy/liara/Dockerfile" \
      --build-arg "WEB_SURFACE=$surface" --build-arg "RELEASE_COMMIT=$main" \
      --tag "$image" "$source_dir"
    printf 'Built %s. No deployment or database changes requested.\n' "$image"
    return
  fi
  # محیط، دیتابیس، SMS و دیسک‌ها از تنظیمات برنامه در لیارا می‌آیند.
  # image پروداکشن قبل از سرویس‌دهی migrationهای نسخه را اعمال می‌کند.
  liara_cli deploy --path "$source_dir" --app "$app" --platform docker --port 8080 \
    --dockerfile deploy/liara/Dockerfile --liara-json "deploy/liara/$surface.json" \
    --build-arg "WEB_SURFACE=$surface" --build-arg "RELEASE_COMMIT=$main" \
    --message "${main:0:12} full $surface" --no-app-logs
  node "$source_dir/deploy/liara/verify-release.mjs" "$domain" "$surface" "$main"
}

if [[ $target == storefront || $target == all ]]; then
  publish storefront cherriva-store-review https://www.cherriva.ir
fi
if [[ $target == backoffice || $target == all ]]; then
  publish backoffice marketplace-bo-review https://backoffice.cherriva.ir
fi
if [[ $target == finance || $target == all ]]; then
  publish finance marketplace-finance-review https://finance.cherriva.ir
fi
