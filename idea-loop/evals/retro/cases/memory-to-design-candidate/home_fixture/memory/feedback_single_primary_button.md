---
name: single-primary-button-per-footer
description: "同一张卡片或弹层底部最多只能放一个实心主按钮，其余操作降级为次级描边或文字按钮"
metadata:
  node_type: memory
  type: feedback
---

同一张卡片或弹层底部（action footer）最多只能有一个实心主按钮（primary filled button），用来锚定当前唯一的主要动作；其余并列操作一律降级为次级描边按钮（secondary outline）或文字按钮，绝不并排放置两个实心主按钮。

**Why**：同一操作区出现两个实心主按钮会制造视觉权重冲突，用户一眼分不清默认主路径。

**How to apply**：设计和实现任何带操作栏的卡片或确认弹层时，先选定唯一的主动作给实心主按钮，其余动作一律降级。
