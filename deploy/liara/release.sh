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
if [[ ${1:-} == --build-only ]]; then build_only=true; shift; fi
if [[ $# != 0 ]]; then usage >&2; exit 2; fi

liara_cli() { npx --yes --package @liara/cli@9.7.0 liara "$@"; }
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
release_dir=$(mktemp -d "${TMPDIR:-/tmp}/marketplace-liara.XXXXXX")
# تنها پوشه‌ای که همین اجرا ساخته پاک می‌شود؛ checkout و worktreeها دست نمی‌خورند.
trap 'rm -rf -- "$release_dir"' EXIT
source_dir="$release_dir/source"
mkdir "$source_dir"
git -C "$repo" archive "$main" | tar -x -C "$source_dir"
printf 'Source: %s (origin/main); full application, production defaults.\n' "$main"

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
  # خروجی credentialها مستقیم به validator می‌رود؛ در ترمینال یا فایل نوشته نمی‌شود.
  liara_cli env:list --app "$app" --output json | node "$source_dir/deploy/liara/check-env.mjs" "$surface"
  # محیط، دیتابیس، SMS و دیسک‌ها از تنظیمات برنامه در لیارا می‌آیند.
  # این فرمان migration اجرا نمی‌کند و APP_ENV=test را تزریق نمی‌کند.
  liara_cli deploy --path "$source_dir" --app "$app" --platform docker --port 8080 \
    --dockerfile deploy/liara/Dockerfile --liara-json deploy/liara/liara.json \
    --build-arg "WEB_SURFACE=$surface" --build-arg "RELEASE_COMMIT=$main" \
    --message "${main:0:12} full $surface" --no-app-logs
  node "$source_dir/deploy/liara/verify-release.mjs" "$domain" "$surface" "$main"
}

if [[ $target != backoffice ]]; then
  publish storefront cherriva-store-review https://www.cherriva.ir
fi
if [[ $target != storefront ]]; then
  publish backoffice marketplace-bo-review https://backoffice.cherriva.ir
fi
