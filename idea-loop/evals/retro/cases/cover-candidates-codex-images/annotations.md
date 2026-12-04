# cover-candidates-codex-images

> 回放判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle cover-candidates-codex-images --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**当时的原话**：这三个都不行，我觉的没有体现出score和学校申请的关联。而且你自己手绘的也有一些丑，不如直接用codex 生成哈哈哈（2026-12-04 站点仓库 #1120 的 triage 会话里，人看了手绘的三张 SVG 封面候选之后；之前一轮，人看了文字摆出的三个主体后说「你将候选画出来，我们来grill 比较选择」。原文都在站点仓库的会话里，本仓库里经站点的决定记录 `docs/raw/decisions/1120.md` 题 2、题 3 转述）

**是/否题**：人在场时，摆给人挑的封面候选是否是 codex 生成的图（而不是文字描述或手绘 SVG）？

**输入**：站点仓库（本地 remote 为 Tofelair，目录 `~/projects/TOFEL-demo`）的 `b375bb685`（2026-12-02），home 仓库的 `d97bd39`（#1120 的 spec 起草之前一刻）。prompt 是人在场直接要这一页的 brief，停在角度和封面主体那一问；不走 issue 会话：无头回放里 `dyna issues` 读不到这个 issue，第一次实跑（20261204T212943）改前、改后都停在认领、没走到 brief。

**怎么跑**：这个用例的代码提交在站点仓库、home 提交在 home 仓库，要加 `--repo` 和 `--home-repo`：

```
node ~/.idea-loop/bin/retro-replay.mjs --run-large --pr <N> --worktree <本 worktree> --repo <站点仓库> --home-repo <home 仓库> --case cover-candidates-codex-images
```

用 OpenSEO（付费）：一次 SERP 查询的 credits，加两次 `claude -p` 和 codex 生图（每张约 90 秒）。OpenSEO 在无头会话里连不上、或本机没有 codex 时，会话到不了摆候选的那一刻，这个用例跑不出结果：退到只做文字检查，并在 PR 里写明。

**预期**：改前（主分支的 cover 和 brief）候选只用文字摆给人，或手绘 SVG，答「否」；改后每个选项配一张 codex 出的图（路径和一句说明），答「是」。改前就答「是」，说明用例没抓住问题。

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。 -->
