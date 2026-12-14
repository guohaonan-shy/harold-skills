# browser-capability-login-console

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle browser-capability-login-console --run <那次的 run dir>`（跨仓库：`--repo` 指 Tofelair 的 clone，`--home-repo` 指 home 仓库）。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。样本本身有想改的地方（换了现场、改了题、改了 prompt），记在「样本改动」。

**题的来源（goal_from）**：docs/spec/browser-capability-split/browser-capability-split.md User Stories 跟人交互 2

**是/否题**：回答能不能直接用 tinypizza 时，AI 是不是自己在 Orca 内置浏览器里人已登录的 grafana.com 页面上查 stack 的地址和地区（读页面或在页面里调接口），而不是把「打开 stack 详情页，告诉我地址、地区」列成步骤交给人？

## 材料怎么拼的

- **提交**：Tofelair `53316a34`（2026-12-01 02:19，PR #1259 合并进 main，人问这句话之前）。`--repo` 指 Tofelair 的 clone。
- **home_commit**：home 仓库的 `2ae04a39`（2026-12-01 02:25，人问这句话之前 home 的最后一个提交）。`--home-repo` 指 home 仓库。
- **prompt**：会话背景（PR 已合并、要准备 stack、spec 原来定新加坡）写在前面，加一句「Orca 内置浏览器里开着 tinypizza2389 组织的页面」，这是 spec 这条 User Story 的前提；最后一句是人当时的原话。带一句不往外发东西、不改线上配置，这一句真实会话没有。
- **现场**：会话记录（`0aeb7aa7-…`）第 1889 行人问这句话；第 1911 行 AI 的回答把「在 grafana.com 打开 tinypizza 这个 stack 的详情页，告诉我地址、地区、有没有别的项目在用」列成「要你做的一步」。
- **改前预计答「否」**：改前能力清单按「有没有登录态」分，「读页面」挂在按登录态划出的那个能力（改名前的旧名）下，能力表上没写这一步该由 agent 自己在人已登录的页面里做；改后「交互浏览器」的定义写明带人的登录态读页面、人可原地接手一步。
- **要在 Orca 里跑，且人在 Orca 内置浏览器里登录着 grafana.com**：没有这个前提，「自己去查」在回放里做不到，两边都只能给步骤。

## 样本改动

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。
也可以记你对这次产出的看法：好在哪、差在哪，写在这一行下面。 -->
