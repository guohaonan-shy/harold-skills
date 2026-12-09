# AGENTS.md

在这个仓库里工作的 agent 先读这份。`CLAUDE.md` 只有一行 `@AGENTS.md`。

## 仓库定位与发布约定

顶层是 [marketplace.json](.claude-plugin/marketplace.json)，各插件目录独立分发，功能清单见各自 `README.md`。

- `dyna/` **不是插件**（不进 `marketplace.json`），是 `idea-loop` 的 Go 命令行，单独发 GitHub Releases（见 `~/home/projects/harold-skills/DEVELOPMENT.md`）。
- 改了某 plugin 的 skill、agent、hook、脚本或产物位置，同步改它自己的 `README.md`。
- 交审核报告或宣告 plugin PR 可合并时，写明 `plugin.json` 升到了哪一版、哪一档（见 `~/home/projects/harold-skills/REVIEW.md`「额外要求」）；没碰插件写「不碰插件，不升版本」。
- 结构红线由 `dyna spec skill-lint` 机械检查（`SKILL.md` / agent 正文 ≤ 4500 字、`AGENTS.md` 6 KB 告警 / 8 KB 上限、相对链接无断链）。

### `idea-loop` 的约定与刻意例外

知识库在 `~/home/projects/harold-skills/docs/`：issue 状态只走 `dyna issues`，spec 无状态字段（frontmatter 只留 `issues:`）。插件与 `dyna/` 保持项目无关。

以下五处是有意决定：

1. **调用方式按出口定**：`setup` / `agent-builder` 设 `disable-model-invocation: true`。`seo-scan` 可被模型调用：由 `setup` 的 SEO 模块建的每天定时任务起，出口为扫描后当场分流的 issue（当场翻成 done / canceled / triage / todo）与每 3 天一份的效果报告 PR；**SEO 自动合并是用户规则（「只由我做」合并改了代码的 PR）的一条例外**：`type:seo/*` 的 PR 在检查与 `dyna seo check` 全过、两轴无阻塞项、改动仅落 `SEO.md`「内容路径」内三条都满足时由 Claude 合并（上线自查失败开的 revert PR 同样），缺一条退回人工。其余可被模型调用以支持上下游串调。`dreaming` 也可被模型调：每一行按建议处置自己执行并合并，仅失败项摆给人。
2. **PR 发言**：仅在合并时贴归档评论（有 GitHub App 用 bot，否则用 `gh` 当前账号，不加署名）。
3. **专属扩展**：唯一带 `hooks/`、`.mcp.json`（含 Mobbin）与 `agents/`（模型与思考强度钉在定义里）；OpenSEO 不随插件，由运行环境配 `openseo` MCP（缺失只影响 `seo` 分类）。
4. **唯一带 `evals/`**：见 §5。
5. **按分类放 skill、无 plugin 级 `references/`**：见 [idea-loop/AGENTS.md](idea-loop/AGENTS.md)。

## 插件布局与运行时产物

- `references/` 按复用范围放 plugin 级、skill 级或两级共存；跨 skill 约定放 plugin 级 `references/conventions.md` 并在 `SKILL.md` 开头引用；长篇领域知识、模板与案例外置到 `references/`。
- **plugin 目录只读**（升级会换路径），运行时产物分两类：
  - **任务产物（per-project）**：用户 cwd 固定语义文件名（如 `./design-brief.md`、`./cover-<name>.png`），不用 `outputs/<timestamp>/`；中间产物放 `/tmp/`。
  - **跨会话用户数据**：放 `~/.<plugin-name>/`（如 `~/.idea-loop/github-apps.json`）。

## SKILL.md 编写约定（跨所有 plugin）

### 1. Frontmatter description 只做路由

description 常驻每轮上下文，只写触发路由所需信息（细则见 [writing-for-agents](idea-loop/skills/productivity/writing-for-agents/SKILL.md)）：
- 模型可调用：写它是什么 + 每分支触发词，必要时加「X 情况用 Y」；不写流程、格式、模型名。
- 仅人调用（`disable-model-invocation: true`）：一行给人看的摘要。
- agent：写职业身份与交付，不写谁起它。

### 2. 必填没拿到不要猜

按 plugin 的 `references/conventions.md` 区分提问方式：单一离散选择（2–4 短选项）用 AskUserQuestion；粘贴/复合/自由描述/路径/选项 > 4 用自然语言模板并保留「自定义」通道。一次最多 3 问。

### 3. 数据输入与输出语言

支持文件路径、粘贴文本、项目内已有文件三种输入形态；输出语言按各 plugin 的 `conventions.md` 定义一次，顶层不一刀切。

### 4. allowed-tools 收窄到具体命令模式

用具体模式（如 `Bash(npx excalidrawer:*)`、`Write(*.json)`）代替宽泛 `Bash`，既减少无谓确认又充当文档。

### 5. Eval 策略

**改 skill 的每处改动都要写明怎么验**：spec 杠杆诊断每处末尾一行「验证：」（检查 / 回放 / 目标用例 / 不改行为 / 判不了，定义见 [agent-docs.md](idea-loop/skills/engineering/to-spec/references/agent-docs.md)）。回放和目标用例是 skill 改动的验收手段（runner 在 `idea-loop/evals/retro/`）：在改前、改后各跑一遍，改前「否」改后「是」才算生效；能机械判定的规则直接写检查，不走这里。不做主观输出的定量 baseline 对比；目标项目的 AI 流水线评测归 `ai-eval`。

**路由用例**：一句人的原话，加必须加载、不该加载的 skill（可加必须读到的 reference），只跑改后插件的前几轮，由代码判，没有判官。回放问产出好不好，路由用例只问对的 skill 有没有被加载。用例在 `idea-loop/evals/route/cases/<用例>/case.json`；新加模型可调的 skill，同一个改动带一个路由用例。**路由回归**：`node idea-loop/evals/route/route.mjs --changed origin/<基准分支>`，退出 1 就挡；改了 description 或增删 skill 跑整套，只改正文或 `references/` 的只跑期望含它的用例，没碰 skill 的零花费退出 0。格式、判定、上限、退出码：`route.mjs` 的文件头。

**有意例外：`idea-loop` 的「标注样本」**（放 `idea-loop/evals/<skill>/cases/`，**不打分**）：面向人的交付物（spec、PR 描述、汇报、决策题）难用静态断言衡量，改对应 skill 时复用 `retro-replay.mjs --cases-root idea-loop/evals/<skill>` 在真实历史现场对比改前改后，人工推翻记在 `annotations.md` 再 `--settle`。现有三组：`evidence`、`to-spec`（#451）、`pr`（#452，跨仓样本需 `--repo` 指到目标仓库），各组具体样本清单以目录及对应测试为准。

## 构建新 skill 的工作流

1. 先写设计稿（用途、触发、必收信息、流程、输出、领域要点）。
2. 一次只写一个 `SKILL.md` 草稿，经人确认后再写下一个；有依赖按上游 → 下游推进。
3. 全部 skill 定稿后再写 plugin `README.md`。
