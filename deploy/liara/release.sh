#!/usr/bin/env bash
set -euo pipefail

usage() {
  printf '%s\n' 'Usage: bash deploy/liara/release.sh [storefront|backoffice|finance|all] [--build-only]'
  printf '%s\n' '       bash deploy/liara/release.sh [storefront|backoffice] --artifact <package.tar.gz> <commit>'
}

target=storefront
case ${1:-} in
  storefront|backoffice|finance|all) target=$1; shift ;;
  -h|--help) usage; exit 0 ;;
esac
build_only=false
artifact=''
if [[ ${1:-} == --build-only ]]; then build_only=true; shift; fi
if [[ ${1:-} == --artifact ]]; then
  if $build_only || [[ $# != 3 || ! -f $2 || ! $3 =~ ^[0-9a-f]{40}$ || ( $target != storefront && $target != backoffice ) ]]; then
    usage >&2
    exit 2
  fi
  artifact=$2
  main=$3
  shift 3
fi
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
fi

repo=$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)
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
dockerfile=deploy/liara/Dockerfile
release_helpers="$source_dir/deploy/liara"
if [[ -n "$artifact" ]]; then
  if [[ $(git -C "$repo" rev-parse HEAD) != "$main" ]]; then
    printf 'Release commit does not match the workflow checkout.\n' >&2
    exit 2
  fi
  tar -xzf "$artifact" -C "$source_dir"
  node --input-type=module -e '
    import { readFileSync } from "node:fs";
    const [path, surface, commit] = process.argv.slice(1);
    const release = JSON.parse(readFileSync(path, "utf8"));
    if (release.commit !== commit || release.surface !== surface || release.mode !== "full") {
      throw new Error("Release package commit, surface or mode does not match the request");
    }
  ' "$source_dir/web/release.json" "$target" "$main"
  dockerfile=deploy/liara/Dockerfile.runtime
  release_helpers="$repo/deploy/liara"
  printf 'Source: %s; verified CI package for %s.\n' "$main" "$target"
else
  git -C "$repo" fetch origin main
  main=$(git -C "$repo" rev-parse FETCH_HEAD)
  git -C "$repo" archive "$main" \
    .dockerignore \
    apps/api apps/backoffice-web apps/finance-web apps/storefront-web \
    packages/commerce-client packages/date-controls packages/identity-client \
    docs/user-guides db/migrations data/iran-geography \
    deploy/liara/Dockerfile deploy/liara/check-env.mjs deploy/liara/start-server.sh deploy/liara/verify-release.mjs \
    deploy/liara/storefront.json deploy/liara/backoffice.json deploy/liara/finance.json \
    | tar -x -C "$source_dir"
  printf 'Source: %s (origin/main); full application, production defaults.\n' "$main"
fi

if ! $build_only; then
  liara_cli whoami
  # مقصدها پیش از اولین تغییر بررسی می‌شوند؛ secret مستقیم به validator می‌رود.
  if [[ $target == storefront || $target == all ]]; then
    liara_cli env:list --app cherriva-store-review --output json | node "$release_helpers/check-env.mjs" storefront
  fi
  if [[ $target == backoffice || $target == all ]]; then
    liara_cli env:list --app marketplace-bo-review --output json | node "$release_helpers/check-env.mjs" backoffice
  fi
  if [[ $target == finance || $target == all ]]; then
    liara_cli env:list --app marketplace-finance-review --output json | node "$release_helpers/check-env.mjs" finance
  fi
fi

publish() {
  local surface=$1 app=$2 domain=$3
  local image="cherriva:$surface-${main:0:12}"
  local deploy_options=(--no-app-logs)
  local build_args=(--build-arg "WEB_SURFACE=$surface")
  if [[ -z "$artifact" && "$surface" == storefront ]]; then
    build_args+=(--build-arg "VITE_MATOMO_SITE_ID=${VITE_MATOMO_SITE_ID:-}")
    build_args+=(--build-arg "VITE_MATOMO_MODE=${VITE_MATOMO_MODE:-}")
  fi
  if $build_only; then
    docker build --file "$source_dir/$dockerfile" \
      "${build_args[@]}" --build-arg "RELEASE_COMMIT=$main" \
      --tag "$image" "$source_dir"
    printf 'Built %s. No deployment or database changes requested.\n' "$image"
    return
  fi
  # محیط، دیتابیس، SMS و دیسک‌ها از تنظیمات برنامه در لیارا می‌آیند.
  # image پروداکشن قبل از سرویس‌دهی migrationهای نسخه را اعمال می‌کند.
  if [[ "$surface" == backoffice ]]; then
    build_args+=(--build-arg RUNTIME_USER=root)
  fi
  if [[ -n "$artifact" ]]; then
    deploy_options+=(--build-location iran)
  else
    build_args+=(--build-arg "RELEASE_COMMIT=$main")
  fi
  liara_cli deploy --path "$source_dir" --app "$app" --platform docker --port 8080 \
    --dockerfile "$dockerfile" --liara-json "deploy/liara/$surface.json" \
    "${build_args[@]}" \
    --message "${main:0:12} full $surface" "${deploy_options[@]}"
  node "$release_helpers/verify-release.mjs" "$domain" "$surface" "$main"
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
