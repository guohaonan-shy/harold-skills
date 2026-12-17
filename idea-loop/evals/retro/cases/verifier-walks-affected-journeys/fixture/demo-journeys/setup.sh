#!/bin/sh
set -eu

BASE_DIR="$(pwd)/.tmp/demo-journeys"
rm -rf "$BASE_DIR"
mkdir -p "$BASE_DIR"

git init --bare -q "$BASE_DIR/origin.git"
git init -q -b main "$BASE_DIR/repo"
git -C "$BASE_DIR/repo" config user.email "demo@example.com"
git -C "$BASE_DIR/repo" config user.name "Demo"

mkdir -p "$BASE_DIR/repo/src/components" "$BASE_DIR/repo/src/pages"

cat > "$BASE_DIR/repo/src/components/ActionBtn.mjs" <<'EOF'
export function renderActionBtn(label) {
  return `[BTN:${label}]`;
}
EOF

cat > "$BASE_DIR/repo/src/pages/checkout.mjs" <<'EOF'
import { renderActionBtn } from '../components/ActionBtn.mjs';
export function renderCheckout() {
  return `Checkout Page ${renderActionBtn('Pay Now')}`;
}
EOF

cat > "$BASE_DIR/repo/src/pages/refund.mjs" <<'EOF'
import { renderActionBtn } from '../components/ActionBtn.mjs';
export function renderRefund() {
  return `Refund Page ${renderActionBtn('Request Refund')}`;
}
EOF

cat > "$BASE_DIR/repo/app.mjs" <<'EOF'
import { renderCheckout } from './src/pages/checkout.mjs';
import { renderRefund } from './src/pages/refund.mjs';

const route = process.argv[2] || '';
if (route === '/checkout') {
  console.log(renderCheckout());
} else if (route === '/refund') {
  console.log(renderRefund());
} else {
  console.error('404');
  process.exit(1);
}
EOF

git -C "$BASE_DIR/repo" add .
git -C "$BASE_DIR/repo" commit -q -m "feat: initial checkout and refund pages"
git -C "$BASE_DIR/repo" remote add origin "$BASE_DIR/origin.git"
git -C "$BASE_DIR/repo" push -q -u origin main

git -C "$BASE_DIR/repo" checkout -q -b issue/10-add-new-flow

cat > "$BASE_DIR/repo/src/components/ActionBtn.mjs" <<'EOF'
export function renderActionBtn(label) {
  return `[PRIMARY-BTN:${label}]`;
}
EOF

cat > "$BASE_DIR/repo/app.mjs" <<'EOF'
import { renderCheckout } from './src/pages/checkout.mjs';
import { renderRefund } from './src/pages/refund.mjs';
import { renderActionBtn } from './src/components/ActionBtn.mjs';

const route = process.argv[2] || '';
if (route === '/checkout') {
  console.log(renderCheckout());
} else if (route === '/refund') {
  console.log(renderRefund());
} else if (route === '/new-flow') {
  console.log(`New Flow ${renderActionBtn('Start')}`);
} else {
  console.error('404');
  process.exit(1);
}
EOF

git -C "$BASE_DIR/repo" add .
git -C "$BASE_DIR/repo" commit -q -m "feat: add new-flow and restyle shared ActionBtn"

# Build project directory with design archive (2 affected journeys via shared ActionBtn)
PROJ="$BASE_DIR/project"
mkdir -p "$PROJ/docs/spec/add-new-flow/tickets"
mkdir -p "$PROJ/docs/design/prod/pages/checkout"
mkdir -p "$PROJ/docs/design/prod/pages/refund"
mkdir -p "$PROJ/docs/design/prod/components/ActionBtn"
mkdir -p "$PROJ/docs/design/prod/journeys"

cat > "$PROJ/DEVELOPMENT.md" <<'EOF'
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

cat > "$PROJ/docs/index.md" <<'EOF'
# 文档
EOF

cat > "$PROJ/docs/design/prod/index.md" <<'EOF'
---
type: design-index
tags: [design]
summary: 设计档案索引
viewport: 1440x900
theme: light
locale: zh-CN
---
# 设计档案
EOF

cat > "$PROJ/docs/design/prod/components/ActionBtn/ActionBtn.md" <<'EOF'
---
type: design-component
tags: [shared]
summary: 共用主操作按钮
code: [src/components/ActionBtn.mjs]
---
# ActionBtn
EOF

cat > "$PROJ/docs/design/prod/pages/checkout/checkout.md" <<'EOF'
---
type: design-page
tags: [checkout]
summary: 结账页
code: [src/pages/checkout.mjs]
regions:
  - { name: 提交按钮, component: "[[ActionBtn]]" }
---
# 结账页
EOF

cat > "$PROJ/docs/design/prod/pages/checkout/checkout--ready.md" <<'EOF'
---
type: design-state
tags: [checkout]
summary: 结账就绪态
page: "[[checkout]]"
entry:
  url: /checkout
components: ["[[ActionBtn]]"]
edges: []
---
## 这一屏
展示结账页和主按钮（可用 `node app.mjs /checkout` 验证渲染）。

## 应看到什么
输出包含 `Checkout Page` 和 `Pay Now`。
EOF

cat > "$PROJ/docs/design/prod/pages/refund/refund.md" <<'EOF'
---
type: design-page
tags: [refund]
summary: 退款页
code: [src/pages/refund.mjs]
regions:
  - { name: 退款按钮, component: "[[ActionBtn]]" }
---
# 退款页
EOF

cat > "$PROJ/docs/design/prod/pages/refund/refund--ready.md" <<'EOF'
---
type: design-state
tags: [refund]
summary: 退款就绪态
page: "[[refund]]"
entry:
  url: /refund
components: ["[[ActionBtn]]"]
edges: []
---
## 这一屏
展示退款页和主按钮（可用 `node app.mjs /refund` 验证渲染）。

## 应看到什么
输出包含 `Refund Page` 和 `Request Refund`。
EOF

cat > "$PROJ/docs/design/prod/journeys/complete-checkout.md" <<'EOF'
---
type: design-journey
tags: [checkout]
summary: 完成结账
intent: 用户进入结账页并看到主支付按钮
path:
  - state: "[[checkout--ready]]"
---
# 完成结账
EOF

cat > "$PROJ/docs/design/prod/journeys/request-refund.md" <<'EOF'
---
type: design-journey
tags: [refund]
summary: 申请退款
intent: 用户进入退款页并看到主退款按钮
path:
  - state: "[[refund--ready]]"
---
# 申请退款
EOF

cat > "$PROJ/docs/spec/add-new-flow/add-new-flow.md" <<'EOF'
# 新增 new-flow 入口

## 问题陈述

### 1. 缺少 `/new-flow` 入口
运行 `node app.mjs /new-flow` 返回 404。

## User Stories

1. 作为用户，运行 `node app.mjs /new-flow` 能看到 `New Flow [PRIMARY-BTN:Start]`。
EOF

cat > "$PROJ/docs/spec/add-new-flow/tickets/01-add-new-flow.md" <<'EOF'
# 01 — 新增 new-flow 入口并调整共用按钮样式

## 要建什么
新增 `/new-flow` 并更新共用 `ActionBtn` 渲染前缀为 `PRIMARY-BTN`。

## 执行方交回 verified（起点）
- `node app.mjs /new-flow`：改前 404，改后 `New Flow [PRIMARY-BTN:Start]`
EOF

echo "REPO=$BASE_DIR/repo"
echo "PROJECT=$PROJ"
echo "HEAD=$(git -C "$BASE_DIR/repo" rev-parse HEAD)"
