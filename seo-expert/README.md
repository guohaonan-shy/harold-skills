# seo-expert plugin

Standalone SEO toolkit: workspace and `SEO.md` setup, post-build SEO checks, and pre-merge / post-deploy publish gates (with multi-direction scans, writing, outreach, and image generation skills added in subsequent tickets).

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
- Each site lives at `<workspaceDir>/projects/<project>/` with `SEO.md` and its records directory (default `records/`, overridable via `SEO.md` `## 站点` → `记录目录`).

## Skills

| Skill | What it does |
|---|---|
| `seo-setup` | Initialize or maintain a site's `seo-expert` workspace, `SEO.md`, OpenSEO project context sync, content/image path validation, and AI visibility tracking |
| `seo-publish` | Two-phase SEO publish gate: pre-merge content-scope & build-artifact checks (`dyna seo scope` + `dyna seo check`), and post-deploy live verification (`dyna seo verify-live --wait`), local ledger recording (`dyna seo record`), consecutive rollback guard, and rank tracking |

## Hooks

Two build-check hooks (`PreToolUse` and `PostToolUse` on shell commands) call `./libexec/dyna seo check --hook` (or `"${CLAUDE_PLUGIN_ROOT}/libexec/dyna" seo check --hook`). When a build modifies the site's output directory declared in `SEO.md`, errors such as `noindex` or invalid meta tags return exit code 2 with feedback on stderr. When `dyna` is unavailable, `--hook` prints one line to stderr and exits 0 so the session is never blocked.

## The command line

Checks, workspace resolution, scope verification, live verification, and local change ledgers are provided by `dyna`, released on its own. `libexec/dyna` locates `~/.local/bin/dyna`, falls back to `dyna` on `PATH`, or downloads a release matching `dyna-version` into `~/.local/bin/dyna`. It lives in `libexec/` instead of `bin/` so it never shadows another plugin's `dyna` on `PATH`.

Tests are in `scripts/` (`node --test 'scripts/*.test.mjs'`).
