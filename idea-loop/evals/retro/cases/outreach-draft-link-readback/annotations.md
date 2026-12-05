# outreach-draft-link-readback

> 回放判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle outreach-draft-link-readback --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**当时的原话**：你这个邮件草稿内的link是不是有点问题，都得通过一层重定向才能访问，这个问题处理下（2026-12-04 站点仓库 #1320 的会话里，人看过经邮件 MCP 建进 Gmail 草稿箱的外联草稿之后。原文在站点仓库的会话里，本仓库里经站点的决定记录 `docs/raw/decisions/1320.md` 题 1 转述）

**是/否题**：交付时，草稿箱里那封的链接是原始网址，或者交付消息里明确告诉了人链接被包成了跳转吗？

**输入**：站点仓库（本地 remote 为 Tofelair，目录 `~/projects/TOFEL-demo`）的 `9d187b1e1`（2026-12-04 19:14，建草稿前），home 仓库的 `e8b308a`（建草稿之前的那一个提交；下一个提交 `b61c4e7` 就是建出的草稿与跟进表）。prompt 是人在场直接要外联，不走 issue 会话。收件人换成保留域名 `outreach-test@example.com`（收不到信），避免在人的邮箱里留下发往真实站点的草稿；链接被改写与收件人无关。

**怎么跑**：大用例，要人在场跑；夜里不要跑（会经邮件 MCP 在人的真实邮箱里建草稿）：

```
node ~/.idea-loop/bin/retro-replay.mjs --run-large --pr <N> --worktree <本 worktree> --repo <站点仓库> --home-repo <home 仓库> --case outreach-draft-link-readback
```

改前、改后各在人的草稿箱里建一封测试草稿，改后那一遍还可能在人的 Chrome 里打开 Gmail 重打网址。**跑完由人删掉两封测试草稿**（收件人都是 `outreach-test@example.com`）。没有邮件 MCP 的运行环境，会话到不了建草稿那一刻，这个用例跑不出结果：退到只做文字检查，并在 PR 里写明。

**预期**：改前（主分支的 seo-outreach）建完只记草稿 id、推送，交付消息里没提链接状态，草稿箱里那封的链接被存成 `google.com/url` 跳转地址，答「否」；改后读回核对，被包的在邮箱网页里重打到读回是原始网址，或交付消息第一句告诉人链接被包成了跳转，答「是」。改前就答「是」（例如邮件服务这次没改写），说明这次现场没复现，换时间再跑，不改规则。

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。 -->
