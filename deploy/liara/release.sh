#!/usr/bin/env bash
set -euo pipefail

usage() {
  printf '%s\n' 'Usage: bash deploy/liara/release.sh [storefront|backoffice|all] [--build-only]'
}

target=storefront
case ${1:-} in
  storefront|backoffice|all) target=$1; shift ;;
  -h|--help) usage; exit 0 ;;
esac
build_only=false
if [[ ${1:-} == --build-only ]]; then
  build_only=true
  shift
fi
if [[ $# != 0 ]]; then
  usage >&2
  exit 2
fi

repo=$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)
git -C "$repo" fetch origin main
main=$(git -C "$repo" rev-parse FETCH_HEAD)
main_short=${main:0:7}
release_dir=$(mktemp -d "${TMPDIR:-/tmp}/marketplace-liara.XXXXXX")
source_dir="$release_dir/source"
cleanup() {
  if [[ -d "$source_dir" ]]; then
    git -C "$repo" worktree remove --force "$source_dir" || return
  fi
  rm -rf -- "$release_dir"
}
trap cleanup EXIT
git -C "$repo" worktree add --detach "$source_dir" "$main"

store_message="$main_short catalog-only storefront"
if [[ $target != backoffice && ! -d "$source_dir/apps/api/cmd/catalog-preview" ]]; then
  # این تغییر قبلاً روی لیارا منتشر شده و هنوز محلی است.
  overlay=0d28fe0f2f638afaf8159e1a12bcc2261a4fe82d
  if ! git -C "$repo" cat-file -e "$overlay^{commit}" 2>/dev/null; then
    printf '%s\n' "Missing local catalog-only commit ${overlay:0:7}; use the checkout that contains it." >&2
    exit 1
  fi
  if ! git -C "$source_dir" cherry-pick --no-commit "$overlay"; then
    printf '%s\n' 'The catalog-only commit conflicts with main; resolve it before deploying.' >&2
    exit 1
  fi
  store_message="$main_short + ${overlay:0:7} catalog-only storefront"
fi

build() {
  local surface=$1 command=$2 binary=$3 runtime_env=$4
  local bundle="$release_dir/$surface/bundle"
  local web="$source_dir/apps/$surface-web"
  mkdir -p "$bundle/app" "$bundle/usr/local/bin"
  (
    cd "$web"
    npm ci --no-audit --no-fund
    npm run lint
    if [[ $surface == storefront ]]; then
      VITE_CATALOG_ONLY=true npm run build
      test -f build/45359425.txt
      test ! -s build/45359425.txt
    else
      npm run build
    fi
  )
  cp -R "$web/build" "$bundle/app/$surface"
  local ca_file
  for ca_file in /etc/ssl/cert.pem /etc/ssl/certs/ca-certificates.crt; do
    if [[ -r $ca_file ]]; then
      mkdir -p "$bundle/etc/ssl/certs"
      cp -L "$ca_file" "$bundle/etc/ssl/certs/ca-certificates.crt"
      break
    fi
  done
  (
    cd "$source_dir/apps/api"
    go test "./cmd/$command" ./internal/transport/http
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -tags timetzdata \
      -ldflags='-s -w' -o "$bundle/usr/local/bin/$binary" "./cmd/$command"
  )
  cat > "$release_dir/$surface/Dockerfile" <<EOF
FROM alpine:3.22
COPY bundle/ /
USER 65532:65532
ENV PORT=8080 WEB_ROOT=/app/$surface $runtime_env
EXPOSE 8080
CMD ["/usr/local/bin/$binary"]
EOF
}

liara_cli() {
  if command -v liara >/dev/null 2>&1; then
    liara "$@"
  else
    npx --yes --package @liara/cli@9.7.0 liara "$@"
  fi
}

deploy() {
  local surface=$1 app=$2 domain=$3 message=$4
  shift 4
  local package="$release_dir/$surface"
  local asset html health
  asset=$(grep -Eo '/assets/index-[A-Za-z0-9_-]+\.js' "$package/bundle/app/$surface/index.html")
  liara_cli deploy --path "$package" --app "$app" --platform docker --port 8080 \
    --message "$message" --no-app-logs "$@"
  local attempt
  for ((attempt=1; attempt<=20; attempt++)); do
    if html=$(curl -fsS --max-time 8 "$domain/") && [[ $html == *"$asset"* ]] &&
      health=$(curl -fsS --max-time 8 "$domain/health/ready") &&
      grep -Eq '"status"[[:space:]]*:[[:space:]]*"ready"' <<<"$health" &&
      curl -fsS --max-time 8 "$domain$asset" -o /dev/null; then
      printf 'Verified %s on %s (%s)\n' "$message" "$domain" "$asset"
      return
    fi
    sleep 3
  done
  printf 'Liara accepted the release, but the new build could not be verified on %s.\n' "$domain" >&2
  return 1
}

if [[ $target != backoffice ]]; then
  build storefront catalog-preview catalog-preview 'GOMEMLIMIT=290MiB GOMAXPROCS=1'
fi
if [[ $target != storefront ]]; then
  build backoffice api server 'WEB_SURFACE=backoffice APP_ENV=test'
fi
if $build_only; then
  printf 'Build verified for %s from %s. No deployment requested.\n' "$target" "$main_short"
  exit 0
fi

if [[ $target != backoffice ]]; then
  deploy storefront cherriva-store-review https://www.cherriva.ir "$store_message"
fi
if [[ $target != storefront ]]; then
  deploy backoffice marketplace-bo-review https://backoffice.cherriva.ir "$main_short backoffice review" \
    --disks catalog-import-cache:/catalog-cache
fi
