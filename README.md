# harold-skills

Harold's personal collection of Claude Code skills, organized as a **Claude Code marketplace** of independently installable plugins.

中文版本: [README.zh-CN.md](./README.zh-CN.md)

## What's here

| Plugin | Purpose | Status |
|---|---|---|
| [`excalidrawer/`](./excalidrawer/) | Code-first Excalidraw diagram generation for flowcharts, timelines, architecture diagrams, and sequences. | Ready |
| [`content-creator/`](./content-creator/) | Content creation toolkit for short-video and social-feed creators. Currently ships `thumbnail-gen`. | Ready |
| [`idea-loop/`](./idea-loop/) | Closed loop from idea to shipped engineering — design-tree interview → spec → [design diverge → design converge] → tracer-bullet tickets → TDD implementation → three-axis PR review (Correctness / Standards / Spec) → knowledge-base reconciliation. The bracketed design pair runs only when the spec touches UI. Generalized out of a real project, reads the target repo's own conventions rather than hardcoding them. | Ready |
| [`design-studio/`](./design-studio/) | UI design with agents: intent → polished canvas → the human's signature, plus the design archive, `DESIGN.md` and checking an implementation against the frozen design. Works on its own; idea-loop calls it for specs that touch UI. | Ready |
| [`ai-eval/`](./ai-eval/) | Gate AI-pipeline changes: run a candidate on a fixed sample set, score it with deterministic asserts and Codex judges, compare against a stored baseline, and decide against the exit criteria in the project's own `EVAL.md`. Depends on PostHog (samples and scorers) and Codex (judge). | Ready |

More plugins may be added over time.

## Install

```text
/plugin marketplace add guohaonan-shy/harold-skills
/plugin install <plugin-name>@harold-skills
/reload-plugins
```

Examples:

```text
/plugin install excalidrawer@harold-skills
/plugin install content-creator@harold-skills
/plugin install idea-loop@harold-skills
/plugin install design-studio@harold-skills
/plugin install ai-eval@harold-skills
```

The plugins built in this repository (content-creator, idea-loop, design-studio, ai-eval) are installed from the `release` branch, not from `main`: a GitHub Actions run moves `release` forward once a day when `main` has changed and CI is green, bumping the plugin versions as it goes. A change merged to `main` reaches `/plugin update` with the next daily release. excalidrawer comes from its own repository.

## Repository Structure

```text
harold-skills/
├── .claude-plugin/
│   └── marketplace.json      # marketplace metadata
├── AGENTS.md                 # repository maintenance conventions (CLAUDE.md imports it)
├── README.md                 # default English README
├── README.zh-CN.md           # Chinese README
└── <plugin-name>/            # each top-level directory is one plugin
    ├── .claude-plugin/
    │   └── plugin.json
    ├── README.md             # plugin introduction, install notes, usage examples
    ├── references/           # plugin-level shared references, optional
    ├── workflows/            # optional — Workflow-tool scripts (.mjs), e.g. idea-loop's PR review loop
    ├── evals/                # optional — a pinned baseline eval (only idea-loop has one)
    └── skills/
        └── <skill-name>/
            ├── SKILL.md
            └── references/   # skill-specific deep references, optional
```

`references/` is flexible. Some plugins use only plugin-level references, while others keep both plugin-level and skill-level references when the material is skill-specific.

Each plugin is independently installable. See [AGENTS.md](./AGENTS.md) for repository maintenance conventions.

## License

MIT
