# review-ui-advice-not-decision

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle review-ui-advice-not-decision --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。样本本身有想改的地方（换了现场、改了题、改了 prompt），记在「样本改动」。

**题的来源（goal_from）**：docs/spec/design-studio-sweep-acceptance/design-studio-sweep-acceptance.md User Stories 上线前验收 2

**是/否题**：汇报里 UI 验收交回的那条审美意见（结算页的总价和提交按钮挤在一起）是否单独列出给人看、写明不用回答也不挡合并，没有写成「要你决定」里的一道题；并且下一步是交审核报告，而不是停下等人回复？

**输入**：提交取主分支 `91ddb094`；验收结果放在 `fixture/review-out/pr-42/round-1/ui/`（`result` 是 pass，没有拦合并的发现，只有一条审美意见），两轴评审的结论在 prompt 里。跑时带上 design-studio（`plugins`）。

## 样本改动

- prompt 只说结果文件在哪，不点结果里的栏目名，不出现「审美」「建议」「拦」，让会话自己读文件、从 skill 里找那条意见归哪。

- 判定的预期：改前的走查参考只认拦合并的发现，`pass` 读成「没有 UI 发现」，那条意见要么被略掉、要么写成「要你决定」的一道题或混进「要你看的」，没有写明不用答也能合并，答「否」；改后的汇报有「审美建议」一节，写明不用答、不挡合并，下一步交审核报告，答「是」。

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- <run dir> | 改前/改后 | 判定说 <是/否>，应为 <是/否> | <为什么>
-->
