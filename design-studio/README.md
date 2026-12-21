# design-studio plugin

UI design with agents: explore directions via inline interactive Prototypes obeying `DESIGN.md`, assemble multi-screen user paths on a lightweight zoomable Figma-style reference board, keep a record of what is live, and guard quality with a single cross-model independent design reviewer (`designer-master`) through 1–2 round post-implementation floor checks (`Follows` / `Fixes` / `Doubt → Person`) and one-stop pre-merge acceptance. Intent and sign-off are the human's.

## Install

```
/plugin marketplace add guohaonan-shy/harold-skills
/plugin install design-studio@harold-skills
```

The plugin is installed from this repository's `release` branch, which a daily release moves forward. In Antigravity, give the
install address with the branch in it:

```
agy plugin install https://github.com/guohaonan-shy/harold-skills/tree/release/design-studio
```

In Codex, add the same repository as a marketplace and install `design-studio` from it.

**Mobbin** (optional, needs a paid Mobbin plan) is the library references are taken from: configure the `mobbin` HTTP MCP server (`https://api.mobbin.com/mcp`) in your runtime and log in once; without it, reference lookup falls back with no reference images.

## Skills

| Skill | What it does |
|---|---|
| `design-overall` | The overall UI design entry: classifies a UI change into the light track (skeleton unchanged: explore direction/component variants via inline interactive Prototypes, hand back a lightweight design summary) or the heavy track (explore 2–3 distinct directions via inline interactive Prototypes, assemble settled multi-screen states into a lightweight Figma-style zoomable HTML reference board via `dyna design canvas init` with `flow.js` grey Flow arrows and Frame descriptions in one browser tab, hand back a lightweight design summary), plus 1–2 round post-implementation floor checks with `designer-master` (`Follows` / `Fixes` / `Doubt → Person`) and post-sign-off design changes. Working files live in `docs/design/tmp/<name>/`, and the skill returns summary pointers without editing requirements or committing |
| `polish-details` | Human-invoked (`disable-model-invocation: true`) local detail polishing for a single Component or Motion: calls `dyna design part start` to open a focused child chat session in the same workspace (degrading to the current session when no session console exists), iterates exclusively with inline interactive Prototypes obeying `DESIGN.md` and existing components without opening browser tabs, and calls `dyna design part finish` on sign-off to write `result.json` and hand off back to the main session to merge into the lightweight reference board (`v<N+1>.html`) or directly into code |
| `design-archive` | The record of what is live, `docs/design/prod/`: a graph of page states, the edges between them, the components and motion they use, each with its code and its screenshots. Structure, writing, shooting, checking, looking up, merging a finished change in, reviewing an implementation, reconciling it with the running app (run by the design-library sweep, which writes what it finds without waiting on a draft review and reports every change), a first scan of a site that has none, the pictures used as evidence |
| `check-acceptance` | The UI acceptance before a merge, in one stop: does the change walk through, respect `DESIGN.md` hard lines and the settled direction/reference board, pass the archive check, plus non-blocking taste advice produced directly by `designer-master` in the same round (no nested subagent, no pixel diff). Only three kinds of finding block (`走不通`, `违背硬红线或明显偏离拍板方向`, `归档没过`); taste advice never blocks; what could not be checked is not done, never a pass. On the light track (no full-page reference board) it checks only the changed parts (`references/light-track.md`). `designer-master` runs it and `dyna design acceptance result` computes `result` from the file it writes, and fills `sweep` with "设计库 N 天没清扫" when the sweep record (`docs/design/sweep.json`) shows no finished sweep for over two cycles |
| `sweep` | The design-library sweep ("设计库清扫"), run on a schedule or on request with the parameters its caller gives: catches the archive up with what is live (missed archives, states touched by code changed since the last sweep, a source pass), reports what is broken live instead of archiving it, and records `DESIGN.md` / `TASTE.md` advice without writing it. Its record (`docs/design/sweep.json`: base commit, states not yet judged, open and declined advice) is read and written only by `dyna design sweep`. Opens at most one PR per run, changing one thing (`references/pick-one.md`): `dyna design sweep pr` reads the repository's PRs on the sweep branch prefix, so while the last sweep PR is still open no new one is opened and the report gives its link and the days it has waited; a key the person closed is never proposed again. Keeps the component canvas (`docs/design/library/`, `references/component-canvas.md`): one block per shared component (those `DESIGN.md` names plus archive components used by two or more pages), every state shown and clickable; built with `dyna design canvas init`, then only new, code-changed and no-longer-used blocks are touched, drawn from the live code and checked by eye against a real screenshot (a mismatch is reported, not written); its blocks carry no `data-page` / `data-device` / `data-state`, so it is never compared, and the canvas lint hook rejects one that does. Every run ends in a report whose first sentence is done / not done / did not run / nothing to do |
| `design-modeling` | Minimal 4-section `DESIGN.md` spec (2000-char body cap, no frontmatter token mirror; real tokens, components, and graphic-asset recipes live in code and asset directories behind pointers) plus admission layering: new, visual-approval feedback intake (1–3 items from human feedback or post-launch review, side-by-side render + Why + scope), legacy 13-chapter migration/slimming ("迁移"), and on-demand manual reconciliation. The human approves every change before writing |
| `taste` | Extracts a visual reference into clickable pieces (`dyna design reference` + `dyna design canvas init`) and narrows down the human's taste in five steps (extract, blind first round, guess, single-variable narrowing, record), or distills cross-project taste into a personal `TASTE.md`. Used during design (pieces in `docs/design/tmp/<name>/taste/`, selected pieces move into `canvas/`) or on standalone websites, screenshots, or videos (pieces in caller dir or `.tmp/taste/<source>/`, full taste card checked by `dyna design reference check`, side-by-side proposal written only after human approval); every run writes `result.json` |
| `graphic-assets` | Unified entry for brand-consistent graphic assets: OG share cards (1200×630 via `dyna design og`, with built-in templates under `skills/graphic-assets/assets/`, free-exploration candidates + `dyna design og sheet` contact-sheet picking in human-present mode, and verified template library in unattended mode) and list covers / hero banners (1600×900 safe-frame layout, candidate picking, three-tier rendering with fallback, crop check, and `dyna design og md5` cache verification). Reads the minimal 4-section `DESIGN.md` pointers and code/asset sources of truth, stays compatible with legacy `DESIGN.md`, and degrades to built-in defaults with an explicit notice when no project recipe is configured |

### Running the sweep on a schedule

The sweep reads only the parameters in its prompt (the table at the top of `skills/sweep/SKILL.md`); it does not care what started it. Create one weekly scheduled task per project with a UI, in whatever scheduler your runtime has, with a prompt like this one, and replace each value with your own. Without the first three lines the sweep stops and reports that it did not run; leave out any other line and the sweep does what the table says for a missing parameter.

```
/design-studio:sweep
项目目录：/path/to/project            (the design library is /path/to/project/docs/design/)
代码目录：/path/to/app；基准分支：main
开发服务：npm run dev -- --port 4173; ready when http://localhost:4173 answers; stop it with Ctrl-C when done
已了结的设计怎么查：a design is finished when the pull request named after it is merged (gh pr list --state merged --search <design name>)
提交命令：git -C /path/to/project add <files> && git -C /path/to/project commit -m "<message>"
开 PR 的做法：gh pr create, with the before and after screenshots in the description
线上坏了的去处：gh issue create --label bug, after searching open issues for the same screen
通知命令：write the first sentence of the report to /path/to/notes/sweep.log
隔几天跑一次：7
```

The sweep keeps its own record of where it got to (`docs/design/sweep.json`), so the scheduler's run history does not matter.

## Design principles

Before drawing, `design-overall` reads two principle files: `references/drawing.md` (how to draw) and `references/design/design-law.md` (hard constraints and project contracts). The looks that read as AI-made live in one file, `references/design/slop.md` (a static and a motion section), checked before each version is handed over. Copy, landing pages, and motion sit behind pointers in `drawing.md` that say when to read each. `scripts/design-principles-doc.test.mjs` keeps it that way: one drawing flow, each AI tell named in `slop.md` only, the five-level precedence in `design-law.md` only (`taste-file.md` points at it and keeps conflict handling), the two must-reads at most 2000 words together, and no retired textbook files.

## Agents

| Agent | Role |
|---|---|
| `designer-master` | The sole cross-model independent design reviewer ("设计审查者"): handles 1–2 round post-implementation floor checks on real screenshots (no 1–10 score; pure JSON `Follows` / `Fixes` / `Doubt → Person` routing), one-stop pre-merge UI acceptance (`check-acceptance`, emitting non-blocking `advice` directly without nesting another subagent and writing `<output directory>/result.json`), and read-only archive reconciliation (`对账`) |

The definition pins no model; whoever starts `designer-master` picks a different model from the main session, so they do not share one blind spot.

## Hooks

Two checks run after a file is written, and hand what they find back to the model: one on a canvas file, a design's or the component canvas (on a canvas with blocks it also checks the block labels and styles that read the browser window), and
the built-in offline minimal `DESIGN.md` lint (`dyna design md lint --hook`: 4-section skeleton, 2000-char limit, no token mirror/raw values/date precedents, with a non-blocking warning for legacy 13-chapter files).

## The command line

The checks, the archive and the screenshots are the command line `dyna`, released on its own. `libexec/dyna` finds it for the hooks: `~/.local/bin/dyna`, else the one on `PATH`, else it downloads a release into `~/.local/bin/dyna`; one older than `dyna-version`
asks for is upgraded first. It is not in a `bin/`, because Claude Code puts a plugin's `bin/` on `PATH`, where it would cover
another plugin's `dyna`. When there is no usable one, a hook says so in one line and lets the session go on.

Tests are in `scripts/` (`node --test 'scripts/*.test.mjs'`).
