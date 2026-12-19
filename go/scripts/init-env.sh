#!/bin/sh
# 只在首次部署时生成，防止覆盖已有库口令。仅把结果存入当前部署目录。
set -eu
cd "$(dirname "$0")/.."
if test -e .env || test -L .env; then
  echo '已存在 .env，原文件保持不变。'
  exit 0
fi
umask 077
command -v openssl >/dev/null || { echo '需要 openssl 生成随机密码' >&2; exit 1; }
app="$(openssl rand -hex 32)"
root="$(openssl rand -hex 32)"
set -C
cat >.env <<EOF
FINSIGHT_DB_PASSWORD=$app
MYSQL_ROOT_PASSWORD=$root
FINSIGHT_TARGET=api
FINSIGHT_PORT=8080
FINSIGHT_REGISTRATION=false
EOF
echo '已生成 .env，妥善备份，请勿提交或在日志中打印。'
