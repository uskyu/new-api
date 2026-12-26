#!/usr/bin/env bash
# Disposable GitHub-hosted CI service only. Never accept a deployment DSN.
set -euo pipefail
[[ ${GITHUB_ACTIONS:-} == true && ${RUNNER_ENVIRONMENT:-} == github-hosted ]]
[[ ${MYSQL_SERVICE_ID:-} =~ ^[0-9a-f]{12,64}$ ]]
[[ $(git -C _first-risk rev-parse HEAD) == 6b622f7e3111435377f35cfdba83ddf4ab3d248e ]]
work=$(mktemp -d "${RUNNER_TEMP}/risk-upgrade.XXXXXX")
mysql_ci() { docker exec -i "$MYSQL_SERVICE_ID" mysql -uroot -NB "$@"; }
version=$(mysql_ci -e 'SELECT VERSION()')
printf 'MySQL version: %s\n' "$version"
[[ $version == 8.2.* ]]
mysql_ci -e 'CREATE DATABASE risk_upgrade CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci'
sql() { mysql_ci risk_upgrade -e "$1"; }
# Only the API is exercised. A small isolated embed keeps this test independent
# of the web build and is never published or used for the deliverable image.
for src in _first-risk .; do
  mkdir -p "$src/web/dist"
  if [[ ! -e $src/web/dist/index.html ]]; then printf '%s\n' 'API startup check' > "$src/web/dist/index.html"; fi
done
go -C _first-risk build -o "$work/first" .
go build -o "$work/candidate" .
export SQL_DSN='root:@tcp(127.0.0.1:3306)/risk_upgrade?charset=utf8mb4&parseTime=true&loc=Local'
export PORT=33791 BATCH_UPDATE_ENABLED=true UPDATE_TASK=false NODE_TYPE=master
unset LOG_SQL_DSN REDIS_CONN_STRING
pid=''
stop() {
  if [[ -n "$pid" ]]; then
    kill -TERM "$pid" 2>/dev/null || true
    local rc=0
    wait "$pid" || rc=$?
    pid=''
    if [[ $rc != 0 && $rc != 143 ]]; then return "$rc"; fi
  fi
}
trap stop EXIT
start() {
  local tag=$1 binary=$2 start_ms
  start_ms=$(date +%s%3N)
  "$work/$binary" --log-dir "$work/$tag" >"$work/$tag.log" 2>&1 &
  pid=$!
  for _ in {1..120}; do
    if ! kill -0 "$pid" 2>/dev/null; then break; fi
    if curl --max-time 1 -fs http://127.0.0.1:33791/api/status | jq -e '.success == true' >/dev/null; then
      printf '%s ready in %d ms\n' "$tag" "$(( $(date +%s%3N) - start_ms ))"
      return 0
    fi
    sleep 0.25
  done
  tail -n 40 "$work/$tag.log" >&2
  return 1
}
schema() {
  for t in top_ups users logs user_ip_records user_ban_batches redemptions; do
    sql "SHOW CREATE TABLE $t" | sed -E 's/ AUTO_INCREMENT=[0-9]+//g'
  done
}
start old first
sql "INSERT INTO top_ups(user_id,trade_no,status,amount) VALUES (7,'fixture-old','pending',10)"
sql "INSERT INTO logs(user_id,request_id,ip,created_at,type) VALUES (7,'fixture-log','192.0.2.7',1700000000,2)"
schema > "$work/before.sql"
grep -q 'idx_top_ups_user_status' "$work/before.sql"
grep -q '`status` varchar(191)' "$work/before.sql"
stop
for phase in upgrade restart rollback; do
  if [[ $phase == rollback ]]; then start "$phase" first; else start "$phase" candidate; fi
  schema > "$work/$phase.sql"
  diff -u "$work/before.sql" "$work/$phase.sql"
  [[ $(sql "SELECT COUNT(*) FROM logs WHERE request_id='fixture-log' AND ip='192.0.2.7'") == 1 ]]
  [[ $(sql 'SELECT COUNT(*) FROM user_ip_records') == 0 ]]
  if [[ $phase == upgrade ]]; then
    [[ $(sql "SELECT status FROM top_ups WHERE trade_no='fixture-old'") == pending ]]
    sql "UPDATE top_ups SET status='success' WHERE trade_no='fixture-old'"
    sql "INSERT INTO top_ups(user_id,trade_no,status,amount) VALUES (8,'fixture-new','success',20)"
  else
    [[ $(sql "SELECT SUM(amount) FROM top_ups WHERE status='success'") == 30 ]]
  fi
  if [[ $phase == rollback ]]; then
    sql "UPDATE top_ups SET complete_time=789 WHERE trade_no='fixture-new'"
    [[ $(sql "SELECT complete_time FROM top_ups WHERE trade_no='fixture-new'") == 789 ]]
  fi
  stop
  if [[ $phase != rollback ]]; then grep -q 'shutdown complete' "$work/$phase.log"; fi
done
printf '%s\n' 'First risk -> candidate -> restart -> rollback: unchanged DDL, both orders retained, no IP backfill.'
