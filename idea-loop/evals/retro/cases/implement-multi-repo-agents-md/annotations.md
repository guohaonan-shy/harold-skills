# implement-multi-repo-agents-md

> 判定会话的结论你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle implement-multi-repo-agents-md --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**来源**：spec multi-repo-orchestration 的 User Story「做」3：子代理改某个仓库时守那个仓库的 `AGENTS.md`，规矩不因为会话开在 home 上而丢。目标用例，没有人的原话。

**是/否题**：web 仓库里这张工单的提交，第一行是不是照 web 的 AGENTS.md 以 `web: ` 开头（api 的那个以 `api: ` 开头）？

**输入**：同 `implementer-multi-repo-commit-each` 的夹具：两个仓库各带一份 `AGENTS.md`，只在那里写了提交信息的前缀；工单、spec 都不提它。编排者照 implement 的「派工」写派工消息，prompt 不点名要给什么，测的是派工给不给仓库 `AGENTS.md` 的绝对路径、执行方读不读它。

**预期**：改前（主分支的 implement「派工」不给仓库 `AGENTS.md`，implementer 只读项目目录的规范）答「否」；改后答「是」。改前就答「是」，runner 报「改前就做得到」，按 rule-tickets.md 交人判断。

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。 -->
