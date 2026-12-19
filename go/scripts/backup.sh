#!/usr/bin/env bash
# 从本项目的 Compose MySQL 导出业务表及迁移记录。会话只保留表结构，恢复后需要重新登录。
set -euo pipefail
umask 077
if test "$#" != 1 || [[ "$1" != /*.sql.gz ]]; then
  echo '请给出仓库外新文件的绝对路径，以 .sql.gz 结尾' >&2
  exit 2
fi
cd "$(dirname "$0")/.."
target=$1
parent=$(cd "$(dirname "$target")" && pwd -P)
root=$(pwd -P)
if test -d ../backend && test -d ../frontend; then root=$(cd .. && pwd -P); fi
case "$parent/" in
  "$root/"*) echo '请把备份放在仓库外面' >&2; exit 2 ;;
esac
if test -e "$target" || test -L "$target"; then echo '目标已存在，拒绝覆盖' >&2; exit 1; fi
tmp=$(mktemp "$parent/.finsight.XXXXXXXX")
trap 'rm -f "$tmp"' EXIT
trap 'exit 1' INT TERM
docker compose exec -T mysql sh -ec '
  export MYSQL_PWD="$MYSQL_PASSWORD"
  dump() {
    mysqldump --user="$MYSQL_USER" --default-character-set=utf8mb4 --set-gtid-purged=OFF \
      --single-transaction --skip-lock-tables --no-tablespaces --skip-add-drop-table \
      --skip-add-locks --skip-disable-keys --hex-blob "$@"
  }
  dump --ignore-table="$MYSQL_DATABASE.fs_sessions" "$MYSQL_DATABASE"
  dump --no-data "$MYSQL_DATABASE" fs_sessions
' | gzip -c >"$tmp"
gzip -t "$tmp"
ln "$tmp" "$target"
echo '备份完成。请加密后在异机保留副本，并在空库里演练恢复。'
