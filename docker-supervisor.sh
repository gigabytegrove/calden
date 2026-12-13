#!/bin/bash
set -Eeuo pipefail
umask 077

fail() { echo "Calden startup: $*" >&2; exit 1; }
[[ "$(id -u)" == 0 ]] || fail "The container supervisor must start as root; both services drop privileges."
export CALDEN_DATA_DIR="${CALDEN_DATA_DIR:-/data}"
export CALDEN_DB_NAME="${CALDEN_DB_NAME:-calden}"
export CALDEN_DB_USER="${CALDEN_DB_USER:-calden}"
[[ "${CALDEN_DB_HOST:-127.0.0.1}" == 127.0.0.1 || "${CALDEN_DB_HOST:-}" == localhost ]] ||
    fail "Remove the legacy external CALDEN_DB_HOST setting before starting the single-container image."
[[ "${CALDEN_DB_PORT:-5432}" == 5432 ]] || fail "The internal PostgreSQL port is 5432."
[[ -z "${CALDEN_DATABASE_URL:-}" ]] || fail "Remove the external CALDEN_DATABASE_URL setting."
[[ "${PGDATA:-}" == /var/lib/postgresql/data ]] || fail "Unexpected PostgreSQL data directory."
export CALDEN_DB_HOST=127.0.0.1 CALDEN_DB_PORT=5432 CALDEN_DB_SSLMODE=disable

install -d -m 0700 -o calden -g calden "$CALDEN_DATA_DIR"
password_file="${CALDEN_DB_PASSWORD_FILE:-/run/calden-secrets/db-password}"
if [[ ! -s "$password_file" ]]; then
    [[ "$password_file" == /run/calden-secrets/db-password ]] ||
        fail "Configured legacy credential file is missing or empty."
    [[ ! -s "$PGDATA/PG_VERSION" ]] ||
        fail "Existing PostgreSQL cluster has no credential file; restore the original credentials."
    install -d -m 0700 -o calden -g calden /run/calden-secrets
    tmp="$(mktemp /run/calden-secrets/.db-password.XXXXXX)"
    if [[ -n "${CALDEN_DB_PASSWORD:-}" ]]; then
        printf '%s' "$CALDEN_DB_PASSWORD" > "$tmp"
    else
        head -c 48 /dev/urandom | base64 | tr -d '\n' > "$tmp"
    fi
    chmod 0600 "$tmp"
    chown calden:calden "$tmp"
    mv -f "$tmp" "$password_file"
fi
su-exec calden test -r "$password_file" || fail "Calden cannot read the database credential file."
password="$(cat "$password_file")"
[[ -n "$password" ]] || fail "Empty PostgreSQL password."
export CALDEN_DB_PASSWORD_FILE="$password_file"
unset CALDEN_DB_PASSWORD POSTGRES_PASSWORD_FILE POSTGRES_PASSWORD POSTGRES_HOST_AUTH_METHOD
if [[ -s "$PGDATA/PG_VERSION" ]]; then
    [[ "$(cat "$PGDATA/PG_VERSION")" == 17 ]] || fail "Only PostgreSQL 17 data is supported."
fi

pg_pid=""
app_pid=""
cleanup() {
    local rc=$?
    trap - EXIT
    trap '' TERM INT
    if [[ -n "$app_pid" ]]; then
        kill -TERM "$app_pid" 2>/dev/null || true
        wait "$app_pid" 2>/dev/null || true
    fi
    if [[ -n "$pg_pid" ]]; then
        kill -INT "$pg_pid" 2>/dev/null || true
        wait "$pg_pid" 2>/dev/null || true
    fi
    exit "$rc"
}
trap cleanup EXIT
trap 'exit 0' TERM INT

echo "Calden: starting private PostgreSQL 17."
POSTGRES_USER="$CALDEN_DB_USER" POSTGRES_DB="$CALDEN_DB_NAME" \
POSTGRES_PASSWORD="$password" POSTGRES_INITDB_ARGS="--auth-host=scram-sha-256 --auth-local=scram-sha-256" \
    /usr/local/bin/docker-entrypoint.sh postgres \
    -c listen_addresses=127.0.0.1 -c port=5432 &
pg_pid=$!

ready=0
for ((attempt=0; attempt<180; attempt++)); do
    kill -0 "$pg_pid" 2>/dev/null || fail "PostgreSQL exited during startup."
    if PGPASSWORD="$password" PGCONNECT_TIMEOUT=2 psql -X -w \
        -h 127.0.0.1 -p 5432 -U "$CALDEN_DB_USER" -d "$CALDEN_DB_NAME" \
        -Atqc 'SELECT 1' >/dev/null 2>&1; then
        ready=1
        break
    fi
    sleep 1
done
unset password
[[ "$ready" == 1 ]] || fail "Authenticated database readiness check timed out."

echo "Calden: starting application."
su-exec calden /app/docker-entrypoint.sh "$@" &
app_pid=$!
set +e
wait -n "$app_pid" "$pg_pid"
rc=$?
set -e
echo "Calden: a required service exited (status $rc); stopping container." >&2
exit 1
