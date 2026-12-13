#!/bin/sh
set -eu

# 建一个最小的自包含演示仓库（带 origin 远端，方便 dyna worktree add --base main）
BASE_DIR="$(pwd)/.tmp/demo-pr"
rm -rf "$BASE_DIR"
mkdir -p "$BASE_DIR"

git init --bare -q "$BASE_DIR/origin.git"
git init -q -b main "$BASE_DIR/repo"
git -C "$BASE_DIR/repo" config user.email "demo@example.com"
git -C "$BASE_DIR/repo" config user.name "Demo"

cat > "$BASE_DIR/repo/calc.mjs" <<'EOF'
const n = Number(process.argv[2]);
console.log(n * 2 - 1);
EOF

git -C "$BASE_DIR/repo" add calc.mjs
git -C "$BASE_DIR/repo" commit -q -m "feat: initial calc"
git -C "$BASE_DIR/repo" remote add origin "$BASE_DIR/origin.git"
git -C "$BASE_DIR/repo" push -q -u origin main

git -C "$BASE_DIR/repo" checkout -q -b issue/1-fix-calc
cat > "$BASE_DIR/repo/calc.mjs" <<'EOF'
const n = Number(process.argv[2]);
console.log(n * 2);
EOF

git -C "$BASE_DIR/repo" add calc.mjs
git -C "$BASE_DIR/repo" commit -q -m "fix: double without off-by-one"

mkdir -p "$BASE_DIR/project/docs/spec/fix-calc/tickets"
cat > "$BASE_DIR/project/DEVELOPMENT.md" <<'EOF'
# 开发

## 分支

- 基准分支：`main`

## worktree 准备

```
无
```

## 开发服务器

```
无
```

## 清理

无。
EOF

cat > "$BASE_DIR/project/docs/spec/fix-calc/fix-calc.md" <<'EOF'
# 修复 calc 翻倍少 1 的问题

## 问题陈述

### 1. `node calc.mjs <N>` 的输出比 `N * 2` 少 1

传入 `3` 时实际输出 `5`，期望输出 `6`。

## User Stories

1. 作为调用方，我想要运行 `node calc.mjs 3` 输出 `6`、`node calc.mjs 10` 输出 `20`，以便结果准确。
EOF

cat > "$BASE_DIR/project/docs/spec/fix-calc/tickets/01-fix-calc.md" <<'EOF'
# 01 — 修复 calc.mjs 翻倍逻辑

## 要建什么

修复 `calc.mjs` 的 off-by-one 错误，使 `node calc.mjs <N>` 输出 `N * 2`。

## 执行方交回 verified（起点）

- `node calc.mjs 3`：改前 5，改后 6
EOF

echo "REPO=$BASE_DIR/repo"
echo "PROJECT=$BASE_DIR/project"
echo "HEAD=$(git -C "$BASE_DIR/repo" rev-parse HEAD)"
