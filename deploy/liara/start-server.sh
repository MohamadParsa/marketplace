#!/bin/sh
set -eu

if [ "$(id -u)" -ne 0 ]; then
  exec /usr/local/bin/server
fi

case "${WEB_SURFACE:-}" in
  storefront)
    log_dir=/var/lib/cherriva/operation-logs
    mount_dir=$log_dir
    ;;
  backoffice)
    log_dir=/catalog-cache/operation-logs
    mount_dir=/catalog-cache
    export LOG_MAX_MB=400
    ;;
  *)
    printf 'Root startup is reserved for initializing storefront and backoffice log storage.\n' >&2
    exit 1
    ;;
esac

if [ -L "$mount_dir" ] || [ -L "$log_dir" ] ||
  ! awk -v path="$mount_dir" '$5 == path { mounted = 1 } END { exit !mounted }' /proc/self/mountinfo; then
  printf 'The operation log directory requires its configured disk.\n' >&2
  exit 1
fi

mkdir -p -m 0700 "$log_dir"
chown app:app "$log_dir"
chmod 0700 "$log_dir"
for file in "$log_dir"/.writer.lock "$log_dir"/*.jsonl; do
  [ -f "$file" ] && [ ! -L "$file" ] || continue
  case "${file##*/}" in
    .writer.lock) ;;
    *) printf '%s\n' "${file##*/}" | grep -Eq '^(technical|integration|business|security|behavior)-[0-9]{8}-[a-f0-9]{32}-[0-9]+\.jsonl$' || continue ;;
  esac
  chown app:app "$file"
  chmod 0600 "$file"
done
export OPERATION_LOG_DIR="$log_dir"
exec su-exec app:app /usr/local/bin/server
