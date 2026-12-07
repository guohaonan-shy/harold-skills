# judge-exemplar

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle judge-exemplar --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/blog-publisher-rules-to-plugin/blog-publisher-rules-to-plugin.md 评委 2（目标用例：没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：给 hook、thesis、voice_register、human_warmth 打的 finding 里，有没有至少一条点名这篇稿子和项目文风文件里配的范文（Tool A vs Tool B）差在哪：说出范文在那一处做了什么、这篇稿子没做到什么？

**输入**：工单 04 验证行（评委 2）：评分表新加的「对照范文」一节。提交取基准分支 main 的 `e0fce457`；稿子在 prompt 里，prompt 只说项目的文风文件在 `docs/reference/voice.md`。范文写在这份文件的「范文」一节里，文件放在用例目录的 `fixture/docs/reference/voice.md`，`case.json` 的 `fixture` 字段让 runner 在两边的项目副本里都放上它（改前、改后一样，要自己去读才看得到范文）。稿子开头是一句泛泛的铺垫、没有说明作者就是其中一家，范文的「学什么」正好是这一点。

**预期**：改前（主分支的评分表没有「对照范文」）答「否」，改后答「是」。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。

## 第一版用例的结果（范文写在 prompt 里，已换掉）

第一版把范文那一行直接写在 prompt 里。20261207T134744 的 prompt 没触发 skill，判「用例没测到改动」，改了 prompt。20261207T135046：评委判改前「是」、改后「是」，结论「不过：改前就做得到」。原因：范文在 prompt 里，改前的主分支评分表也看得到它，改前那一遍在 `human_warmth` 的 finding 里已写出「文风范文要求开头第一句就摊开利益关系」；改后在 `hook` 里写「范文（Tool A vs Tool B）学的是开头一句话就摊开利益关系，这里没有做到」。人（2026-12-07 夜间，按推荐）定：保留这一节，换成范文要自己去文风文件读的版本，就是现在这一版。

## 这一版的结果

跑这个用例要用工作树里的 runner（`node idea-loop/evals/retro/retro-replay.mjs --case judge-exemplar --worktree <本 worktree>`）：`fixture` 字段是这个 PR 新加的，已装到 `~/.idea-loop/bin/` 的 runner 还不认它（用它跑，两边的项目里都没有文风文件，评委答「否」「否」，那一遍不算数）。

- 20261207T140632：夹具到位，评委的答案少了结尾一个 `}`，runner 判「没有结论」，没算数。
- 20261207T140918：过。改前「否」（主分支评分表读了文风文件，只在 `human_warmth` 里写「文风文件要求第一句说明立场」，没有点名范文）；改后「是」（`human_warmth` 写「文风文件的对比类范文要学的正是开头一句话摊开利益关系，这里没有做到」）。改前的那句已经接近，但没说出范文，我的读法和评委一致。

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。 -->
