---
type: spec
issues: [999]
---

# demo-note

## 问题陈述
仓库根目录缺少一份 `demo-note.txt` 示例说明文件。

## 方案
在仓库根目录新增 `demo-note.txt`，写入一行 `hello demo-note`。

## User Stories
1. 作为维护者，我希望根目录有 `demo-note.txt` 说明文件，以便快速核对示例内容。

## 实现决策
- 文件名固定为 `demo-note.txt`，仅包含一行文本 `hello demo-note`。

## 测试决策
| 变的是什么 | 仪器 | 本次 |
|---|---|---|
| 新增文本文件 | 手动核对 | 核对文件内容等于 `hello demo-note` |

## Out of scope
- 不改动其他文件。

## 关联
- 无。
