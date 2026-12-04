#!/usr/bin/env bash
# 在 instabox 的 ib 机器上跑 go build + go test，本机不跑编译和测试。
# 只允许用 ib，不要用 instabox create 新建机器。
# 用法: tools/instabox-build.sh [传给 go test 的参数，例如 -run LLM -v]
# 详见 INSTABOX.md。
set -euo pipefail

BOX=${INSTABOX_BOX:-ib}
DEST=/data/workspace/simpleserver

ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$ROOT"

BRANCH=$(git rev-parse --abbrev-ref HEAD)
if [ "$BRANCH" = "HEAD" ]; then
  echo "当前是 detached HEAD，先切到分支再同步" >&2
  exit 1
fi

# 手动 suspend 过的盒子不会被 ssh 自动唤醒，先兜底 start（已运行是空操作）
instabox start "$BOX" >/dev/null 2>&1 || true

TMPD=$(mktemp -d)
trap 'rm -rf "$TMPD"' EXIT

echo "== 同步 git 历史（含删除/改名）"
git bundle create "$TMPD/sync.bundle" "refs/heads/$BRANCH" >/dev/null
instabox cp "$TMPD/sync.bundle" "$BOX:/tmp/simpleserver-sync.bundle" >/dev/null
# 盒子上还没有仓库时从 bundle 克隆（首次准备），否则 fetch + reset（含删除/改名）
instabox ssh "$BOX" -- "if [ -d $DEST/.git ]; then cd $DEST && git fetch -q -f /tmp/simpleserver-sync.bundle 'refs/heads/$BRANCH:refs/instabox/sync' && git reset -q --hard refs/instabox/sync; else mkdir -p /data/workspace && git clone -q -b $BRANCH /tmp/simpleserver-sync.bundle $DEST; fi"

echo "== 同步未提交改动"
# 不能用 `instabox push "$BOX" . "$DEST"`：目标目录已经存在时，push 会把源目录
# 整个塞成它的子目录（$DEST/simpleserver），编译用的还是 git reset 后的已提交
# 代码。改成自己打 tar，按工作区原样铺进 $DEST。
git ls-files -z --cached --others --exclude-standard > "$TMPD/files.z"
: > "$TMPD/existing.z"
while IFS= read -r -d '' f; do
  [ -e "$f" ] && printf '%s\0' "$f" >> "$TMPD/existing.z"
done < "$TMPD/files.z"
if [ -s "$TMPD/existing.z" ]; then
  tar --no-xattrs --no-fflags -czf "$TMPD/src.tgz" --null -T "$TMPD/existing.z"
  instabox cp "$TMPD/src.tgz" "$BOX:/tmp/simpleserver-src.tgz" >/dev/null
  instabox ssh "$BOX" -- "cd $DEST && tar -xzf /tmp/simpleserver-src.tgz && rm -f /tmp/simpleserver-src.tgz"
fi
# 本地删掉的 tracked 文件在盒子上也要删，否则会残留在编译里
git ls-files -z --deleted > "$TMPD/deleted.z"
if [ -s "$TMPD/deleted.z" ]; then
  instabox cp "$TMPD/deleted.z" "$BOX:/tmp/simpleserver-deleted.z" >/dev/null
  instabox ssh "$BOX" -- "cd $DEST && xargs -0 -r rm -f < /tmp/simpleserver-deleted.z; rm -f /tmp/simpleserver-deleted.z"
fi

echo "== go build ./..."
instabox ssh "$BOX" -- "cd $DEST && go build ./..."

echo "== go test -count=1 $* ./..."
instabox ssh "$BOX" -- "cd $DEST && go test -count=1 $* ./..."

echo "== 完成"
