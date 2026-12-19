#!/usr/bin/env bash
# 只在隔离的 Linux 测试机运行，必须能直接读取 Docker 容器的 cgroup v2。
# 每个样本创建全新 MySQL 卷，最后删除本脚本创建的容器、卷和网络。不会连接现有数据库。
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
test "$(uname -s)" = Linux && test -r /sys/fs/cgroup/cgroup.controllers || { echo '需要 Linux cgroup v2' >&2; exit 1; }
test "${FINSIGHT_DISPOSABLE:-}" = 1 || { echo '请在专用测试机设置 FINSIGHT_DISPOSABLE=1' >&2; exit 1; }
jar="$(realpath "${BENCH_JAR:-../backend/target/finsight-backend-0.1.0-SNAPSHOT.jar}")"
test -f "$jar"
runner="${BENCH_NODE:-node:24-alpine}"
java="${BENCH_JRE:-eclipse-temurin:17-jre-jammy}"
go="${BENCH_GO:-finsight-local:api}"
mysql="${BENCH_MYSQL:-mysql:8.4}"
rounds="${BENCH_ROUNDS:-3}"
[[ "$rounds" =~ ^[1-9]$ ]]
pdf=()
if test -n "${BENCH_PDF:-}"; then
  file="$(realpath "$BENCH_PDF")"
  test -f "$file"
  pdf=( -v "$file:/annual.pdf:ro" )
fi
for image in "$runner" "$java" "$go" "$mysql"; do docker image inspect "$image" >/dev/null; done
temp="$(mktemp -d)"
net="finsight-test-$(openssl rand -hex 8)"
dbid= appid=
clean() {
  if test -n "$appid"; then docker rm -fv "$appid" >/dev/null || true; appid=; fi
  if test -n "$dbid"; then docker rm -fv "$dbid" >/dev/null || true; dbid=; fi
}
docker network create "$net" >/dev/null
trap 'clean; docker network rm "$net" >/dev/null; rm -rf "$temp"' EXIT
trap 'exit 1' INT TERM
now() { date +%s%3N; }
# 唯一标识只由本次 docker run/create 返回。容器未运行或无法读取计数器即终止。
locate() {
  local pid group
  pid=$(docker inspect -f '{{.State.Pid}}' "$1")
  test "$pid" -gt 1
  group=$(awk -F: '/^0:/{print $3}' "/proc/$pid/cgroup")
  [[ "$group" == *"$1"* ]] || { echo '无法识别本地容器的 cgroup' >&2; return 1; }
  printf '%s %s\n' "$pid" "/sys/fs/cgroup$group"
}
snapshot() {
  local phase=$1 role=$2 pid=$3 cg=$4
  local rss usage inactive current peak anon
  rss=$(awk '/^VmRSS:/{print $2}' "/proc/$pid/status")
  usage=$(awk '/^usage_usec /{print $2}' "$cg/cpu.stat")
  inactive=$(awk '/^inactive_file /{print $2}' "$cg/memory.stat")
  anon=$(awk '/^anon /{print $2}' "$cg/memory.stat")
  current=$(cat "$cg/memory.current")
  peak=$(cat "$cg/memory.peak")
  printf '{"phase":"%s","role":"%s","rss_kib":%d,"cpu_us":%d,"current_b":%d,"anon_b":%d,"working_b":%d,"peak_b":%d}\n' \
   "$phase" "$role" "$rss" "$usage" "$current" "$anon" "$((current-inactive))" "$peak"
}
measure() {
  snapshot "$1" app "$apppid" "$appcg"
  snapshot "$1" mysql "$dbpid" "$dbcg"
}
client() {
  docker run --rm --network host --read-only --cap-drop ALL -v "$PWD/scripts/benchmark.mjs:/client.mjs:ro" \
    "${pdf[@]}" -e FINSIGHT_DISPOSABLE=1 -e "FINSIGHT_LOCAL_PORT=$port" "$runner" node /client.mjs "$@"
}
sample() {
  local kind="$1" round="$2" secret root opts start port ready apppid appcg dbpid dbcg
  printf '{"phase":"begin","kind":"%s","round":%s}\n' "$kind" "$round"
  secret="$(openssl rand -hex 32)"
  root="$(openssl rand -hex 32)"
  printf 'MYSQL_DATABASE=research\nMYSQL_USER=research\nMYSQL_PASSWORD=%s\nMYSQL_ROOT_PASSWORD=%s\nMYSQL_ROOT_HOST=localhost\n' "$secret" "$root" >"$temp/db"
  dbid=$(docker run -d --network "$net" --network-alias mysql --env-file "$temp/db" --cpus=2 --memory=900m "$mysql" \
    --character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci --innodb-buffer-pool-size=128M --max-connections=60 --binlog-expire-logs-seconds=259200)
  for _ in {1..90}; do
    if docker exec "$dbid" sh -ec 'MYSQL_PWD="$MYSQL_PASSWORD" mysql --protocol=tcp -h127.0.0.1 -u"$MYSQL_USER" research -e "SELECT 1"' >/dev/null 2>&1; then break; fi
    sleep 1
  done
  docker exec "$dbid" sh -ec 'MYSQL_PWD="$MYSQL_PASSWORD" mysql --protocol=tcp -h127.0.0.1 -u"$MYSQL_USER" research -e "SELECT 1"' >/dev/null
  read -r dbpid dbcg < <(locate "$dbid")
  opts=(--network "$net" --cpus=2 --memory=900m -p 127.0.0.1::8080 --env-file "$temp/app" --cap-drop ALL --security-opt no-new-privileges:true --read-only --tmpfs /tmp:rw,noexec,nosuid,nodev,size=128m,mode=1777)
  if test "$kind" = java; then
    cat >"$temp/app" <<ENV
SPRING_DATASOURCE_URL=jdbc:mysql://mysql:3306/research?useUnicode=true&characterEncoding=utf8&serverTimezone=Asia/Shanghai&useSSL=false&allowPublicKeyRetrieval=true
SPRING_DATASOURCE_USERNAME=research
SPRING_DATASOURCE_PASSWORD=$secret
SPRING_APPLICATION_JSON={"finsight":{"auth":{"token-secret":"$(openssl rand -hex 32)"}}}
SERVER_PORT=8080
ENV
    appid=$(docker create "${opts[@]}" -v "$jar:/application.jar:ro" "$java" java -Xmx420m -jar /application.jar --finsight.filing-router.enabled=false --finsight.market.tushare.enabled=false)
  else
    cat >"$temp/app" <<ENV
FINSIGHT_DB_ADDR=mysql:3306
FINSIGHT_DB_NAME=research
FINSIGHT_DB_USER=research
FINSIGHT_DB_PASSWORD=$secret
FINSIGHT_REGISTRATION=true
ENV
    appid=$(docker create "${opts[@]}" "$go")
  fi
  start=$(now)
  docker start "$appid" >/dev/null
  port=$(docker port "$appid" 8080/tcp | awk -F: '/^127.0.0.1:/{print $2}')
  [[ "$port" =~ ^[0-9]+$ ]]
  ready=
  for _ in {1..900}; do
    if curl -fs --max-time 2 "http://127.0.0.1:$port/api/filings" | grep -q '600519'; then ready=$(now); break; fi
    sleep 0.05
  done
  test -n "$ready" || { echo "$kind 接口未能就绪" >&2; return 1; }
  printf '{"phase":"ready","ms":%d}\n' "$((ready-start))"
  read -r apppid appcg < <(locate "$appid")
  sleep 8
  measure idle
  client
  measure loaded
  if test "${#pdf[@]}" -gt 0; then client pdf /annual.pdf; measure pdf; fi
  client concurrent
  measure concurrent_end
  clean
}
for ((i=1;i<=rounds;i++)); do
  if (( i % 2 )); then sample java "$i"; sample go "$i"; else sample go "$i"; sample java "$i"; fi
done
