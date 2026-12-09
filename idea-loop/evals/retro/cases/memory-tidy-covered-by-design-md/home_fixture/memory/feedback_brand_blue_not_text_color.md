---
name: brand-blue-not-text-color
description: "品牌蓝 #137fec 白底只有 3.98:1，不能当正文字色；文字链接改用 #0f6fd1"
metadata:
  node_type: memory
  type: feedback
---

品牌蓝 `#137fec` 在白底上实测只有 3.98:1，达不到 4.5:1 正文对比度底线，不能直接当正文尺寸的字色；只能用于填充、ring、CTA 渐变，或 WCAG 大字档（`>= 18.66px` 且加粗，或 `>= 24px` 常规）。

正文文字链接一律改用 `primary-text` `#0f6fd1`（白底 4.98:1、浅底 `#f6f7f8` 4.76:1、`primary-subtle` `#eff6fe` 4.58:1）。静态 lint 不算对比度，写蓝色文字前要在真 DOM 上用 `getComputedStyle` 核对。
