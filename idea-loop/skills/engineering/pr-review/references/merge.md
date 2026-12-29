# 合并

人在会话里明确说合并时才走这份。人看过审核报告（PR 描述）和最新一轮的汇报，自己决定。`<loop>`（review loop 文件 `.tmp/review-loop/<PR 号>.md`）、设计产物的意思同 [`../SKILL.md`](../SKILL.md)；`<docs>` 指 `<项目目录>/docs/`；`<owner/repo>` 取 `where` 输出的 `repo`。完成条件：PR 已合并、知识库收尾和清理做完、issue 翻 done。

**合并前不动工单；除非第 1 步合入了新的目标分支，也不再等 CI**：CI 在交审核报告之前已经绿（[`deliver.md`](deliver.md)）。**工单、设计档案都在代码 PR 合并成功之后才动**（第 5 步）：合并没成，home 里什么都不变。

## 合并

多仓库项目 `prs.md` 里有几个 PR：第 1、3、4 步每个 PR 各做一遍，全部合并成功才往第 5 步；有一个合并失败就停下告诉人，已合并的不回滚。

1. `dyna pr loop check <loop>` 列出没处理完的条目，再看 PR 描述「要你做的事」还有没有没勾的；有未处理的条目或没勾的就提醒人一句，人仍然说合并就继续。
   报告交出后 PR 目标分支可能又前进了：再做一次 `../SKILL.md`「前提」里「PR 先合入最新目标分支」那一条，有新合入就推送、等 CI 绿，再往下。
2. **有设计产物就先过「合并前归档」**：只写 `delta/`、跑归档校验，不写 `prod/`；走完再到第 3 步，没有就直接第 3 步。设计定稿时 `commit` 到 home 的参考板或快照就在 `tmp/<spec-slug>/` 里。**归档是合并步骤里的一步，没有钩子替你拦**：在网页上点合并、或在别的会话里合并会绕过第 5 步，所以合并统一在 issue 会话里做；发现已经绕过的，告诉人，再跑一次归档；没人发现的，由每周设计清扫补进档案。只有调研目录的需求不归档：调研页随 `tmp/` 的生命周期删，想早点清就手动删；用进设计的调研结论已经写在意图文件里，随设计一起归档。
3. **归档 review loop**：`dyna pr loop archive <loop> <owner/repo> <PR 号>`，把未归档的条目合并成一条折叠评论（展开最终一轮、其余双层折叠，超长自动分块），引用的本地图同时上传、换成链接（[`review-loop.md`](review-loop.md)）。中途失败直接重跑，归档过的不会重复。
4. **合并**：`dyna pr merge <owner/repo> <PR 号> --method <合并方式>`，合并方式取 `<项目目录>/DEVELOPMENT.md` 的「分支」节。合并失败就停下告诉人。
5. **合并成功后做知识库收尾**：下面的「合并后归档并删工单」。合并失败就停下，这一步不做。
6. **翻 done**：PR 合并后（无论合入主分支还是父集成分支），先 `dyna issues show <docs> <号>` 看阶段：不是 done 才 `dyna issues set <docs> done <号>`（它核「自有 PR 全部合并」，不过就照它说的原因处理；漏翻了，`dyna issues reconcile <docs>` 会补）；已经是 done（平台在合并时关了它，不是 `set` 翻的）且是多仓库项目，跑 `dyna home merge-issue <号>`（合过了什么都不做）。spec 随它覆盖的 issue 全部关闭而了结，不改 spec 自己。若本 issue 还有等发版后在本会话做的收尾（含发版后才在跨平台看板标完成），合并后不直接关会话、交回 `issue-session` 进 `Blocked`（`dyna session block`），跨平台完成标记留到唤醒后执行。
7. 做「合并后的清理」。完成后在汇报里说明已合并；若项目装了 `ai-eval` 且本次改动碰了线上 AI 配置，汇报里再提醒一句「全量上线后跑 `ai-eval:eval-baseline` 升基线」。

## 合并前归档

把这次 UI 改动的设计差异，经实现核过、经人看过，才并进线上档案 `prod/`。差异 `delta/` 由 `designer-master` 在这里对着最终参考板和实现整份写出，review 看的就是它；这一节**只写 `delta/` 和校验，不写 `prod/`**：`prod/` 要等代码 PR 合并成功（「合并后归档并删工单」）。**写 `prod/` 只有归档命令一条路，人没批过不跑。** 每个有设计产物的 spec 各做一遍：

1. **起 UI 审查（归档模式）**：照 [`ui-walkthrough.md`](ui-walkthrough.md)，给什么、`result.json` 怎么读、没装 design-studio 怎么办都在那里。
2. **看它核得过不过**：
   - **不通过**（`fail`，`delta/` 没动）：把 `findings` 里的条目，按 [`review-report.md`](review-report.md) 的「要你决定」写法记成 review loop 的一条新条目（轮次取 `dyna pr loop next … review impl`，标记带 `"from":"impl"`，标题「来自实现 · 第 N 次 · 归档被拦下，核不过」），在会话里给人看，每条的图跟在文字后面。**不合并**，等人批示（改实现 / 接受实现，走设计变更 / 不修）。人批示要改（不论改实现还是设计变更），照 [`deliver.md`](deliver.md) 的「报告之后人提了要改的」和 SKILL.md 的「处理条目」处理。处理完人再说合并，从「合并」第 1 步重来。
   - **未完成**（`incomplete`，没装 design-studio 也是）：照实告诉人缺什么，**不合并、不归档**，不当成通过。人说「不归档也合」才合：回到「合并」第 3 步，合并后也不归档这份，草稿和画布原样留在 `docs/design/tmp/<spec-slug>/`。
   - **没有可核的**（`skipped`）：照实告诉人，按没有设计产物往下走，直接「合并」第 3 步。
   - **通过**（`pass`）：往下。
3. **在会话里给人看草稿**：把 `draft` 指的草稿作为新条目记进 review loop 文件（`review` 类、`from` 写 `impl`，标题「来自实现 · 第 N 次 · 归档设计档案，等你过目草稿」），按条目一段一段贴，截图和动图跟在对应那条的文字后面，发推送通知。人要改，就把人的批示（记进「你的批示」）按『子代理』能力的「给子代理发后续消息」转回**同一个** `designer-master`，它改完交回再贴，直到人说通过。
4. **人通过后只校验**：`dyna design archive write <项目目录> <spec-slug> --dry-run`。退出码 1 是拒绝：把它列的违规或冲突回到 review loop 按「归档被拦下」处理（第 2 步「不通过」那一支），**不合并**。退出码 0 之后，输出里提示的缺失项（`.gitattributes` 没管素材、`prod/index.md` 没定视口 / 主题 / 语言）如实告诉人：命令不改它们，补不补由人定。然后回到「合并」第 3 步。

第 2、3 步的条目就是这次归档的审查结论与人的批示（逐字），第 4 步做了什么写进该条目的「做了什么」。多个 spec 要归档的，每个各占一条。

## 合并后归档并删工单

代码 PR 合并成功才做，两件事，都 `commit` 到 home（`idea-loop:wiki-conventions` 的「知识库落地」）：

1. **归档**（「合并前归档」通过的 spec 各一遍）：`dyna design archive write <项目目录> <spec-slug>`，草稿人已经批过。退出码 1 是拒绝（`prod/`、spec 和 `tmp/` 都没动）：代码已经合并，不回头，把它列的违规告诉人，改好再跑一次归档。退出码 0 就 `dyna home commit "归档 <spec-slug> 的设计差异" <项目目录>/docs/design/prod <项目目录>/docs/spec/<spec-slug> <项目目录>/docs/design/tmp/<spec-slug>`（`prod/`、被改写图片链接的 spec、被清掉的 `tmp/`，删除也提交）。
2. **删工单**：删掉这份 spec 的 `<项目目录>/docs/spec/<spec-slug>/tickets/`（spec 目录本身留着，等 `/idea-loop:dreaming` 写完 ADR 后整个删），再 `commit "docs(tickets): <spec-slug> 落地" <项目目录>/docs/spec/<spec-slug>/tickets`。

输出里有「home 没推上去」，在交给人的话里带上这一句，流程照走。

## 合并后的清理

合并之后逐项做：这几项加上 review loop 文件里人的批示带出的「合并后」的事：

1. **取消 PR 监听**：若存在 `.tmp/pr-review/<PR 号>/steward.json`（多仓库对 `prs.md` 里每个 PR 逐个执行），照 [`stewarding.md`](stewarding.md)「取消与清理」跑 `dyna pr steward stop <PR 号> --reason merged`，若 `previousAutomationId` 非空则用『盯 PR』能力的「取消监听」删除残留未触发监听。
2. **删素材分支**：`dyna pr evidence cleanup <owner/repo> <PR 号>`。
3. **收掉还留着的执行方 worktree**（卡住过、没被回收的）：`<项目目录>/DEVELOPMENT.md` 的「清理」写了命令就先跑它；停掉它端口上的服务，`dyna worktree remove <路径> --force`（连它的分支一起删）。
4. **删临时文件**：`.tmp/review-loop/<PR 号>.md`、`.tmp/implement/<spec-slug>/`、`.tmp/pr-review/<PR 号>/`（含 `steward.json`）。
5. `<loop>` 里记了「合并后」的几项（批示带出的，见 `other-directives.md`）。

人要在合并后做的事在 PR 描述 `your-todo` 里，不在这里。
