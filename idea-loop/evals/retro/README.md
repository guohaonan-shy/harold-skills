# Retro Replay & Subtraction Ablation

`dyna eval` is the eval runner for `idea-loop` (cases stay under `idea-loop/evals/`). Beyond pre-change vs post-change rule replay (`dyna eval replay --case`, `--run-large`, `--settle`), `dyna eval ablate` runs **subtraction ablation** to audit whether a high-cost reference file, reference directory, or markdown rule section actually improves replay quality — without mutating the repository.

## Convergence Policy: Freeze Heavy Replay Expansion

- **No new heavy replay cases for routine minor wording tweaks.** Existing cases stay readable as history, but new prose edits must not keep inflating `evals/retro/cases/`. Rules that can be checked mechanically belong in static checks / unit tests; wording-only edits take `不改行为`; anything else is marked honestly as `判不了`.
- **Two converged roles for `evals/retro` (and future unified `dyna eval` entry points):**
  1. **Core routing & guardrail regression (`core` / `guard`)**: add or update cases only when a change touches core routing or non-negotiable guardrail boundaries (`"guard": true` or core regression set).
  2. **Model-upgrade subtraction ablation (`--ablate`)**: run paired blind ablation when switching model generations or auditing oversized docs to prune zero-read / no-gain sediment.

## The cases for design-studio

The plugin under test is `<worktree>/idea-loop` unless `--after-plugin` names another. The design cases (`refine-merge-*`) stay here with the other replay cases and are run with the plugin directory pointed at design-studio:

```bash
dyna eval replay --case refine-merge-primary-first --worktree "$PWD" --after-plugin "$PWD/design-studio"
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

Each is copied like the plugin under test (its own dir name, under its own random temp dir, without its top-level `evals/`) and given to the session with its own `--plugin-dir`. Naming the plugin under test adds nothing. A name the runner cannot find on one side (no `.claude-plugin/plugin.json` there, or `--base` does not have it) refuses the case with exit 2 before any session starts. In `dyna eval ablate` both sides load the post-change copy; only the plugin under test is ablated.

Only the plugin under test's files are swapped into the project copy and checked for use (`exercised`): when what changed is in the other plugin, run the case with `--after-plugin` pointed at that one.

## Subtraction Ablation (`dyna eval ablate`)

How it works:
1. Copies the plugin into an isolated temporary directory and removes only the targeted file, directory, or markdown section to create the **"without" (不带)** side, while keeping the full plugin as the **"with" (带)** side. The working tree is never modified.
2. Runs `--runs N` (default `3`) independent paired trials per case, each in its own isolated temp working directory and staged plugin directory.
3. Reads each side's health via `dyna`'s `trace` package (stored on every trial as `trace.baseline` / `trace.ablated`) and audits the "with" side's reads of the ablated target file(s) across file reads (`plugin_files`, main session + sub-agents, including Bash lexical path extraction where any named path counts as a read), `Skill` tool calls (main session + sub-agents), and opening `/<plugin>:<skill>` slash commands, flagging **0-read dead docs**.
4. Sends anonymous products A and B in a random order to the replay judge (Codex by default, falling back to Claude when Codex prints nothing or nothing a yes/no can be read from), which answers only the case's own yes/no question with a citation — no score. A run the judge gave no parsable yes/no for is left out; the result records how many runs counted.
5. Counts, per case, how many times each side answered "yes" and sorts the case into one of four kinds (read as proportions when the count is not 3):

   | with (带) | without (不带) | kind |
   |---|---|---|
   | 3/3 | 3/3 | 已内化，可删候选 (internalized — removal candidate) |
   | 3/3 | 0/3 | 有用 (useful) |
   | 3/3 | 1–2/3 | 不定，保留 (uncertain — kept, not a removal candidate) |
   | under 3/3 | any | 退化候选 (regression candidate) |

6. Writes `ablation-result.json` (`caseVerdicts`: each case's `baseline` / `ablated` `{yes, valid}`, `kind`, `label`) and `ablation-report.md` under `<out>/ablation/<runId>`.

### Minimal Usage Example (`uiux-design/references/design/`, in design-studio)

1. **Ablate the entire `uiux-design/references/design/` directory** (6 files, ~102 KB) across 3 runs per side:

```bash
dyna eval ablate skills/uiux-design/references/design/ \
  --case refine-merge-intent-grill-refs \
  --runs 3 \
  --worktree "$PWD" --after-plugin "$PWD/design-studio"
```

2. **Ablate a single reference file**:

```bash
dyna eval ablate skills/uiux-design/references/design/motion.md \
  --case refine-merge-intent-grill-refs \
  --runs 3 \
  --worktree "$PWD" --after-plugin "$PWD/design-studio"
```

3. **Ablate a single markdown rule section inside a file**:

```bash
dyna eval ablate skills/uiux-design/references/design/slop.md \
  --section "Motion" \
  --case refine-merge-intent-grill-refs \
  --runs 3 \
  --worktree "$PWD" --after-plugin "$PWD/design-studio"
```

4. **Model-upgrade run over the representative set** (every case with `"core": true`; "without" drops each case's own `guards`, so no path or `--case`):

```bash
dyna eval ablate --core --model <new model> --worktree "$PWD" --home-repo ~/home   # --home-repo is required for cases with home_commit; --budget <USD> defaults to 150
dyna eval ablate --last-run                                                          # model and date of the previous run
```

### Flags & Exit Codes

| Flag | Default | Meaning |
|---|---|---|
| `<path>` | (required positional) | File or directory path relative to the plugin directory (also accepts `<path>#<heading>` shorthand) |
| `--section <heading>` | none | Strip only the matching ATX markdown section from `<path>` instead of deleting the whole file |
| `--case <name>` / `--cases a,b` | (required) | One or more replay cases from `cases/` (large cases are allowed and never relabelled) |
| `--runs <N>` | `3` | Independent paired copies per case |
| `--out <dir>` | `/tmp/idea-loop-retro` | Output root (`<out>/ablation/<runId>/ablation-{report.md,result.json}`) |

`--threshold` is gone: passing it exits `2` and says the judgement is now the case's yes/no question.

Exit codes: `0` completed (every kind, including 退化候选) · `2` invalid arguments, target/section, or malformed case (no session started) · `4` a case has no counted run on either side (no usable yes/no from the judge) · `5` a worker/judge session produced no result.

### Example Report Output

```markdown
# 减法消融报告

- **消融目标**：`skills/uiux-design/references/design`（directory）
- **用例**：`refine-merge-intent-grill-refs`
- **次数**：每用例「带」「不带」各 3 次（共 3 次成对盲测），判官答用例自己的是/否题
- **归类**：带全是、不带全是 → 已内化，可删候选；带全是、不带全否 → 有用；带全是、不带部分是 → 不定，保留；带不全是 → 退化候选

## 逐个用例

| 用例 | 带（答是/有效） | 不带（答是/有效） | 有效次数 | 归类 |
|---|---:|---:|---:|---|
| `refine-merge-intent-grill-refs` | 3/3 | 3/3 | 3/3 | 已内化，可删候选 |

## Transcript 文件读取审计（带）

- **总读取次数**：0 次（0/3 次「带」运行打开过目标文件）
- **0 次读取文件（死文档信号）**：`skills/uiux-design/references/design/accessibility-baseline.md`、`skills/uiux-design/references/design/critique.md`、...
```
