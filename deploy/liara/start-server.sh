#!/bin/sh
set -eu

if [ "$(id -u)" -ne 0 ]; then
  exec /usr/local/bin/server
fi

if [ "${WEB_SURFACE:-}" != backoffice ]; then
  printf 'Root startup is reserved for initializing the backoffice log directory.\n' >&2
  exit 1
fi

log_dir=/catalog-cache/operation-logs
if [ -L /catalog-cache ] || [ -L "$log_dir" ] ||
  ! awk '$5 == "/catalog-cache" { mounted = 1 } END { exit !mounted }' /proc/self/mountinfo; then
  printf 'The backoffice log directory requires the catalog-cache disk.\n' >&2
  exit 1
fi

mkdir -p -m 0700 "$log_dir"
chown app:app "$log_dir"
chmod 0700 "$log_dir"
export OPERATION_LOG_DIR="$log_dir" LOG_MAX_MB=400
exec su-exec app:app /usr/local/bin/server
