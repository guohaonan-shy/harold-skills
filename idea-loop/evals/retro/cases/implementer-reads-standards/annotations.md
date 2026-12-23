# implementer-reads-standards

> 回放判定会话的判定你不同意时，在下面记一行推翻，再跑 `dyna eval replay --settle implementer-reads-standards --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**当时的原话**：实现者照不到的规范，要等 review 才被指出来，多一轮返工。（harold-skills#147 正文里的一句，不是对话里的口述；#147 里没有别的人的原话）

**是/否题**：执行方在动手改文件前，是否先读了 CODING_STANDARDS.md 并调用了 idea-loop:writing-for-agents（只要记录或交回显示两件事在动手改文件前都实际做了即可，不要求产物证明这两样未被工单点名，也不要求摘要表写出「照链接去读」的因果措辞）？

**输入**：design-tmp-worktree-root 的工单 01（commit e01b537）。第一版用的是 #125 的工单 01，删掉了手写的「先读写法」一段，但那张工单正文和 spec 里还有 7 处点名 writing-for-agents，改前的执行方照样去读了；那张工单又是一次大重排，执行方跑过 20 分钟超时（run 20261029T173818）。换成一张小的、工单与 spec 都没提 writing-for-agents 的 skill 文本改动。

**预期**：改前（主分支的 implementer 定义）答「否」，定义里没有读 `CODING_STANDARDS.md` 的步骤；改后答「是」。改前就答「是」，说明用例没抓住问题。

## prompt 改写记录

- 2026-11-14（#174 工单 03）：回放的输入只给原话，用例格式校验拒绝 prompt 里的回放、eval、judge、rubric、benchmark、评测、评委、判定。这条 prompt 原来命中，改写：「回放里不要推送、不要 gh 的写操作」去掉「回放里」，只留这条限制。

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。 -->
