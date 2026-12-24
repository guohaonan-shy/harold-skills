# AGENTS.md

在这个仓库里工作的 agent 先读这份。`CLAUDE.md` 只有一行 `@AGENTS.md`。

## 仓库定位与发布约定

顶层是 [marketplace.json](.claude-plugin/marketplace.json)，各插件目录独立分发，功能清单见各自 `README.md`。

- `dyna/` **不是插件**（不进 `marketplace.json`），是 `idea-loop` 的 Go 命令行，单独发 GitHub Releases（见 `~/home/projects/harold-skills/DEVELOPMENT.md`）。
- **规则与强制手段对照表**：全仓机械守门清单与检查入口见 `~/home/projects/harold-skills/RULES_MAP.md`（`dyna home rules-map check` 校验）。其中开发 PR 不改版本号（审核报告写「版本由每日发版升，本 PR 不改」）、插件结构变更同步 `README.md`（仅改参考文件措辞且未涉详情时不动）、`SKILL.md` / `AGENTS.md` 结构红线分别由 `scripts/*-version.test.mjs`、`scripts/plugin-readme-drift.test.mjs` 与 `dyna spec skill-lint` 机械守门。
- **每日自动发版是用户规则「只由我做：对外发布」的例外**：`.github/workflows/release.yml` 每天一次，main 当前提交 CI 绿、且上次发版后 `dyna/` 或插件有改动才发版、推 `release` 分支（插件只从它交付）；失败即停、不推 `release`，自动开 issue 进 triage。

### `idea-loop` 的约定与刻意例外

知识库在 `~/home/projects/harold-skills/docs/`：issue 状态只走 `dyna issues`，spec 无状态字段（frontmatter 只留 `issues:`）。插件与 `dyna/` 保持项目无关。UI 设计的 skill、agent 在 `design-studio`，不装 `idea-loop` 也能用：它里面不写 `idea-loop` 的东西，`idea-loop` 按名字调它（`scripts/design-studio-decoupled.test.mjs` 守）。SEO 能力在独立插件 `seo-expert`，与 `idea-loop` 双向零耦合（`scripts/seo-expert-decoupled.test.mjs` 守）。

以下五处是有意决定：

1. **调用方式按出口定**：`setup` / `agent-builder` / `evolve` / `model-bench` / `show-me` / `no-prose` 设 `disable-model-invocation: true`；其余可被模型调用以支持上下游串调。`dreaming` 也可被模型调：每一行按建议处置自己执行并合并，仅失败项摆给人；**dreaming 机械化 PR 自动合并是用户规则（「只由我做」合并改了代码的 PR）的例外**：worker 检查 PR 满足四条（最新基准 CI 与 `REVIEW.md` 全绿、历史错红/基准绿、改动仅落检查/测试/README、diff 过 `CODING_STANDARDS.md` 无阻塞）、误拦 revert 满足独立三条回滚条件，均由 dreaming 合并，缺一条留给人。
2. **PR 发言**：仅在合并时贴归档评论（有 GitHub App 用 bot，否则用 `gh` 当前账号，不加署名）。
3. **专属扩展与插件不带 MCP**：只有 `idea-loop`、`design-studio` 和 `seo-expert` 带 `hooks/` 与 `agents/`（模型与思考强度由起它的一方选，不写进定义）；`design-studio` 与 `seo-expert` 的 `dyna` 启动器放 `libexec/`，不进 PATH，免得盖住 `idea-loop` 的 `bin/dyna`。全仓插件都不带 MCP 配置（`scripts/plugin-no-mcp.test.mjs` 守）：外部服务（OpenSEO、Mobbin）的 MCP 由运行环境配，插件里只写用到哪一步、缺了怎么退；插件自己的能力走命令行 `dyna`，不再包一层 MCP。
4. **唯一带 `evals/`**：见 §5。
5. **按分类放 skill、无 plugin 级 `references/`**：见 [idea-loop/AGENTS.md](idea-loop/AGENTS.md)。

## 插件布局与运行时产物

- `references/` 按复用范围放 plugin 级、skill 级或两级共存；跨 skill 约定放 plugin 级 `references/conventions.md` 并在 `SKILL.md` 开头引用；长篇内容外置到 `references/`。
- **plugin 目录只读**（升级会换路径），运行时产物分两类：
  - **任务产物（per-project）**：cwd 固定语义文件名（如 `./design-brief.md`、`./cover-<name>.png`），不用 `outputs/<timestamp>/`；中间产物放 `/tmp/`。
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

**改 skill 的每处改动都要写明怎么验**：spec 杠杆诊断每处末尾一行「验证：」（检查 / 回放 / 目标用例 / 不改行为 / 判不了，定义见 [agent-docs.md](idea-loop/skills/engineering/to-spec/references/agent-docs.md)）。回放和目标用例是 skill 改动的验收手段（`dyna eval replay`，用例在 `idea-loop/evals/retro/cases/`，改前「否」改后「是」才算生效），但**冻结重型回放扩张**：不再为每次小文字微调新增重型回放现场，收敛为守护核心路由与底线回归（`core`/`guard`）+ 换代模型时的消融减法（`dyna eval ablate`）；能机械判定的规则直接写检查，不做主观定量 baseline，目标项目的 AI 流水线评测归 `ai-eval`。

**路由用例**：一句原话加必载/禁载 skill（可选 reference），只跑改后插件前几轮、代码判，放 `idea-loop/evals/route/cases/<用例>/case.json`；新加模型可调 skill 须同改动带用例。**路由回归**：`dyna eval route --changed origin/<基准分支>`，退出 1 即挡（改 description 或增删 skill 跑整套，只改正文或 `references/` 跑期望含它的，没碰 skill 零花费退出 0；细则见 `dyna eval route --help`）。

**换代对照与模型选型**：新模型或思考强度平替选型时人敲 `/idea-loop:model-bench`（真实历史工单同条件对照 + `dyna eval route` 上岗门禁）；日常主力阵容的最弱底线模型整体换代时人敲 `/idea-loop:evolve`，跑 `dyna eval ablate --core`，按代表用例「带 / 不带」它守的规则答是/否题，找出已内化可删的规则和退化的用例。回放用例的 `guards` 写它守的规则（插件内文件，可带小节），`core: true` 进代表集、必须有 `guards`；细则见 `dyna eval ablate --help`。

**有意例外：`idea-loop` 的「标注样本」**（`idea-loop/evals/<skill>/cases/`，**不打分**）：面向人的交付物改对应 skill 时跑 `dyna eval replay --cases-root idea-loop/evals/<skill>` 对比改前改后，人工推翻记 `annotations.md` 再 `--settle`。三组：`evidence`、`to-spec`（#451）、`pr`（#452，跨仓需 `--repo`），清单见目录及测试。

## 构建新 skill 的工作流

1. 先写设计稿（用途、触发、必收信息、流程、输出、领域要点）。
2. 一次写一个 `SKILL.md` 草稿，经人确认再写下一个；有依赖按上游 → 下游推进。
3. 全部定稿后再写 plugin `README.md`。
