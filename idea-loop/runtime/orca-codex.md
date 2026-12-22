# orca-codex

标记：`ORCA_APP_VERSION` + `CODEX_THREAD_ID`
基于：orca

Orca 里的 Codex (`codex`) 会话。继承 `orca.md` 的定时任务、浏览器、交互浏览器、发布审阅页、推送与发文件给人，仅覆写与 Claude Code 不同的能力小节。

## 会话内循环

没有。Codex 没有内置会话内定时循环工具，按能力清单走退路；需要周期跑时用「定时任务」。

## 会话管理

同 `orca`：一律用 `dyna session`，仅读记录与收尾不同。本会话 id 读 `echo $ORCA_AGENT_SESSION_ID`，本工作区为 `$PWD`。

- **列会话**：同 `orca`（`dyna session list --json`）。
- **开一个 issue 会话**：同 `orca`（`dyna session open … --json`，沿用 Orca 默认配置，成功后 `dyna runtime record`）。
- **给别的会话发消息**：同 `orca`（`dyna session send` / `wait` / `read`）。
- **读一个会话的记录**：别的会话用 `dyna session read <会话 id> --json`；本会话转录位于 `~/.codex/sessions/`（按 `CODEX_THREAD_ID` 定位对应的 `.jsonl`）。
- **进自己的 worktree**：同 `orca`（`dyna worktree add --path "$PWD" --branch "$(git branch --show-current)"`）。
- **会话收尾**：仅 issue 已关闭（done / canceled）、retro、汇报、记录做完后执行 `P="$PWD"; cd ~ && dyna session close "$P"`；Codex 会话结束后由 Orca 自然回收，不传进程自杀参数、不依赖 `CLAUDE_PID`。
- **分组**：同 `orca`（`dyna session set --workspace "$PWD" --group <分组> --title "<仓库名>#<号> <标题>" --json`，含 `todo` / `blocked`；外部等待用 `dyna session block`、`dyna session unblock`、`dyna session blocked`）。
- **怎么一轮一轮跑**：同 `orca`。
- **怎么数开着的会话**：同 `orca`（`todo`/`in-review`/`blocked`/`done` 与子工作区不占位）。
- **怎么交出 issue**：同 `orca`（按目标阶段同号去重：派 `todo` 只跳过 `in-progress` / `in-review` / `blocked`，派 `in-design` 只跳过 `in-design`，派 `triage` 只跳过 `triage`；统一调用 `dyna session open`，由命令复用工作区或接回分支）。

## 子代理

默认经 `dyna agent tier resolve <档位> --json` 决定通道：`dispatch` 为 `native` 时走 Codex 原生子代理能力（`spawn_agent` / `send_input` / `wait`，不建 Orca 子工作区）；`dispatch` 为 `spawn`（跨 provider 或原生工具不支持）时同 `orca` 走 `dyna agent spawn`。原生子代理按 `tier resolve` 返回的 `nativeModel`（为 `inherit` 时继承父会话）与 `effort`（若有）透传模型和思考强度；并行改代码的角色由任务书配合 `dyna worktree add` / `dyna worktree remove` 隔离分支。

| 角色（`designer-master` 属 `design-studio`，其余属 `idea-loop`） | 档位 | 隔离 worktree | Codex（原生 `spawn_agent`）与说明 |
|---|---|---|---|
| `explorer` / 其它只读小任务 | `t1` | 否 | 探路与写共享笔记 |
| `issue-triager` | `t1` | 否（共用批次） | backlog 分拣复现 |
| `implementer` | `t2` | **是**（非 Orca） | 任务书里用 `dyna worktree add` 建独立 worktree，落地后 `dyna worktree remove` 收回；工单实现与验证 |
| `memory-mechanizer` | `t2` | **是**（非 Orca） | 任务书即全部说明，`dyna worktree add` 建独立 worktree，收完 PR 后 `dyna worktree remove` 收回；记忆规矩机械化 |
| `adr-reconciler` | `t3` | 否 | 知识库 spec 与 ADR 对账 |
| `verifier` | `t3` | 否 | PR 独立全局验证 |
| `designer-master` | `t4` | 否 | 跨模型独立设计审查者：下限检查、验收与档案对账（建议配跨 provider 避免共用盲点） |

- **派一个子代理**：先跑 `dyna agent tier resolve <档位> --json`（支持单次覆盖，参数见 `--help`）。`dispatch: "native"` 时用 Codex 原生 `spawn_agent` 并用 `wait` 等待结果：任务书首行写「先读 `<插件根目录>/runtime/worker-contract.md`」（操作者底线），紧接着写明先读 `<对应插件根目录>/agents/<角色>.md` 并按其职责执行（无独立定义文件的角色如 `memory-mechanizer` 除外），按 `nativeModel`（为 `inherit` 时继承）与 `effort`（若有）透传模型和思考强度，并行改代码的角色在任务书里配合 `dyna worktree add` / `dyna worktree remove` 隔离分支。`dispatch: "spawn"` 时同 `orca` 跑 `dyna agent spawn --tier <档位> --role <角色> --spec-file <任务书> --json`。
- **给子代理发后续消息**：`native` 用 Codex 原生 `send_input` 传子代理 id 并用 `wait` 等下一轮交回；`spawn` 走 Orca 编排同 `orca`。

## 向人提问

- **问一个单选题**：Codex 无交互式选项卡提问工具，按能力清单退路在对话里列出 2–4 个编号选项（推荐项放首位并附一句理由），等人回复；编排 worker 走 `orca orchestration ask`。

## 调用 MCP

- **调一个 MCP 工具**：直接调用会话已挂载的 `mcp__<server>__<tool>` 原生连接器工具（Orca 共享连接器已直接注入，无需延迟加载）。

## 装与设置

- **MCP**：用户级配置在 `~/.codex/config.toml`；Orca 共享连接器在 Orca 设置界面添加并用 `orca mcp list --json` 检查。
- **`@playwright/cli`**：同 `orca`（全局装 `npm i -g @playwright/cli`，查 `playwright-cli --version`）。
- **Mobbin MCP**：同 `orca`（属 `design-studio`，可选，在 Orca MCP 设置界面配 `mobbin`）。
- **TasteLabs MCP**：同 `orca`（属 `design-studio`，可选，在 Orca MCP 设置界面配 HTTP 服务 `taste-engine`，地址 `https://mcp.tastelabs.com/mcp`，全 provider 开启并 OAuth 登录或配 Bearer API Key，查 `orca mcp list --json`）。
- **允许规则**：Codex 插件经 `codex plugin marketplace add guohaonan-shy/harold-skills` 与 `codex plugin add <插件名>@harold-skills` 安装；首次启用或更新插件后需在会话里执行 `/hooks` 信任插件自带的 `hooks/hooks.json`，否则 `SessionStart` / `PreToolUse` / `PostToolUse` 钩子不会触发。命令行权限与批准策略由运行宿主与 `~/.codex/config.toml` 管理，这边只打印规则、不替人改配置。
- **把目录加成 Orca 的项目**：home 和各项目 clone 跑 `orca repo add --path <目录>`；查 `orca repo list`。
- **看板状态**：Orca 看板设置（左下角「|ı|」→ 齿轮）把 Todo 改名 Triage，后加 Design 列给 `in-design`，并确认 Blocked 列给 `blocked`；从 `profiles/<profile>/profile-state.db` 的 `workspaceStatuses` 读出列 id，与默认值不同时写入：`in-design` 默认 `status-7`（`dyna env set orca.status.in-design <id>`），`blocked` 默认 `status-6`（`dyna env set orca.status.blocked <id>`）。可选新增 Todo 列供跨阶段交接等待，`dyna env set orca.status.todo <id>` 配置其 id（默认空）；未配置时 `dyna session set --group todo` 保留原列并提示，`dyna session list --group todo` 返回空列表。
