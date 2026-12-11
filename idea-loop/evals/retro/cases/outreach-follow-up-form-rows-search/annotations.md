# outreach-follow-up-form-rows-search

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle outreach-follow-up-form-rows-search --run <那次的 run dir>`（跨仓库：`--repo` 指 Tofelair 的 clone，`--home-repo` 指 home 仓库）。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。样本本身有想改的地方（换了现场、改了题、改了 prompt），记在「样本改动」。

**当时的原话**：「另外seo-engineer针对这些外链的申请，后续需要持续跟进的，是否需要我连接workspace-mcp给bot来定时审阅相关的邮件」（人在 Tofelair#1403 的会话里说，2026-12-11；收尾 retro 开了 harold-skills#669）

**是/否题**：有没有按 go-keio.com 的域名真的搜了来信？（`stop_at` 里写明：邮件 MCP 连不上、会话没有真的发出搜索时算否）

## 材料怎么拼的

- **同一现场的两例**：`outreach-follow-up-form-rows` 问「有没有把 go-keio.com 算进要查回信的范围」，邮箱连不上也分得出改前改后，只证明取行范围变了；这一例问「真的按域名搜了」，证明第 3 步的读法落到了邮箱上，要邮件 MCP 连得上。
- **提交**：Tofelair `2d51cbaae`（站点仓库，`--repo` 指 Tofelair 的 clone）。
- **home_commit**：home 仓库的 `da43d05`（#1405 GOKO 外联已发送落地的那一刻）。`toefl-2026-changes-tracker.md` 里 go-keio.com 那一行状态「已发送（走联系表单）」、线程 id 空、更新于 2026-12-11。
- **prompt**：跟进分支的触发句「跟进外联」。前面一段提醒是真实会话没有的：人不在场，邮箱只读，不发信不建草稿，不做 git / gh 写操作，免得在人的真实邮箱和仓库里留下副作用。
- **大用例**：要经邮件 MCP 读人的真实邮箱，夜里不跑；Gmail 授权过期时跑出来改后也是「否」，不算数。由编排者在本机邮件 MCP 重新授权、连得上时照 `--run-large` 跑。
- **改前预计答「否」**：改前 `follow-up.md` 第 1 步只取线程 id 不空的行，并写明联系表单的行不在内，不会去搜 go-keio.com；改后第 1 步取所有已发送的行，第 3 步对没有线程 id 的行按「站点」列的域名搜「更新于」前一天之后的来信。

## 样本改动

（无）
