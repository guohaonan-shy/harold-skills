# harold-skills

Harold 的个人 Claude Code skills 集合，按 **Claude Code marketplace** 组织为多个可独立安装的 plugin。

Default English version: [README.md](./README.md)

## 这里有什么

| Plugin | 用途 | 状态 |
|---|---|---|
| [`excalidrawer/`](./excalidrawer/) | Code-first Excalidraw 图表生成：流程图、时间线、架构图、序列图。 | Ready |
| [`content-creator/`](./content-creator/) | 面向短视频 / 社交 feed 创作者的内容工具集，当前包含 `thumbnail-gen`。 | Ready |
| [`idea-loop/`](./idea-loop/) | 从 idea 到工程落地的闭环——设计树访谈 → spec → ［设计发散 → 设计收敛］ → tracer-bullet ticket → TDD 实现 → 三轴 PR review（Correctness / Standards / Spec）→ 知识库对账。方括号那两段只在 spec 碰 UI 时才走。从一个真实项目里通用化出来，读目标仓库自己的约定，不硬编码。 | Ready |
| [`design-studio/`](./design-studio/) | 用 agent 做 UI 设计：意图 → 打磨画布 → 人签字冻结，加上设计档案、`DESIGN.md` 和拿实现去对冻结的设计。可以单独装；idea-loop 碰到 UI 的 spec 时调它。 | Ready |
| [`ai-eval/`](./ai-eval/) | 评测 AI 流水线的改动：候选在固定样本集上跑，用确定性断言加 Codex 判官打分，和存好的基线比，对着项目自己 `EVAL.md` 里的准出标准判过不过。依赖 PostHog（存样本和 scorer）和 Codex（当判官）。 | Ready |

更多 plugin 会陆续加入。

## 安装

```text
/plugin marketplace add guohaonan-shy/harold-skills
/plugin install <plugin-name>@harold-skills
/reload-plugins
```

例如：

```text
/plugin install excalidrawer@harold-skills
/plugin install content-creator@harold-skills
/plugin install idea-loop@harold-skills
/plugin install design-studio@harold-skills
/plugin install ai-eval@harold-skills
```

本仓库里的插件（content-creator、idea-loop、design-studio、ai-eval）从 `release` 分支安装，不从 `main`：GitHub Actions 每天跑一次，`main` 有改动且 CI 绿时把 `release` 往前推、顺带升插件版本。合进 `main` 的改动在下一次每日发版后才能被 `/plugin update` 拿到。excalidrawer 来自它自己的仓库。

## 仓库结构

```text
harold-skills/
├── .claude-plugin/
│   └── marketplace.json      # marketplace metadata
├── AGENTS.md                 # 仓库级维护约定（CLAUDE.md 引用它）
├── README.md                 # 默认英文 README
├── README.zh-CN.md           # 中文 README
└── <plugin-name>/            # 每个顶层目录是一个 plugin
    ├── .claude-plugin/
    │   └── plugin.json
    ├── README.md             # plugin 介绍、安装说明、用法示例
    ├── references/           # plugin 级共享参考，可选
    ├── workflows/            # 可选 —— Workflow 工具脚本（.mjs），如 idea-loop 的 PR review 闭环
    ├── evals/                # 可选 —— 钉住的 baseline eval（只有 idea-loop 有）
    └── skills/
        └── <skill-name>/
            ├── SKILL.md
            └── references/   # skill 自己的深度参考，可选
```

`references/` 的布局是灵活的。有些 plugin 只使用 plugin 级 references，有些会同时保留 plugin 级和 skill 级 references。

每个 plugin 都可以独立安装。仓库维护约定见 [AGENTS.md](./AGENTS.md)。

## License

MIT
