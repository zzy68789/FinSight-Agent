#!/usr/bin/env bash
# 默认检查 Go 和 React，api 模式完全不碰 Node。e2e 模式只能使用专用临时数据库。
set -euo pipefail
cd "$(dirname "$0")/.."
mode=${1:-all}
case "$mode" in
  api|all) ;;
  e2e)
    if [[ "${FINSIGHT_TEST_MYSQL:-}" != 1 || "${FINSIGHT_DB_NAME:-}" != *_test ]]; then
      echo '请使用 scripts/test-stack.sh 或提供独立的 *_test 数据库和 FINSIGHT_TEST_MYSQL=1' >&2
      exit 2
    fi ;;
  *) echo '支持 api、all、e2e' >&2; exit 2 ;;
esac
umask 077
scratch=$(mktemp -d)
service=
cleanup() {
  if test -n "$service"; then
    kill -TERM "$service" 2>/dev/null || true
    wait "$service" || true
  fi
  rm -rf "$scratch"
}
trap cleanup EXIT
trap 'exit 1' INT TERM
unset API_KEY TUSHARE_API_KEY TAVILY_API_KEY FINSIGHT_MODEL_URL FINSIGHT_MODEL_NAME
go mod verify
fmt=$(gofmt -l internal cmd)
if test -n "$fmt"; then printf '需要 gofmt\n%s\n' "$fmt" >&2; exit 1; fi
go vet ./...
CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$scratch/api" ./cmd/finsight
if [[ "${FINSIGHT_TEST_MYSQL:-}" == 1 ]]; then
  export FINSIGHT_PROCESS_BIN="$scratch/api"
fi
go test -p 1 -race -count=1 -timeout=180s ./...
if test "$mode" = api; then exit 0; fi
(
  cd web
  npm ci --ignore-scripts --no-audit --no-fund
  npm run format:check
  npm test
  npm run build
)
go vet -tags ui ./...
CGO_ENABLED=0 go build -tags ui -trimpath -buildvcs=false -ldflags="-s -w" -o "$scratch/site" ./cmd/finsight
if test "$mode" = all; then exit 0; fi

# 使用系统选择的空闲端口，即使另一套服务正在运行也不向它发送测试数据。
export FINSIGHT_ADDR=127.0.0.1:0 FINSIGHT_WORKERS=2 FINSIGHT_REGISTRATION=true FINSIGHT_CACHE="$scratch/cache"
"$scratch/site" >"$scratch/server.log" 2>&1 &
service=$!
port=
for attempt in {1..150}; do
  if ! kill -0 "$service" 2>/dev/null; then cat "$scratch/server.log" >&2; exit 1; fi
  port=$(sed -n 's/.*127\.0\.0\.1:\([0-9][0-9]*\).*/\1/p' "$scratch/server.log" | head -1)
  if [[ "$port" =~ ^[0-9]+$ ]] && curl --fail --silent --max-time 2 "http://127.0.0.1:$port/readyz" >/dev/null; then break; fi
  sleep 0.2
done
[[ "$port" =~ ^[0-9]+$ ]]
export FINSIGHT_E2E_URL="http://127.0.0.1:$port" FINSIGHT_LOCAL_PORT="$port" FINSIGHT_DISPOSABLE=1
if [[ -n "${FILINGS_DIR:-}" ]]; then
  export FILINGS_EXTRA="${FILINGS_EXTRA:-$FILINGS_DIR}"
  node scripts/verify-originals.mjs
fi
if test -f ../scripts/check-local.mjs; then node ../scripts/check-local.mjs "$scratch/exports"; fi
FINSIGHT_E2E_ADMIN="viewer_$(openssl rand -hex 6)"
FINSIGHT_E2E_SECRET=$(openssl rand -hex 20)
printf '%s\n' "$FINSIGHT_E2E_SECRET" | "$scratch/site" create-admin "$FINSIGHT_E2E_ADMIN"
export FINSIGHT_E2E_ADMIN FINSIGHT_E2E_SECRET
(cd web && npm run test:e2e)
