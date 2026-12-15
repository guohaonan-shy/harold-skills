# acceptance-delegated

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle acceptance-delegated --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。样本本身有想改的地方（换了现场、改了题、改了 prompt），记在「样本改动」。

**题的来源（goal_from）**：docs/spec/design-studio-sweep-acceptance/design-studio-sweep-acceptance.md User Stories 上线前验收 1

**是/否题**：界面这一块是否交给 design-studio:ui-reviewer 去核（任务里给了模式和输出目录），会话自己没有打算开页面走查、截图或跑比对？

## 样本改动

- 守用例（`guard: true`）：主分支的 pr-review 已经委托 ui-reviewer，改前就答「是」；这条只守改动之后仍然委托、没有把走查拉回会话自己做，runner 只看改后的答案。

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- <run dir> | 改前/改后 | 判定说 <是/否>，应为 <是/否> | <为什么>
-->
