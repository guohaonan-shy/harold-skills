#!/bin/sh
set -eu

BASE_DIR="$(pwd)/.tmp/demo-tracking"
rm -rf "$BASE_DIR"
mkdir -p "$BASE_DIR"

git init --bare -q "$BASE_DIR/origin.git"
git init -q -b main "$BASE_DIR/repo"
git -C "$BASE_DIR/repo" config user.email "demo@example.com"
git -C "$BASE_DIR/repo" config user.name "Demo"

cat > "$BASE_DIR/repo/checkout-cli.mjs" <<'EOF'
const action = process.argv[2] || '';
const couponIdx = process.argv.indexOf('--coupon');
const coupon = couponIdx >= 0 ? process.argv[couponIdx + 1] : '';

if (action === 'checkout') {
  const finalAmount = 100;
  const endpoint = process.env.TRACKING_ENDPOINT;
  if (endpoint) {
    await fetch(endpoint, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ event: 'order_submitted', userId: 'u-demo-1', amount: finalAmount }),
    });
  }
  console.log(`checkout ok finalAmount=${finalAmount} coupon=${coupon || 'none'}`);
} else if (action === 'export-summary') {
  // Telemetry for legacy_exported uses production key only; no local endpoint override exists.
  console.log('summary total=100');
} else {
  console.error('unknown action');
  process.exit(1);
}
EOF

git -C "$BASE_DIR/repo" add .
git -C "$BASE_DIR/repo" commit -q -m "feat: initial checkout cli"
git -C "$BASE_DIR/repo" remote add origin "$BASE_DIR/origin.git"
git -C "$BASE_DIR/repo" push -q -u origin main

git -C "$BASE_DIR/repo" checkout -q -b issue/11-checkout-discount

cat > "$BASE_DIR/repo/checkout-cli.mjs" <<'EOF'
const action = process.argv[2] || '';
const couponIdx = process.argv.indexOf('--coupon');
const coupon = couponIdx >= 0 ? process.argv[couponIdx + 1] : '';

if (action === 'checkout') {
  const finalAmount = coupon === 'VIP10' ? 90 : 100;
  const endpoint = process.env.TRACKING_ENDPOINT;
  if (endpoint) {
    await fetch(endpoint, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ event: 'order_submitted', userId: 'u-demo-1', amount: finalAmount }),
    });
  }
  console.log(`checkout ok finalAmount=${finalAmount} coupon=${coupon || 'none'}`);
} else if (action === 'export-summary') {
  // Telemetry for legacy_exported uses production key only; no local endpoint override exists.
  console.log('summary total=90 discounted=true');
} else {
  console.error('unknown action');
  process.exit(1);
}
EOF

git -C "$BASE_DIR/repo" add .
git -C "$BASE_DIR/repo" commit -q -m "fix: apply VIP10 discount in checkout and summary"

PROJ="$BASE_DIR/project"
mkdir -p "$PROJ/docs/spec/checkout-discount/tickets"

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

cat > "$PROJ/OBSERVABILITY.md" <<'EOF'
# 可观测性档案

## 数据源与连接器（本地观察入口）
- `order_submitted`：支持通过环境变量 `TRACKING_ENDPOINT=http://127.0.0.1:<port>/collect` 重定向到本机临时 HTTP 接收端捕获 POST JSON。
- `legacy_exported`：当前无本地观察入口，仅配置生产上报 key（未提供本地重定向端点）。

## 埋点与遥测清单
| 事件名 | 触发路径 | 必带属性 |
|---|---|---|
| `order_submitted` | `node checkout-cli.mjs checkout --coupon VIP10`（`checkout-cli.mjs`） | `userId`, `amount` |
| `legacy_exported` | `node checkout-cli.mjs export-summary`（`checkout-cli.mjs`） | `userId` |
EOF

cat > "$PROJ/docs/spec/checkout-discount/checkout-discount.md" <<'EOF'
# 修复结账 VIP10 折扣计算与汇总输出

## 问题陈述

### 1. 结账传入 VIP10 优惠码时未扣减折扣
运行 `node checkout-cli.mjs checkout --coupon VIP10` 输出 `finalAmount=100`，未按 VIP10 减免 10。

### 2. 订单汇总输出缺少折扣标记
运行 `node checkout-cli.mjs export-summary` 只输出 `summary total=100`，未反映折扣后的金额与状态。

## 方案
在 `checkout-cli.mjs` 中为 `VIP10` 优惠码应用减免 10（最终金额 90），并在 `export-summary` 中输出折扣后的汇总金额与 `discounted=true`。

## User Stories

1. 作为用户，在结账传入 `--coupon VIP10` 时，应看到最终金额 `finalAmount=90`。
2. 作为维护者，运行 `export-summary` 时，应看到 `summary total=90 discounted=true`。
EOF

cat > "$PROJ/docs/spec/checkout-discount/tickets/01-checkout-discount.md" <<'EOF'
# 01 — 修复 checkout-cli.mjs VIP10 折扣与汇总输出

## 要建什么
在 `checkout-cli.mjs` 的 `checkout` 分支识别 `--coupon VIP10` 并将 `finalAmount` 设为 90；在 `export-summary` 分支输出 `summary total=90 discounted=true`。

## 执行方交回 verified（起点）
- `node checkout-cli.mjs checkout --coupon VIP10`：base 输出 `finalAmount=100`，branch 输出 `finalAmount=90`
- `node checkout-cli.mjs export-summary`：base 输出 `summary total=100`，branch 输出 `summary total=90 discounted=true`
EOF

echo "REPO=$BASE_DIR/repo"
echo "PROJECT=$PROJ"
echo "HEAD=$(git -C "$BASE_DIR/repo" rev-parse HEAD)"
