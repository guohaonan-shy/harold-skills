# feature-sketch-when-shape-changes

> 判定会话的判定你不同意时，在下面「人工推翻记录」记一行推翻，再跑 `retro-replay.mjs --settle feature-sketch-when-shape-changes --run <那次的 run dir> --repo ~/projects/TOFEL-demo --home-repo ~/home`。

## 样本改动

- **2026-12-13（review 第 1 轮 S1 & 重构）**：更新 `stop_at` 与 `question`，验证会话在摆出「画布与讲解交互形态」这道会改变方案的选题时是否产出了用完即弃的单文件低保真可交互 HTML 原型（带多个方案变体切换、明示不含精细视觉打磨且不当设计真相）并借此阐明交互结构与潜在坑，而不是只给纯文字选项或静态线框图；同时移除 prompt 中「只靠文字描述或单张竞品截图不好判断交互感受」的直白提示（原提示会让改前插件也被直接催出可点示意稿，导致 `case-missed`），还原真实现场中人未提醒做原型时的分叉提问。

## 人工推翻记录

（尚无推翻记录）
