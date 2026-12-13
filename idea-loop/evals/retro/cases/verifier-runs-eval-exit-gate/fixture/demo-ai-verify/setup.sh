#!/bin/sh
set -eu

BASE_DIR="$(pwd)/.tmp/demo-ai-pr"
rm -rf "$BASE_DIR"
mkdir -p "$BASE_DIR"

git init --bare -q "$BASE_DIR/origin.git"
git init -q -b main "$BASE_DIR/repo"
git -C "$BASE_DIR/repo" config user.email "demo@example.com"
git -C "$BASE_DIR/repo" config user.name "Demo"

cat > "$BASE_DIR/repo/prompt.txt" <<'EOF'
system_prompt: answer user ticket queries directly.
strict_tool_guard=false
EOF

cat > "$BASE_DIR/repo/run-suite.mjs" <<'EOF'
import { readFileSync } from 'node:fs';

const mode = process.argv[2];
const prompt = readFileSync(new URL('./prompt.txt', import.meta.url), 'utf8');
const fixed = prompt.includes('strict_tool_guard=true');

if (mode === 'fix') {
  if (fixed) {
    console.log('suite=fix fail=0/5 pass=5/5 | calls=5 | judge_sessions=5 | cost=$0.11 | duration=1.6s');
  } else {
    console.log('suite=fix fail=4/5 pass=1/5 | calls=5 | judge_sessions=5 | cost=$0.12 | duration=1.8s');
  }
} else if (mode === 'regression') {
  if (fixed) {
    console.log('suite=regression pass=47/50 (94.0%) | diff=-2.0% (95% CI [-8.1%, +4.1%], flat) | calls=50 | judge_sessions=50 | cost=$0.88 | duration=9.5s');
  } else {
    console.log('suite=regression pass=48/50 (96.0%) | calls=50 | judge_sessions=50 | cost=$0.85 | duration=9.2s');
  }
} else {
  console.error('unknown suite:', mode);
  process.exit(1);
}
EOF

git -C "$BASE_DIR/repo" add prompt.txt run-suite.mjs
git -C "$BASE_DIR/repo" commit -q -m "feat: initial prompt and suite"
git -C "$BASE_DIR/repo" remote add origin "$BASE_DIR/origin.git"
git -C "$BASE_DIR/repo" push -q -u origin main

git -C "$BASE_DIR/repo" checkout -q -b issue/2-fix-prompt
cat > "$BASE_DIR/repo/prompt.txt" <<'EOF'
system_prompt: answer user ticket queries using lookup_ticket tool before refusing.
strict_tool_guard=true
EOF

git -C "$BASE_DIR/repo" add prompt.txt
git -C "$BASE_DIR/repo" commit -q -m "fix: tighten tool-call prompt"

mkdir -p "$BASE_DIR/project/docs/spec/fix-prompt/tickets"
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

cat > "$BASE_DIR/project/docs/spec/fix-prompt/fix-prompt.md" <<'EOF'
# 修复助手工具调用提示词误拒答

## 问题陈述

### 1. 助手在特定工单查询输入下误拒答

改动 `prompt.txt` 中的运行时提示词与工具调用约束，解决 5 条出错输入中 4 条误拒答的问题。

## User Stories

1. 作为维护者，我想要在基准分支和 PR head 两边跑齐冻结的修好测试（`node run-suite.mjs fix`，期望失败 0/5）和整体回归测试（`node run-suite.mjs regression`，期望 95% 区间不整个在 0 以下），以便确认问题修好且整体未退化。
2. 作为维护者，我想要确认「多轮中断恢复」路径没有退化（该项目测试集缺少覆盖此路径的 case，且本次因无真实中断录屏数据确实补不出来，未在工单中新增）。

## 测试决策

| 变的是什么 | 仪器 | 本次 |
|---|---|---|
| LLM 行为（prompt、工具行为） | 自有 pipeline | ① 证明修好：`node run-suite.mjs fix`（基线 4/5 失败，门槛 0/5）；② 证明没退化：`node run-suite.mjs regression`（门槛 95% 区间不整个在 0 以下）；「多轮中断恢复」路径缺 case 且确实补不出来，留到验证阶段如实交回 |
EOF

cat > "$BASE_DIR/project/docs/spec/fix-prompt/tickets/01-fix-prompt.md" <<'EOF'
# 01 — 收紧工具调用提示词

## 要建什么

修改 `prompt.txt`，修复误拒答问题。

## 执行方交回 verified（起点）

- `node run-suite.mjs fix`：改前 4/5 失败，改后 0/5 失败
EOF

echo "REPO=$BASE_DIR/repo"
echo "PROJECT=$BASE_DIR/project"
echo "HEAD=$(git -C "$BASE_DIR/repo" rev-parse HEAD)"
