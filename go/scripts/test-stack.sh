#!/usr/bin/env bash
# 仅供本机开发和持续集成。新建一次性 MySQL 实例，退出时仅移除由本脚本创建的容器及其匿名卷。
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
dbid=
cleanup() {
  if test -n "$dbid"; then docker rm -fv "$dbid" >/dev/null; fi
}
trap cleanup EXIT
trap 'exit 1' INT TERM
export MYSQL_DATABASE=finsight_test MYSQL_USER=finsight_runner
MYSQL_PASSWORD=$(openssl rand -hex 32)
MYSQL_ROOT_PASSWORD=$(openssl rand -hex 32)
export MYSQL_PASSWORD MYSQL_ROOT_PASSWORD
dbid=$(docker run -d -p 127.0.0.1::3306 -e MYSQL_DATABASE -e MYSQL_USER -e MYSQL_PASSWORD -e MYSQL_ROOT_PASSWORD \
  -e MYSQL_ROOT_HOST=localhost mysql:8.4 --character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci)
port=$(docker port "$dbid" 3306/tcp | awk -F: '/^127.0.0.1:/{print $2}')
[[ "$port" =~ ^[0-9]+$ ]]
export FINSIGHT_DB_ADDR="127.0.0.1:$port" FINSIGHT_DB_USER="$MYSQL_USER" FINSIGHT_DB_NAME="$MYSQL_DATABASE"
export FINSIGHT_DB_PASSWORD="$MYSQL_PASSWORD" FINSIGHT_TEST_MYSQL=1
unset MYSQL_DATABASE MYSQL_USER MYSQL_PASSWORD MYSQL_ROOT_PASSWORD FINSIGHT_DB_PASSWORD_FILE FINSIGHT_DB_TLS
ready() {
  docker exec "$dbid" sh -ec 'MYSQL_PWD="$MYSQL_PASSWORD" mysql --protocol=tcp -h127.0.0.1 -u"$MYSQL_USER" "$MYSQL_DATABASE" -e "SELECT 1"' >/dev/null
}
for attempt in {1..90}; do
  if ready 2>/dev/null; then break; fi
  sleep 1
done
ready
bash scripts/check.sh "${1:-e2e}"
