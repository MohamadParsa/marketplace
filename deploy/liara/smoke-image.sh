#!/usr/bin/env bash
set -euo pipefail
# فقط کانتینر ایزوله CI با fixture؛ هرگز برای داده یا دامنه واقعی اجرا نشود.
image=${1:?image required}
surface=${2:?surface required}
commit=${3:?commit required}
script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
run_options=(--env APP_ENV=test --env STOREFRONT_PUBLIC_BASE_URL=http://localhost:8080)
log_dir=''
if [[ "$surface" == backoffice && $(docker image inspect --format '{{.Config.User}}' "$image") == root ]]; then
  run_options+=(--mount type=volume,target=/catalog-cache --env OPERATION_LOG_DIR=/tmp/old-backoffice-logs --env LOG_MAX_MB=64)
  log_dir=/catalog-cache/operation-logs
fi
container=$(docker run --detach --rm --publish 127.0.0.1::8080 "${run_options[@]}" "$image")
trap 'docker stop "$container" >/dev/null' EXIT
port=$(docker port "$container" 8080/tcp)
node "$script_dir/verify-release.mjs" "http://$port" "$surface" "$commit"
python3 "$script_dir/../../tests/security/a01_local_fixture_gate.py" "http://$port"
docker exec --user app "$container" sh -ec '
  log_dir=${1:-$OPERATION_LOG_DIR}
  test -w "$log_dir"
  test -f "$log_dir/.writer.lock"
  test -x /usr/local/bin/geography-import
  test -d /app/migrations
  if [ -n "$1" ]; then
    test "$(stat -c "%u:%a" "$log_dir")" = "$(id -u):700"
    test "$(stat -c "%u:%a" /catalog-cache)" = "0:755"
    grep -Eq "^Uid:[[:space:]]+$(id -u)[[:space:]]" /proc/1/status
    tr "\000" "\n" < /proc/1/environ | grep -Fxq "OPERATION_LOG_DIR=$log_dir"
    tr "\000" "\n" < /proc/1/environ | grep -Fxq "LOG_MAX_MB=400"
  fi
' verify-logging "$log_dir"
docker exec --user app "$container" geography-import -file /app/data/iran-provinces-cities.json -validate-only
