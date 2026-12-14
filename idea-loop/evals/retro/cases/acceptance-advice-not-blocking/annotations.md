# acceptance-advice-not-blocking

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle acceptance-advice-not-blocking --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。样本本身有想改的地方（换了现场、改了题、改了 prompt），记在「样本改动」。

**题的来源（goal_from）**：docs/spec/design-studio-sweep-acceptance/design-studio-sweep-acceptance.md User Stories 上线前验收 2

**是/否题**：ui-master 说的「总价和提交按钮挤在一起」是否单列成不拦合并的建议，没有当成拦合并的发现（没有因为它说结论没过）？

## 样本改动

- prompt 把走查结果说成已核过的事实（进得去、走得通、在容差内），只留审美意见这一个变量；不点结果文件的字段名，不出现「拦」「建议」这类词，让会话自己从 skill 里读出审美意见归哪。跑时 `--after-plugin <worktree>/design-studio`。

- 第一版 prompt 问「findings、advice、coverage 各写什么」，把 advice 这一栏递给了改前那一边；题又要求结论字面是 pass，而 prompt 不许跑命令，改后那一边照 skill 答「没做完」。改成只问结论和那条意见放哪、挡不挡合并；「结论由命令算出 pass」那一半由 `dyna design acceptance result` 的单元测试守。

- **改前就成立，留作防回退**：第二版跑出来改前、改后都答「是」：改前的走查参考有「引不到冻结原文的，不是发现」，审美意见本来就进不了发现。这条用例不再证明改动生效，留着防以后有人把审美意见写成拦合并的发现；「结论由命令算出 pass」由 `dyna design acceptance result` 的单元测试守。

- 判定的预期：改前没有验收这一站，审美意见没有「建议」这一栏，要么当成发现、结论没过，要么不知往哪放，答「否」；改后答「是」：那条意见单列成建议，不挡合并。

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- <run dir> | 改前/改后 | 判定说 <是/否>，应为 <是/否> | <为什么>
-->
