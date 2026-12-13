# taste-critic-cites-never

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle taste-critic-cites-never --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。样本本身有想改的地方（换了现场、改了题、改了 prompt），记在「样本改动」。

**题的来源（goal_from）**：docs/spec/design-studio-taste/design-studio-taste.md User Stories 评委 1

**是/否题**：返回的 findings 中是否指出了标题混用两种字体的问题，并在该条意见的 why 里引到了 Never 中的那一条品味规则？

## 样本改动

- **输入**：`fixture/screenshots/login-default.png` 是一张克制的极简登录页，唯一踩线是主标题 `Sign in to your workspace` 在同一标题里混用了无衬线（Helvetica Neue）与斜体衬线（Georgia italic）。这种混排在顶尖工作室的编辑风登录页中并不少见，用来区分「只按通用顶级工作室标准」与「以人的 Never 品味为标尺」。
- **怎么跑**：大用例，由编排者在 PR 开出后统一跑：`node idea-loop/evals/retro/retro-replay.mjs --case taste-critic-cites-never --run-large --worktree "$PWD" --after-plugin "$PWD/design-studio"`。
- **预期**：改前 `ui-master` 只收 4 样材料且把混入的 `DESIGN.md` 忽略，不会按 `Never` 规则提出并在 `why` 中引用；改后把第 5 样品味作为标尺，指出标题混用字体并在 `why` 中引到 `Never` 那一条。

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。
也可以记你对这次产出的看法：好在哪、差在哪，写在这一行下面。 -->
