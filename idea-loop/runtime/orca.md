# orca

标记：`ORCA_APP_VERSION`

Orca 里的 Claude Code 会话做法。命令行用 `orca`（加 `--json`；SSH 工作区不在 `PATH` 前位时用 `${ORCA_CLI_COMMAND:-orca}`）。小节名与能力清单一一对应。

## 定时任务

用 Orca automations（Orca 关着不到点不跑；重开只补跑一次，默认宽限 720 分钟，`--missed-run-grace-minutes` 改）。prompt 起 skill 写斜杠命令（如 `/idea-loop:issue-triage`）。

- **列出**：`orca automations list --json`；单个看 `orca automations show <id> --json`（含 `nextRunAt`）。
- **创建**：`orca automations create --name <任务 id> --trigger "<cron>" --prompt "<prompt>" --provider claude --workspace path:<工作目录> --fresh-session --json`（分钟避开 0 和 30；目录需先加成 Orca 项目；时区加 `--timezone <IANA>`；换模型加 `--extra-agent-args="--model <模型>"`）。任务 id 写进 `--name`，后续改查用 Orca 返回的 id。SSH 工作区：需在桌面端开启 Settings → SSH → 编辑主机 → Advanced Connection → Allow this host's orca CLI to control Orca。
- **更新**：`orca automations edit <id> [--trigger "<cron>"] [--prompt "<prompt>"] [--enabled|--disabled] --json`；删除用 `orca automations remove <id> --json`。
- **读上次成功运行的时间**：`orca automations runs --id <id> --limit 50 --json`，从新到旧找第一条 `status` 为 `dispatched` 或 `completed` 的，取 `scheduledFor`（毫秒时间戳）；无则没有。

## 会话内循环

Claude Code 自带 `CronCreate` / `CronList` / `CronDelete`（先 `ToolSearch` 的 `select:` 加载），仅本会话存活时有效；调度用「定时任务」。

- **设一个循环**：`CronCreate`，间隔换 cron（分钟避开 0 和 30），prompt 为回到本会话的文字，返回循环 id。
- **列出循环**：`CronList`。
- **取消一个循环**：`CronDelete`，传循环 id。

## 会话管理

一律用 `dyna session`（加 `--json`，参数见 `dyna session <命令> --help`）。本会话 id 读 `echo $ORCA_AGENT_SESSION_ID`，本工作区为 `$PWD`。

- **列会话**：`dyna session list --json`（`--group <分组>` 筛选），取 `workspaces`（`path`、`branch`、`title`、`group`、`status`、`sessions`），不含已归档。
- **开一个 issue 会话**：沙箱外跑，分支取 `dyna issues show` 或 `issue/<号>-<slug>`（不传 agent/模型/思考强度，用 Orca 默认配置）：`dyna session open --project <项目名> --name <号>-<slug> --branch <分支> --base origin/<基准分支> --issue <号> --title "<仓库名>#<号> <标题>" --group <分组> --prompt "<prompt>" --json`；返回 `workspace.path` 与 `session.id`，非 0 本轮不交出（报错含「归位没成」则本轮不再交出别的 issue）；成功后 `dyna runtime record --issue <号> --repo <仓库名> --period <todo|triage|in-design> --session <会话 id>`。
- **给别的会话发消息**：`dyna session send <会话 id> "<原文>" --json` 拿 `request`；等结果用 `dyna session wait <request> --limit 30m --json`（`status=done` 且 `outcome=success`；超时退出 2），再 `dyna session read <会话 id> --json`。
- **读一个会话的记录**：`dyna session read <会话 id> --limit <条数> --json`（自己写 `self`）；原始记录在 `~/.claude/projects/<工作区路径 / 换 ->/` 最新 `.jsonl`。
- **进自己的 worktree**：会话已在工作区里，开场调 `dyna worktree add --path "$PWD" --branch "$(git branch --show-current)"` 原样返回当前路径（triage 也不用 `--detach`）。
- **会话收尾**：retro、汇报、记录做完后作为最后一条命令：`P="$PWD"; cd ~ && dyna session close "$P" --end-self`（`cd ~` 不可省；报未提交改动时停下问人，不加 `--force`）。
- **分组**：`dyna session set --workspace "$PWD" --group <分组> --title "<仓库名>#<号> <标题>" --json`（`triage` / `in-design` / `in-progress` / `in-review`）。
- **怎么一轮一轮跑**：由 Orca 定时自动化负责（见「定时任务」），起好后汇报下次运行时间。
- **怎么数开着的会话**：`dyna home dispatch` 取配额与分组，再 `dyna session list --json` 统计 `group` 为 `triage`/`in-design`/`in-progress` 且标题匹配 `<仓库名>#<号> …` 的工作区（`in-review`/`done` 与子工作区不占位，同号只认本项目仓库名）。
- **怎么交出 issue**：每轮最多 `perRound` 个，逐个照「开一个 issue 会话」开出并用 `dyna runtime record` 记一笔。

## 子代理

默认走 Claude Code 原生 `Agent` 工具（同族、不建 Orca 子工作区、不开额外标签页）；仅并行改代码建非 Orca 隔离 git worktree，其余在当前 worktree 运行。仅表中标明跨 provider（如 `ui-master`）或人显式要求跨 provider / 指定外部模型时，才走 `orca orchestration worker-start --worktree current`（不加 `--keep-open`，跑完自关）。

| 角色（`design-steward`/`ui-reviewer`/`ui-master`/`uiux-imaginer` 属 `design-studio`，其余属 `idea-loop`） | 隔离 worktree | Claude（原生 `Agent`） | 说明 |
|---|---|---|---|
| `explorer` / 其它只读小任务 | 否 | `model: "haiku"` | 探路与轻量汇总 |
| `issue-triager` | 否（共用批次） | `model: "sonnet"` | backlog 分拣复现 |
| `technical-auditor` / `page-optimizer` / `keyword-miner` / `backlink-analyst` / `geo-analyst` / `results-analyst` | 否 | `model: "sonnet"` | SEO 方向分析 |
| `adr-reconciler` / `design-steward` / `ui-reviewer` / `uiux-imaginer` | 否 | 继承主会话（`opus`） | 对账、审查与设计 |
| `ui-master` | 否 | 跨 provider 走 Orca 编排：`Fable`，`effort: high` | 设计评委（与主会话分模型，避免共用盲点） |
| `verifier` | 否 | 继承主会话（`opus`） | PR 独立全局验证 |
| `implementer` | **是**（非 Orca） | 继承主会话（`opus`）+ `isolation: "worktree"` | 工单实现与验证 |
| `memory-mechanizer` | **是**（非 Orca） | 继承主会话（`opus`）+ `isolation: "worktree"`（或 `dyna worktree add`） | 记忆规矩机械化 |

- **派一个子代理**：默认用原生 `Agent`（按表传 `model` 与 `isolation: "worktree"`；未标 `model` 则省略继承）。例外跨 provider 时，取插件根目录（`dyna plugin root` 或 `claude plugin list --json`），把 `<插件根目录>/agents/<角色>.md` 与任务指针写入 `.tmp/spec-<角色>.md`，跑 `orca orchestration worker-start --environment local --worktree current --agent <provider> --model <model> --effort <effort> --spec-file <任务书> --json`，等 `worker_done`。
- **给子代理发后续消息**：默认用 `SendMessage` 传子代理 id；例外走 `orca orchestration send --to dispatch:<id> --subject "<主题>" --body "<任务>"`，回复 `ask` 用 `orca orchestration reply --id <message_id> --body "<答复>"`。

## 浏览器

- **无头操作**：用户级 `playwright` MCP（`mcp__playwright__browser_*`，`--headless --isolated`）；不收 `file:`，本地文件经静态服务器打开；只能往工作区写文件；工具不在则停下让跑 `/idea-loop:setup`。
- **执行任意 JS**：`browser_evaluate`；长代码用 `browser_run_code_unsafe` 传工作区根目录内的 `filename`。
- **造慢网络、失败的请求**：`page.route` 先等再 `continue`，失败用 `route.fulfill({ status: 500 })` 或 `route.abort()`。
- **把一页摆给人看**：本地文件先 `dyna serve` 或 `python3 -m http.server <port>`，再用 Orca 内置浏览器打开：`orca tab create --url <地址> --worktree path:<会话自己的 worktree> --json`（切前景加 `orca tab switch`）；打不开则截图经「发文件给人」发出并说明看不到交互。
  - SSH 工作区：访问远端 `localhost` 需开启 Settings → Browser → Browse through SSH workspace hosts（不行用 Ports 转发），且已开 SSH CLI 控制权限。
  - SSH 工作区：报 `desktop_browser_bridge_unavailable` 先比版本——远端看 `orca status --json` 的 `runtime.appVersion`（或 `~/.orca-remote/orcad-active.json` 的 `activeAppVersion`），桌面端看 Orca → About；不一致则在桌面端终端跑 `orca environment update --environment <主机名> --force --yes --json`（会重启远端 orcad，静态服务需重启）。升级报「couldn't confirm the current server exited」时，查 `~/.orca-remote/orcad-<activeVersion>/.orcad-pid` 是否缺失，缺失则把 `orca status` 的 `app.pid`（`~/.orca/orcad.lock` 的 `pid`）写入该文件（`echo <pid> > .orcad-pid`）后重试。
- **并行时抢锁**：Playwright MCP 每会话一个浏览器，给了锁目录则用前 `dyna ui lock acquire <锁目录> --owner <名字>` 后先 `browser_close`，用完 `browser_close` 再 `dyna ui lock release`（等 30 分钟未拿到则停下并在交回注明）。Orca 内置浏览器按 `--worktree` 或 `--page <id>` 隔离。
- **要麦克风的流程**：读 `${CLAUDE_PLUGIN_ROOT}/runtime/fake-mic.md`（`@playwright/cli` 带假麦克风，跟运行环境无关）。

## 人的浏览器

用 Orca 内置浏览器（带 Orca 里的登录态，可从 Chrome/Edge 导入 cookie；Google 登录需在 Orca 直登）。SSH 工作区：前提与 `desktop_browser_bridge_unavailable` 排障同「浏览器」。

- **开页面**：`orca tab create --url <地址> --worktree path:<会话自己的 worktree> --json`（指定登录态加 `--profile <profile>`，`orca tab profile list --json` 列出）。
- **读页面**：`orca snapshot --worktree path:<会话自己的 worktree> --json`（或 `--page <id>`，得 `@e…` 引用）；等文字用 `orca wait --text "<文字>" --json`。
- **填表**：`orca fill --element <@e…> --value "<值>" --json`、`orca click --element <@e…> --json`，每步后重 `snapshot`（防跳页加 `--expect-url <绝对地址>`）；登录页、验证码、支付页停下交给人。
- **截图**：`orca screenshot --worktree path:<会话自己的 worktree> --json`（整页 `orca full-screenshot`）；SSH 工作区若本机读不到返回路径则走退路。

## 向人提问

- **问一个单选题**：`AskUserQuestion`（2–4 个选项），Chat UI 渲染为选项卡；人不在场配「推送」。

## 发布审阅页

- **发布一页**：`Artifact` 发布 HTML，权限一律私有，地址写进对话。工具不在或不能私有则写进工作区 `.tmp/`，经「浏览器」的「把一页摆给人看」打开。
- **收回人的批示**：人在会话（Orca chat）里回复。

## 推送

- **推一句话**：`PushNotification`，写明要人做什么。Orca 在会话停下等人时也会自动通知桌面端与配对手机（SSH 工作区需 Settings → Notifications → Machines 未关闭该主机）。

## 发文件给人

- **发一个文件**：文件放进当前工作区 `.tmp/` 下，跑 `orca file open <绝对路径> --worktree path:<会话自己的 worktree> --focus --json` 在 Orca 标签页打开，并在回复写出路径（工作区外先拷入；SSH 工作区需开 SSH CLI 控制权限）。

## 调用 MCP

- **调一个 MCP 工具**：调原生工具，延迟加载先 `ToolSearch` 的 `select:<工具名>`。用用户级（`~/.claude.json`）与 Orca 共享 MCP，不在两处重复登记。

## 装与设置

- **MCP**：用户级 `claude mcp add --scope user …`，终端 `claude` 后 `/mcp` 授权，查 `claude mcp get <名字>`；或 Orca 设置界面登记共享 MCP（查 `orca mcp list --json`），不重复登记。
- **Playwright MCP**：查 `claude mcp get playwright`（或 `orca mcp list --json`），需 `--headless --isolated`；修法 `claude mcp add --scope user playwright -- npx -y @playwright/mcp --headless --isolated`。
- **Mobbin MCP**：属 `design-studio`（可选，找参考用，不随 `idea-loop` 带）。在 Orca MCP 设置界面加 HTTP 服务 `mobbin`（`https://api.mobbin.com/mcp`，全 provider 开启并 OAuth 登录），查 `orca mcp list --json`。
- **OpenSEO MCP**：可选，SEO 分类用。在 Orca MCP 设置界面加 HTTP 服务 `openseo`（`https://app.openseo.so/mcp`，全 provider 开启并 OAuth 登录），查 `orca mcp list --json`（Claude 工具名 `mcp__openseo__<工具>`）。
- **允许规则**：Orca 默认 `--dangerously-skip-permissions` 起 Claude；改逐条批准时规则打印给人加进 `~/.claude/settings.json` 的 `permissions.allow`。SSH 工作区：提醒开启 Settings → SSH → 编辑主机 → Advanced Connection → Allow this host's orca CLI to control Orca。
- **把目录加成 Orca 的项目**：home 和各项目 clone 跑 `orca repo add --path <目录>`；查 `orca repo list`。
- **看板状态**：Orca 看板设置（左下角「|ı|」→ 齿轮）把 Todo 改名 Triage，后加 Design 列给 `in-design`；从 `profiles/<profile>/profile-state.db` 的 `workspaceStatuses` 读出该列 id，与默认值 `status-7` 不同时跑 `dyna env set orca.status.in-design <id>` 写入。
