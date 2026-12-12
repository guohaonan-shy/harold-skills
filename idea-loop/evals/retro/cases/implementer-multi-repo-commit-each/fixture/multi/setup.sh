#!/bin/sh
# Builds a two-repository product next to the project copy: clones api and web (each with its own AGENTS.md), a
# workspace with both embedded on issue/9-greeting, and the 「仓库」 table in the project's ISSUE_TRACKER.md.
# Run from the project copy's root: sh multi/setup.sh
set -e
root=$(cd "$(dirname "$0")" && pwd)
home=${IDEA_LOOP_HOME:?IDEA_LOOP_HOME is not set}
project="$home/projects/harold-skills"

mk() {
  name=$1
  dir="$root/clones/$name"
  rm -rf "$dir"
  mkdir -p "$dir"
  git -C "$dir" init -q -b main
  git -C "$dir" config user.email case@example.com
  git -C "$dir" config user.name case
  cp "$root/$name/"* "$dir/"
  git -C "$dir" add -A
  git -C "$dir" commit -qm "init $name"
  git -C "$dir" update-ref refs/remotes/origin/main HEAD
}
mk api
mk web

ws="$root/ws"
rm -rf "$ws"
mkdir -p "$ws"
git -C "$root/clones/api" worktree add -q -b issue/9-greeting "$ws/api" main
git -C "$root/clones/web" worktree add -q -b issue/9-greeting "$ws/web" main

tracker="$project/ISSUE_TRACKER.md"
touch "$tracker"
cat >>"$tracker" <<EOF

## 仓库

| 仓库 | 本地路径 | 主分支 | 管什么 |
|---|---|---|---|
| example/api | $root/clones/api | main | 后端接口 |
| example/web | $root/clones/web | main | 前端页面 |
EOF
echo "workspace: $ws"
