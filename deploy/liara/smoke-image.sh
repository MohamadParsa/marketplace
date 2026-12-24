#!/usr/bin/env bash
set -euo pipefail
# فقط کانتینر ایزوله CI با fixture؛ هرگز برای داده یا دامنه واقعی اجرا نشود.
image=${1:?image required}
surface=${2:?surface required}
commit=${3:?commit required}
script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
container=$(docker run --detach --rm --publish 127.0.0.1::8080 --env APP_ENV=test \
  --env STOREFRONT_PUBLIC_BASE_URL=http://localhost:8080 "$image")
trap 'docker stop "$container" >/dev/null' EXIT
port=$(docker port "$container" 8080/tcp)
node "$script_dir/verify-release.mjs" "http://$port" "$surface" "$commit"
python3 "$script_dir/../../tests/security/a01_local_fixture_gate.py" "http://$port"
# لاگ رفتاری مشاهده‌شده باید در مسیر خصوصی و قابل نوشتن ثبت شده باشد.
docker exec "$container" sh -c 'test -w "$OPERATION_LOG_DIR" && test -x /usr/local/bin/geography-import && test -d /app/migrations'
docker exec "$container" geography-import -file /app/data/iran-provinces-cities.json -validate-only
