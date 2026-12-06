#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
DIST="$(realpath -e "$1")"
WORK="$(mktemp -d)"
APP="calden-release-gate-$BASHPID"
DB="$APP-db"
VOL="$APP-data"
PROXY_PID=""
URL=http://127.0.0.1:18787
BASE=ghcr.io/gigabytegrove/calden@sha256:ec03d7912aba7577f9f0964e4748268fc163009153f780f3587fe8a16ed75470
cleanup() {
  rc=$?
  trap - EXIT
  if ((rc)); then docker logs "$APP" 2>&1 || true; cat "$WORK/proxy.log" || true; fi
  [[ -z "$PROXY_PID" ]] || kill "$PROXY_PID" 2>/dev/null || true
  docker rm -f "$APP" "$DB" >/dev/null 2>&1 || true
  docker volume rm "$VOL" >/dev/null 2>&1 || true
  rm -rf "$WORK"
  exit "$rc"
}
trap cleanup EXIT
openssl req -x509 -nodes -newkey rsa:2048 -days 1 -subj /CN=api.github.com -addext subjectAltName=DNS:api.github.com,DNS:github.com -keyout "$WORK/key.pem" -out "$WORK/ca.pem" >/dev/null 2>&1
chmod 0644 "$WORK/ca.pem"
python3 "$ROOT/scripts/release/fixture-152.py" "$DIST" "$WORK/ca.pem" "$WORK/key.pem" > "$WORK/proxy.log" 2>&1 &
PROXY_PID=$!
curl --retry 10 --retry-connrefused --retry-delay 1 --cacert "$WORK/ca.pem" --proxy http://127.0.0.1:18443 -fsS https://api.github.com/repos/gigabytegrove/calden/releases/latest >/dev/null
PASSWORD="$(openssl rand -hex 24)"
docker run -d --name "$DB" -p 127.0.0.1:15432:5432 -e POSTGRES_USER=calden -e POSTGRES_DB=calden -e "POSTGRES_PASSWORD=$PASSWORD" postgres:17-alpine >/dev/null
ready=0
for _ in $(seq 1 60); do if docker exec "$DB" pg_isready -U calden -d calden >/dev/null 2>&1; then ready=1;break;fi;sleep 1;done
test "$ready" = 1
docker volume create "$VOL" >/dev/null
start_app(){
 docker run -d --name "$APP" --restart unless-stopped --network host -v "$VOL:/data" -v "$WORK/ca.pem:/fixture-ca.pem:ro" \
  -e CALDEN_PORT=18787 -e CALDEN_DB_HOST=127.0.0.1 -e CALDEN_DB_PORT=15432 -e CALDEN_DB_NAME=calden -e CALDEN_DB_USER=calden \
  -e "CALDEN_DB_PASSWORD=$PASSWORD" -e CALDEN_DB_SSLMODE=disable -e HTTPS_PROXY=http://127.0.0.1:18443 \
  -e NO_PROXY=127.0.0.1,localhost -e SSL_CERT_FILE=/fixture-ca.pem "$1" >/dev/null
}
wait_version(){
  local expected="$1"
  for _ in $(seq 1 150);do
    if curl -fsS --max-time 4 "$URL/api/health" 2>/dev/null | jq -e --arg v "$expected" '.ok and .version==$v' >/dev/null;then return;fi
    sleep 2
  done
  return 1
}
start_app "$BASE"
wait_version 1.5.1
ADMIN="$(openssl rand -hex 24)"
TOKEN="$(jq -n --arg p "$ADMIN" '{household_name:"Release Gate",timezone:"America/New_York",display_name:"Test Admin",username:"testadmin",password:$p,starter_calendars:["family","bills"]}' | curl -fsS -H 'Content-Type: application/json' --data-binary @- "$URL/api/setup" | jq -er .token)"
unset ADMIN
AUTH=(-H "Authorization: Bearer $TOKEN")
curl -fsS "${AUTH[@]}" "$URL/api/system/update" | jq -e '.available and .latest.version=="1.5.2"'
curl -fsS "${AUTH[@]}" -H 'Content-Type: application/json' -d '{"version":"1.5.2"}' "$URL/api/system/update/install" | jq -e '.state=="preparing"'
wait_version 1.5.2
curl -fsS "${AUTH[@]}" "$URL/api/system/update/status" | jq -e '.state=="completed" and .version=="1.5.2"'
curl -fsS "${AUTH[@]}" "$URL/api/settings/general" | jq -e '.household_name=="Release Gate"'
docker exec "$DB" psql -v ON_ERROR_STOP=1 -U calden -d calden -c "CREATE TABLE release_gate_fixture(value text); INSERT INTO release_gate_fixture VALUES('snapshot');"
docker exec "$APP" sh -ec 'mkdir -p /data/uploads; printf "snapshot" > /data/uploads/release-gate.txt'
curl -fsS --max-time 180 "${AUTH[@]}" "$URL/api/system/backup/download" -o "$WORK/backup.tar.gz"
docker exec "$DB" psql -v ON_ERROR_STOP=1 -U calden -d calden -c "UPDATE release_gate_fixture SET value='changed';"
docker exec "$APP" sh -ec 'printf "changed" > /data/uploads/release-gate.txt'
curl -fsS --max-time 180 "${AUTH[@]}" -F "backup=@$WORK/backup.tar.gz" "$URL/api/system/backup/restore" | jq -e '.staged==true'
docker exec "$APP" test -f /data/.calden-restore-v2-pending.tar.gz
curl -fsS "${AUTH[@]}" -X POST "$URL/api/system/restart" | jq -e '.restarting==true'
restored=0
for _ in $(seq 1 150); do
  if curl -fsS --max-time 4 "${AUTH[@]}" "$URL/api/system/backup/status" 2>/dev/null | jq -e '.pending==false and .last.status=="success"' >/dev/null;then restored=1;break;fi
  sleep 2
done
test "$restored" = 1
test "$(docker exec "$APP" cat /data/uploads/release-gate.txt)" = snapshot
test "$(docker exec "$DB" psql -At -U calden -d calden -c 'SELECT value FROM release_gate_fixture')" = snapshot
echo "PASS: actual in-app update and complete restore on legacy image"
curl -fsS "${AUTH[@]}" -X POST "$URL/api/system/update/rollback" | jq -e '.state=="restarting"'
wait_version 1.5.1
curl -fsS "${AUTH[@]}" "$URL/api/settings/general" | jq -e '.household_name=="Release Gate"'
docker rm -f "$APP" >/dev/null
start_app ghcr.io/gigabytegrove/calden:1.5.2-amd64
wait_version 1.5.2
curl -fsS "${AUTH[@]}" "$URL/api/settings/general" | jq -e '.household_name=="Release Gate"'
test "$(docker exec "$APP" cat /data/uploads/release-gate.txt)" = snapshot
echo "PASS: actual rollback and versioned replacement image preserve household database and attachments"
