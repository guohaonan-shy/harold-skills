# content-creator

Content creation toolkit for personal writers and short-video / social-feed creators (essays, Newsletter, Xiaohongshu, 视频号, X, YouTube). Ships three skills: `co-write` (general personal content co-writing with interview-first drafting, 7-step Grill rewrite, `dyna writer` mechanical checks, qualitative review, and lightweight medium adaptation), `thumbnail-gen` (interactive HTML/CSS cover composer), and `xhs-check` (local-only Xiaohongshu compliance preflight for multi-image carousels and screen-recorded videos, plus optional post-publish throttle diagnosis and calibration).

---

## Skills

| Skill | Use case | Trigger keywords | Output |
|---|---|---|---|
| **co-write** | Personal content co-writing: interview-first drafting, 7-step Grill rewrite, read-only review, and lightweight medium adaptation | co-write / 共写 / 口述起稿 / 随笔改写 / 审稿 / 小红书文案 / 口播脚本 / X 帖子 | `article.md` & `grill.md` (alongside source draft or on demand) + out-of-band `Provenance note` |
| **thumbnail-gen** | Generate eye-catching social-feed thumbnails | thumbnail / 缩略图 / 封面 / cover / 分享卡片 / share card / 视频封面 / 小红书封面 | `./cover-<name>.png` in user cwd |
| **xhs-check** | Local-only Xiaohongshu compliance preflight (carousel & screen-recorded video) + optional post-publish throttle diagnosis and calibration | xhs-check / 小红书合规 / 发前质检 / 发前排雷 / 限流诊断 / 静默限流 | Preflight report (Markdown / JSON) + personal data in `~/.content-creator/xhs-check/` |

### `co-write`
- Three auto-routed modes: `interview` (zero-draft oral interview; never drafts before author input), `rewrite` (7-step `claim → grill → skeleton → sections → polish → check → locked` workflow with 12-item Grill checklist and `status` resume), and `review` (read-only audit)
- Fact-grounding guardrails: `[TK: 具体问题]` placeholders for missing facts and out-of-band 3-part `Provenance note` (`Author material` / `Model contribution` / `Open items`)
- Zero-config out of the box; auto-discovers workspace `editorial/` or `.claude/editorial/` configs and supports pasting 1–2 past samples for voice matching
- Mechanical checks via bundled `libexec/dyna` (`dyna writer lint --profile=essay|social`, `dyna writer map`; gracefully skipped if `dyna` is unavailable) + isolated read-only qualitative reviewer and 2-stage zero-context reader
- Built-in lightweight medium adaptation: Essay / Newsletter, 小红书图文, 小红书口播, and X (Twitter) posts

### `thumbnail-gen`
- Multi-platform spec presets (3:4 小红书/视频号封面, 4:3 视频号分享卡片, 9:16 Shorts, 16:9 YouTube)
- Portrait-photo layout math (cover/contain/auto, computed `background-position` for must-keep regions)
- Multi-ratio derivation: derive a 4:3 share card from an existing 3:4 cover without re-designing
- Photo prep pipeline (HEIC→JPG, EXIF flatten, rembg cutout)
- Playwright headless screenshot rendering
- Bundled commercial-use Chinese title font (Smiley Sans 得意黑)

### `xhs-check`
- Pure-local, zero-network Xiaohongshu preflight check for multi-image carousels (`--images`, native batch OCR + slide-indexed locations) and screen-recorded videos (`--video` + `--srt` + optional `--cover`)
- Embedded rule engine (`rules/rules.json`, 29 rules including 6 anti-oversensitivity whitelists) with explicit commercial modes (`organic` / `pugongying` / `unreported`) and fixed confidence caps (85% platform policy, 50% uncalibrated observation)
- macOS Vision OCR + desktop Dock/taskbar edge detection, with graceful non-macOS fallback (`--images-json` / `--ocr-json` / `--cover-json`)
- Runs via `uv run --script` (PEP 723, Python 3.10+, stdlib-only); personal data isolated in `~/.content-creator/xhs-check/` (`XHS_CHECK_HOME` or `--data-dir` override)
- Optional post-publish quiet-throttle diagnosis (`diagnose_throttle.py`), 3-axis outcome recording, and personal baseline calibration (`record_outcome.py`)
- Does not write drafts (`co-write`), design covers (`thumbnail-gen`), edit video, or auto-publish

---

## Install

### Prerequisites
- `uv` (https://docs.astral.sh/uv/) — used to run the bundled Python scripts with auto-managed dependencies. No pre-installation of playwright/rembg needed.
- macOS / Linux (uses `sips` on macOS for image inspection — adapt to ImageMagick on Linux if needed)

### Claude Code (CLI)
1. Add this marketplace: `/plugin marketplace add guohaonan-shy/harold-skills`
2. Install: `/plugin install content-creator@harold-skills` (installed from the `release` branch, moved forward by a daily release when `main` has changed; `/plugin update` picks up the new version)
3. First time only: run `uv run --script <SKILL_DIR>/scripts/screenshot.py --install` to install Chromium for Playwright. The skill prompts when needed.

---

## Usage

Trigger naturally:
- "我有个想法想口述成一篇随笔，先采访我"
- "帮我按 co-write 改写这篇草稿 `draft.md`"
- "只审稿不改文件，帮我看看这篇小红书图文有没有 AI 腔"
- "帮我做一个小红书封面"
- "make a thumbnail for my YouTube short"
- "/thumbnail-gen 视频号分享卡片"
- "帮我做发前合规质检，这是小红书多图图文目录 `./slides/` 和标题正文"
- "这篇小红书录屏发布 8 小时才 40 播放、没违规通知，帮我做静默限流诊断"

For `co-write`, it routes to interview, 7-step rewrite, or read-only review based on your input, auto-discovers optional `editorial/` configs, and produces a grounded draft with an out-of-band `Provenance note`. For `thumbnail-gen`, it drives the conversation: asks platform, content, style → generates 2-3 previews → you pick → asks for photo → computes layout → renders final to your current directory. For `xhs-check`, it confirms commercial mode (`organic` / `pugongying` / `unreported`), runs local evidence collection via `uv run --script`, and outputs a contextual review report with whitelist restraint and confidence caps.

---

## File-layout convention

| Kind | Location |
|---|---|
| `co-write` draft & grill notes | alongside input draft (`article.md`, `grill.md`) or conversation-only until requested |
| Generated HTML / intermediate PNGs (`thumbnail-gen`) | `/tmp/thumbnail-gen/` |
| **Final cover PNG** (`thumbnail-gen`) | user cwd (`./cover-<name>.png`) |
| Personal compliance data (`xhs-check`) | `~/.content-creator/xhs-check/` (`XHS_CHECK_HOME` or `--data-dir` override) |
| Skill assets (fonts, scripts, `rules/rules.json`, `libexec/dyna`) | plugin install dir, read-only |

Plugin directory is treated as read-only — runtime artifacts go to `/tmp/` (intermediate), user cwd (deliverable), or `~/.content-creator/` (cross-session user data).

---

## Roadmap

- `title-writer` — punchy social-feed titles (≤20 char Xiaohongshu, ≤70 char YouTube)
- `post-writer` — short body copy matching the chosen platform's tone
- `tag-gen` — hashtag/tag set recommendations
- `video-script` — voiceover / talking-head video scripts with hook + demo + close

---

## License

MIT
