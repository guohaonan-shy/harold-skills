# design-studio plugin

UI design with agents: settle what the human wants, polish a high-fidelity canvas, freeze it on the human's
signature, keep a record of what is live, and check an implementation against it. Intent is the human's, the canvas is the
designer agent's, the signature is the human's again.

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

**Mobbin** (optional, needs a paid Mobbin plan) is the library references are taken from: log in once through `/mcp`.

## Skills

| Skill | What it does |
|---|---|
| `uiux-design` | The design entry: from the first intent to a frozen canvas, in three phases. The intent grill (reads existing taste and ruled-out archive notes first, looks at peers before Mobbin, uses `taste` in the session to narrow down preferences and write `intent.md`, builds a primary-viewport prototype), polishing (designer and critic take turns by themselves with pasted taste rules; stops on a direction opinion, a high enough score, no progress, or eight rounds), and the other viewports once the primary one is signed (without taste rules). The canvas is a zoomable HTML file (`dyna design canvas init`) with every viewport and state as a block of its own, opened from `file://`; when the session stops it shows the blocks to look at and puts the decisions in the conversation, with no page to publish. Working files are in `docs/design/tmp/<name>/` (with clickable pieces in `taste/`, excluded on freeze); freeze and abandonment route every ruled-out item before finishing. The result is `canvas/freeze.json` (the signed canvas, the matrix, tolerances, the figures, the files written), which whoever asked takes from there: the skill edits no requirements file and commits nothing |
| `design-archive` | The record of what is live, `docs/design/prod/`: a graph of page states, the edges between them, the components and motion they use, each with its code and its screenshots. Structure, writing, shooting, checking, looking up, merging a finished change in, reviewing an implementation, reconciling it with the running app (say "对账设计档案": the findings are put to the human, and only what the human agrees to is written), a first scan of a site that has none, the pictures used as evidence |
| `design-modeling` | What a project's `DESIGN.md` may hold (including the `## Taste` chapter and admission layering) and how it is written: new, distilled from candidates ("蒸馏候选"), one rule on the spot ("记一条视觉规则"), reconciled with the code, or closed out from a taste interview. The human agrees to every wording before it is written |
| `design-change-sync` | A change accepted after the freeze, put back into the canvas: the designer edits only the affected cells, the critic gives opinions on them, the human decides; showing the human and committing are the caller's |
| `taste` | Extracts a visual reference into clickable pieces (`dyna design reference` + `dyna design canvas init`) and narrows down the human's taste in five steps (extract, blind first round, guess, single-variable narrowing, record), or distills cross-project taste into a personal `TASTE.md`. Used during design (pieces in `docs/design/tmp/<name>/taste/`, selected pieces move into `canvas/`) or on standalone websites, screenshots, or videos (pieces in caller dir or `.tmp/taste/<source>/`, full taste card checked by `dyna design reference check`, side-by-side proposal written only after human approval); every run writes `result.json` |

## Agents

| Agent | Role |
|---|---|
| `uiux-imaginer` | Reference lookup and piece extraction: looks at peers first then Mobbin, measures and extracts clickable pieces into `taste/` for the first round |
| `designer` | The only editor of the canvas |
| `ui-master` | The critic: sees screenshots and optional pasted taste rules only, a fresh one each time. It is an advisor: it lists the biggest gaps (citing violated `Never` items), each `direction`, `pattern` or `craft`, assesses the human's reasoning and gives a score; whether to stop is never its call |
| `ui-reviewer` | Walks an implementation against the frozen canvas and the archive: each round, for the archive, or to reconcile. Whoever starts it gives the inputs its definition lists (mode, design name, project, code and output directories, …) and reads `<output directory>/result.json`: `pass`, `fail`, `incomplete` or `skipped`, with the findings |
| `design-steward` | Keeps `DESIGN.md`: proposes the changes a distillation or a reconcile finds, with evidence; writes none of them |

The definitions pin no model; whoever starts them picks one. Give the critic and the designer different models, so
they do not share one blind spot.

## Hooks and MCP servers

Two checks run after a file is written, and hand what they find back to the model: one on a canvas file (on a canvas with blocks it also checks the block labels and styles that read the browser window), and
the official `@google/design.md` lint on `DESIGN.md`. Two MCP servers: `design-archive` (read-only lookups
of the archive) and `mobbin`.

## The command line

The checks, the archive and the screenshots are the command line `dyna`, released on its own. `libexec/dyna` finds it for the hooks and the
MCP server: `~/.local/bin/dyna`, else the one on `PATH`, else it downloads a release into `~/.local/bin/dyna`; one older than `dyna-version`
asks for is upgraded first. It is not in a `bin/`, because Claude Code puts a plugin's `bin/` on `PATH`, where it would cover
another plugin's `dyna`. When there is no usable one, a hook says so in one line and lets the session go on; an MCP server fails to start.

Tests are in `scripts/` (`node --test 'scripts/*.test.mjs'`).
