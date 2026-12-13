# seo-expert plugin

Standalone SEO toolkit: workspace and `SEO.md` setup, multi-direction scans and direction subagents, site/GEO/competitor/keyword analysis, link outreach, post-build SEO checks, and pre-merge / post-deploy publish gates (with content writing and image generation skills added in subsequent tickets).

## Install

```
/plugin marketplace add guohaonan-shy/harold-skills
/plugin install seo-expert@harold-skills
```

The plugin is installed from this repository's `release` branch, which a daily release moves forward. In Antigravity:

```
agy plugin install https://github.com/guohaonan-shy/harold-skills/tree/release/seo-expert
```

In Codex, add the same repository as a marketplace and install `seo-expert` from it.

**OpenSEO** (optional, requires an OpenSEO account) provides keyword metrics, site audits, Search Console / Bing data, rank tracking, and AI visibility tracking: configure the `openseo` HTTP MCP server (`https://app.openseo.so/mcp`) in your runtime and sign in once. Without it, local workspace setup, `SEO.md` parsing, build checks, and publish gates still work.

## Workspace

Site configurations and local ledgers live under a user-level workspace directory (default `~/.seo-expert/`), never inside the read-only plugin directory:

- Override via `~/.seo-expert/config.json` (`{ "workspaceDir": "<path>" }`, managed by `dyna seo workspace set <dir>`) or the `SEO_EXPERT_HOME` environment variable.
- Each site lives at `<workspaceDir>/projects/<project>/` with `SEO.md` and its records directory (default `records/`, overridable via `SEO.md` `## 站点` → `记录目录`), storing `changes.jsonl`, `seo-results/` reports, and `outreach/` trackers.

## Skills

| Skill | What it does |
|---|---|
| `seo-setup` | Initialize or maintain a site's `seo-expert` workspace, `SEO.md`, OpenSEO project context sync, content/image path validation, and AI visibility tracking |
| `seo-scan` | Run a multi-direction SEO scan (recognizes OpenSEO via `whoami` and `get_project_context`, enforces the gap gate and weekly budget, dispatches direction subagents in parallel, merges `<runDir>/findings.json`, writes OpenSEO research logs, runs outreach follow-ups, and lands an `seo-results` report every 3 days) |
| `seo-publish` | Two-phase SEO publish gate: pre-merge content-scope & build-artifact checks (`dyna seo scope` + `dyna seo check`), and post-deploy live verification (`dyna seo verify-live --wait`), local ledger recording (`dyna seo record`), consecutive rollback guard, and rank tracking |
| `seo-audit` | Crawl a site, verify issues against live pages, and deliver a one-page HTML report (or structured findings when unattended) |
| `seo-geo` | Analyze brand visibility and citations in AI search answers plus live site checks for AI crawlers, raw HTML, schema, `llms.txt`, and extractable passages |
| `seo-outreach` | Prospect link opportunities, draft outreach emails and contact-form fills into the ledger tracker, send emails/forms, follow up on replies, and prepare directory submissions |
| `seo-coach` | Interactive SEO coaching: read `SEO.md` and project context, clarify goals, and guide the next workflow |
| `competitor-analysis` | Analyze a single competitor or a multi-competitor market landscape (organic footprint, ranked keywords, content patterns, backlinks, and gaps) |
| `keyword-research` | Discover keyword opportunities from seeds, verify merged search volumes (`dyna seo merged-volume`), evaluate SERPs, and prioritize |
| `keyword-clustering` | Group keywords by SERP intent, map clusters to existing or new pages, and detect cannibalization (excluding brand queries) |

## Agents

All six direction subagents inherit connector tools via `disallowedTools` (`Edit, NotebookEdit, Agent`) instead of a provider-specific `tools:` whitelist, so renamed connectors still work:

| Agent | Direction | What it does |
|---|---|---|
| `technical-auditor` | `technical` | Runs `seo-audit`, compares key pages against the previous audit (`dyna seo compare-audits`), and filters deliberate merged changes (`dyna seo provenance`) into the research log |
| `page-optimizer` | `pages` | Finds striking-distance queries, low-CTR titles, non-brand cannibalization, internal link gaps, stale comparisons, and competitor deltas |
| `keyword-miner` | `keywords` | Runs `keyword-research` and `keyword-clustering` to emit per-cluster content findings |
| `backlink-analyst` | `backlinks` | Reads existing outreach trackers to avoid duplicates and runs `seo-outreach` prospecting to emit per-asset link findings |
| `geo-analyst` | `geo` | Runs `seo-geo` (may start a paid check on an existing tracker after estimating cost within its share; never creates a new tracker unattended) |
| `results-analyst` | `results` | Reads Search Console, OpenSEO rankings, analytics, and the local change ledger (`dyna seo record list`) every 3 days to produce an `seo-results` report with charts and anomaly findings |

## Hooks

Two build-check hooks (`PreToolUse` and `PostToolUse` on shell commands) call `./libexec/dyna seo check --hook` (or `"${CLAUDE_PLUGIN_ROOT}/libexec/dyna" seo check --hook`). When a build modifies the site's output directory declared in `SEO.md`, errors such as `noindex` or invalid meta tags return exit code 2 with feedback on stderr. When `dyna` is unavailable, `--hook` prints one line to stderr and exits 0 so the session is never blocked.

## The command line

Checks, workspace resolution, scope verification, live verification, and local change ledgers are provided by `dyna`, released on its own. `libexec/dyna` locates `~/.local/bin/dyna`, falls back to `dyna` on `PATH`, or downloads a release matching `dyna-version` into `~/.local/bin/dyna`. It lives in `libexec/` instead of `bin/` so it never shadows another plugin's `dyna` on `PATH`.

Tests are in `scripts/` (`node --test 'scripts/*.test.mjs'`).
