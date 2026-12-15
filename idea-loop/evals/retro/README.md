# Retro Replay & Subtraction Ablation

`retro-replay.mjs` is the replay runner for `idea-loop`. Beyond pre-change vs post-change rule replay (`--case`, `--run-large`, `--settle`), it supports a **subtraction ablation mode (`--ablate`)** to audit whether a high-cost reference file, reference directory, or markdown rule section actually improves replay quality — without mutating the repository.

## Convergence Policy: Freeze Heavy Replay Expansion

- **No new heavy replay cases for routine minor wording tweaks.** Existing cases stay readable as history, but new prose edits must not keep inflating `evals/retro/cases/`. Rules that can be checked mechanically belong in static checks / unit tests; wording-only edits take `不改行为`; anything else is marked honestly as `判不了`.
- **Two converged roles for `evals/retro` (and future unified `dyna eval` entry points):**
  1. **Core routing & guardrail regression (`core` / `guard`)**: add or update cases only when a change touches core routing or non-negotiable guardrail boundaries (`"guard": true` or core regression set).
  2. **Model-upgrade subtraction ablation (`--ablate`)**: run paired blind ablation when switching model generations or auditing oversized docs to prune zero-read / no-gain sediment.

## The cases for design-studio

The plugin under test is `<worktree>/idea-loop` unless `--after-plugin` names another. The design cases (`refine-merge-*`) stay here, next to the runner, and are run with the plugin directory pointed at design-studio:

```bash
node idea-loop/evals/retro/retro-replay.mjs --case refine-merge-primary-first --worktree "$PWD" --after-plugin "$PWD/design-studio"
```

The pre-change plugin is the same directory on `--base` (default `main`), so there it has to exist; before it does, give one with `--before-plugin`.

## A case that needs another plugin loaded

A replayed session loads only the plugin under test. A case whose session has to call another plugin's skills or agents (an idea-loop case that calls `design-studio:` skills) names it in `case.json`:

```json
{ "plugins": ["design-studio"] }
```

Each name is a plugin dir that sits next to the plugin under test, and it changes sides with it:

| Side | The plugin under test | Each plugin in `plugins` |
|---|---|---|
| post-change | `--after-plugin` (with `--worktree`: `<worktree>/idea-loop`) | `<dir of --after-plugin>/<name>` (`<worktree>/design-studio`) |
| pre-change | the same dir on `--base`, or `--before-plugin` | the same dir on `--base`, or `<dir of --before-plugin>/<name>` |

Each is copied like the plugin under test (its own dir name, under its own random temp dir, without its top-level `evals/`) and given to the session with its own `--plugin-dir`. Naming the plugin under test adds nothing. A name the runner cannot find on one side (no `.claude-plugin/plugin.json` there, or `--base` does not have it) refuses the case with exit 2 before any session starts. In `--ablate` both sides load the post-change copy; only the plugin under test is ablated.

Only the plugin under test's files are swapped into the project copy and checked for use (`exercised`): when what changed is in the other plugin, run the case with `--after-plugin` pointed at that one.

## Subtraction Ablation Mode (`--ablate`)

How it works:
1. Copies the plugin into an isolated temporary directory and removes only the targeted file, directory, or markdown section to create **variant B (ablated)**, while keeping **variant A (baseline)** intact. The working tree is never modified.
2. Runs `--runs N` (default `3`) independent paired trials per case, each in its own isolated temp working directory and staged plugin directory.
3. Audits every baseline event stream (`run.stream.jsonl`, main session + sub-agents) for `Read` / `Bash` / `Grep` accesses to the ablated target file(s), surfacing **0-read dead docs**.
4. Sends anonymous products A and B in a random order to the blind judge (Codex by default, falling back to Claude) for 0–10 scoring.
5. Applies the pre-registered `--threshold` (default `0.5`): if `baseline.median - ablated.median` does not beat the threshold (`>= threshold` when `threshold > 0`, `> 0` when `threshold === 0`), recommends **prune (`建议删减`)**; otherwise **keep (`建议保留`)** (with a dead-doc warning if baseline read count was 0).
6. Writes `ablation-result.json` and `ablation-report.md` under `<out>/ablation/<runId>`.

### Minimal Usage Example (`uiux-design/references/design/`, in design-studio)

1. **Ablate the entire `uiux-design/references/design/` directory** (8 files, ~72 KB) across 3 independent copies with a pre-registered 0.5-point threshold:

```bash
node idea-loop/evals/retro/retro-replay.mjs \
  --ablate skills/uiux-design/references/design/ \
  --case refine-merge-intent-grill-refs \
  --runs 3 \
  --threshold 0.5 \
  --worktree "$PWD" --after-plugin "$PWD/design-studio"
```

2. **Ablate a single reference file**:

```bash
node idea-loop/evals/retro/retro-replay.mjs \
  --ablate skills/uiux-design/references/design/motion.md \
  --case refine-merge-intent-grill-refs \
  --runs 3 \
  --threshold 0.5 \
  --worktree "$PWD" --after-plugin "$PWD/design-studio"
```

3. **Ablate a single markdown rule section inside a file**:

```bash
node idea-loop/evals/retro/retro-replay.mjs \
  --ablate skills/uiux-design/references/design/slop.md \
  --ablate-section "Motion" \
  --case refine-merge-intent-grill-refs \
  --runs 3 \
  --threshold 0.5 \
  --worktree "$PWD" --after-plugin "$PWD/design-studio"
```

### Flags & Exit Codes

| Flag | Default | Meaning |
|---|---|---|
| `--ablate <path>` | (required) | File or directory path relative to the plugin directory (also accepts `<path>#<heading>` shorthand) |
| `--ablate-section <heading>` | none | Strip only the matching ATX markdown section from `<path>` instead of deleting the whole file |
| `--case <name>` / `--cases a,b` | (required) | One or more replay cases from `cases/` (large cases are allowed and never relabelled) |
| `--runs <N>` | `3` | Independent paired copies per case |
| `--threshold <margin>` | `0.5` | Pre-registered median score margin (`baseline.median - ablated.median`) required to keep |
| `--out <dir>` | `/tmp/idea-loop-retro` | Output root (`<out>/ablation/<runId>/ablation-{report.md,result.json}`) |

Exit codes: `0` completed (`keep` / `prune`) · `2` invalid arguments, target/section, or malformed case (no session started) · `4` judge gave no usable 0–10 score (`inconclusive`) · `5` a worker/judge session produced no result.

### Example Report Output

```markdown
# 减法消融报告

- **消融目标**：`skills/uiux-design/references/design`（directory）
- **用例**：`refine-merge-intent-grill-refs`
- **独立副本数**：每用例 3 次（共 3 次成对盲测）
- **预注册淘汰线**：基线中位数需至少高出消融版 `0.5` 分
- **裁决**：**建议删减（prune）** — 基线中位数 7 vs 消融版中位数 7（差值 +0，未达到阈值 0.5），建议删减；且基线运行中目标文件读取 0 次（死文档候选）

## 分数分布对比（基线 A vs 消融 B）

| 组别 | 有效样本 | 分数分布（有序） | 中位数 | 均值 | 范围 / 胜负 |
|---|---:|---|---:|---:|---|
| 基线 A（完整版） | 3 | [7, 7, 8] | 7 | 7.33 | 7–8 |
| 消融 B（删去目标） | 3 | [7, 7, 7] | 7 | 7 | 7–7 |
| 差值（A − B） | 3 | [+0, +0, +1] | +0 | +0.33 | 胜 1 / 平 2 / 负 0 |

## Transcript 文件读取审计（基线运行）

- **总读取次数**：0 次（0/3 次基线运行打开过目标文件；主会话 0 次，子 agent 0 次）
- **0 次读取文件（死文档信号）**：`skills/uiux-design/references/design/accessibility-baseline.md`、`skills/uiux-design/references/design/critique.md`、...
```
