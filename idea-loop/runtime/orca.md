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
- **开一个 issue 会话**：沙箱外跑，分支取 `dyna issues show` 或 `issue/<号>-<slug>`，`--base` 传 `origin/<baseBranch>`（取自 `candidates` / `show` 返回的 `baseBranch`）或省略由命令自动解析（集成分支子 issue 即使传入主分支也会自动切到父集成分支；不传 agent/模型/思考强度，用 Orca 默认配置）：`dyna session open --project <项目名> --name <号>-<slug> --branch <分支> --base origin/<baseBranch> --issue <号> --title "<仓库名>#<号> <标题>" --group <分组> --prompt "<prompt>" --json`；同项目同号已有工作区时原地新开 chat 并归位（返回 `reused: true`）；没有工作区时自动接回唯一的本地或远端 issue 分支，否则新建。返回 `workspace.path` 与 `session.id`，非 0 本轮不交出（报错含「归位没成」则本轮不再交出别的 issue）；成功后 `dyna runtime record --issue <号> --repo <仓库名> --period <todo|triage|in-design> --session <会话 id>`。
- **给别的会话发消息**：`dyna session send <会话 id> "<原文>" --json` 拿 `request`；等结果用 `dyna session wait <request> --limit 30m --json`（`status=done` 且 `outcome=success`；超时退出 2），再 `dyna session read <会话 id> --json`。
- **读一个会话的记录**：`dyna session read <会话 id> --limit <条数> --json`（自己写 `self`）；原始记录在 `~/.claude/projects/<工作区路径 / 换 ->/` 最新 `.jsonl`。
- **进自己的 worktree**：会话已在工作区里，开场调 `dyna worktree add --path "$PWD" --branch "$(git branch --show-current)"` 原样返回当前路径（triage 也不用 `--detach`）。
- **会话收尾**：仅 issue 已关闭（done / canceled）、retro、汇报、记录做完后作为最后一条命令：`P="$PWD"; cd ~ && dyna session close "$P" --end-self`（`cd ~` 不可省；报未提交改动时停下问人，不加 `--force`）。
- **分组**：`dyna session set --workspace "$PWD" --group <分组> --title "<仓库名>#<号> <标题>" --json`（`triage` / `in-design` / `todo` / `in-progress` / `in-review` / `blocked`）；外部等待进出与查询用 `dyna session block`、`dyna session unblock`、`dyna session blocked`（参数见 `--help`）。
- **怎么一轮一轮跑**：由 Orca 定时自动化负责（见「定时任务」），起好后汇报下次运行时间。
- **怎么数开着的会话**：`dyna home dispatch` 取配额与分组，再 `dyna session list --json` 统计 `group` 为 `triage`/`in-design`/`in-progress` 且标题匹配 `<仓库名>#<号> …` 的工作区（`todo`/`in-review`/`blocked`/`done` 与子工作区不占位，同号只认本项目仓库名）。
- **怎么交出 issue**：按目标阶段去重：同项目同号工作区，派 `todo` 只跳过 `in-progress` / `in-review` / `blocked`，派 `in-design` 只跳过 `in-design`，派 `triage` 只跳过 `triage`；`todo` 或前序阶段列等待接手的仍可派。每轮最多 `perRound` 个，逐个统一用 `dyna session open` 照「开一个 issue 会话」交出并用 `dyna runtime record` 记一笔。

## 子代理

默认经 `dyna agent tier resolve <档位> --json` 决定通道：`dispatch` 为 `native` 时走 Claude（原生 `Agent`）工具（同族、不建 Orca 子工作区、不开额外标签页；隔离方式见下方角色表）；`dispatch` 为 `spawn`（跨 provider 或原生工具不支持）时走 `dyna agent spawn` 经 Orca 编排启动（默认 `--worktree current`，跑完自关）。各档模型用 `dyna env set tier.t<1..4> <provider>:<model>[:<effort>]` 配置，未配置时 `t1` 自动回退同族轻量档、`t2`–`t4` 继承主会话。

| 角色（`designer-master` 属 `design-studio`，其余属 `idea-loop`） | 档位 | 隔离 worktree | 原生参数与说明 |
|---|---|---|---|
| `explorer` / 其它只读小任务 | `t1` | 否 | 探路与轻量汇总 |
| `issue-triager` | `t1` | 否（共用批次） | backlog 分拣复现 |
| `implementer` | `t2` | **是**（非 Orca） | 工单实现与验证：单仓库当前仓加 `isolation: "worktree"`；多仓库嵌入代码仓省略原生隔离，由执行方在各涉及仓库用 `dyna worktree add` 自建独立 worktree |
| `memory-mechanizer` | `t2` | **是**（非 Orca） | 记忆规矩机械化：从 home 改外部目标代码仓时省略原生隔离，由 worker 在目标代码仓用 `dyna worktree add` 自建独立 worktree |
| `adr-reconciler` | `t3` | 否 | 知识库 spec 与 ADR 对账 |
| `verifier` | `t3` | 否 | PR 独立全局验证 |
| `designer-master` | `t4` | 否 | 跨模型独立设计审查者：下限检查、验收与档案对账（建议配跨 provider 避免共用盲点） |

- **派一个子代理**：先跑 `dyna agent tier resolve <档位> --json`（可加 `--provider`/`--model`/`--effort` 单次覆盖）。`dispatch: "native"` 时用原生 `Agent`：prompt 第一行写「先读 `<插件根目录>/runtime/worker-contract.md`」（操作者底线），按 `nativeModel` 传 `model`（为 `inherit` 时省略继承），隔离方式按上方角色表；需执行方自建时，在派工消息中写明由执行方用 `dyna worktree add` 自建独立 worktree。`dispatch: "spawn"` 时把任务书写入 `.tmp/spec-<角色>.md`（或 stdin 传 `-`），跑 `dyna agent spawn --tier <档位> --role <角色> --spec-file <任务书> --json`（自动在任务书头部注入底线与角色定义指针），等 `worker_done`。
- **给子代理发后续消息**：`native` 用 `SendMessage` 传子代理 id；`spawn` 走 `orca orchestration send --to dispatch:<id> --subject "<主题>" --body "<任务>"`，回复 `ask` 用 `orca orchestration reply --id <message_id> --body "<答复>"`。

## 浏览器

- **全部做法**：读 `${CLAUDE_PLUGIN_ROOT}/runtime/playwright-cli.md`（`playwright-cli` 命名会话，跟运行环境无关）。

## 交互浏览器

用 Orca 内置浏览器（带 Orca 里的登录态，可从 Chrome/Edge 导入 cookie；Google 登录需在 Orca 直登）。分展示页（摆给人看/等人接手，留给人关）与自用页（agent 借登录态自查，用完关闭）。SSH 工作区的前提与 `desktop_browser_bridge_unavailable` 排障见「把一页摆给人看」下两条。

- **把一页摆给人看**：单独新开、不与自用页混用，留给人自己关。本地文件先 `dyna serve` 或 `python3 -m http.server <port>`，再用 `orca tab create --url <地址> --worktree path:<会话自己的 worktree> --json` 打开（切前景加 `orca tab switch`）；打不开则截图经「发文件给人」发出并说明看不到交互。
  - SSH 工作区：访问远端 `localhost` 需开启 Settings → Browser → Browse through SSH workspace hosts（不行用 Ports 转发），且已开 SSH CLI 控制权限。
  - SSH 工作区：报 `desktop_browser_bridge_unavailable` 先比版本——远端看 `orca status --json` 的 `runtime.appVersion`（或 `~/.orca-remote/orcad-active.json` 的 `activeAppVersion`），桌面端看 Orca → About；不一致则在桌面端终端跑 `orca environment update --environment <主机名> --force --yes --json`（会重启远端 orcad，静态服务需重启）。升级报「couldn't confirm the current server exited」时，查 `~/.orca-remote/orcad-<activeVersion>/.orcad-pid` 是否缺失，缺失则把 `orca status` 的 `app.pid`（`~/.orca/orcad.lock` 的 `pid`）写入该文件（`echo <pid> > .orcad-pid`）后重试。
- **开页面**：自用页按根域名每站最多开 1 个：`orca tab create --url <地址> --worktree path:<会话自己的 worktree> --json`（指定登录态加 `--profile <profile>`，`orca tab profile list --json` 列出），记住返回的 `browserPageId`；同根域名再查其他地址原地复用：`orca goto --url <地址> --page <id> --json`。
- **读页面**：`orca snapshot --page <id> --json`（无自用页签标识时改用 `--worktree path:<会话自己的 worktree>`，得 `@e…` 引用）；等文字用 `orca wait --text "<文字>" --page <id> --json`。
- **填表**：`orca fill --element <@e…> --value "<值>" --page <id> --json`、`orca click --element <@e…> --page <id> --json`，每步后重 `snapshot`（防跳页加 `--expect-url <绝对地址>`）；登录页、验证码、支付页留给人接手与自己关。
- **截图**：`orca screenshot --page <id> --json`（整页 `orca full-screenshot --page <id>`）；SSH 工作区若本机读不到返回路径则走退路。
- **关页面**：自用页查完/截完即关（顺序查多站看完一站就关，需对照时用完逐个关）：`orca tab close --page <id> --json`。只传自己新建拿到的 `browserPageId`；不按 `--index` 或遍历关页签；展示页、登录/验证码/支付页与人开的页留给人自己关。
- **被目标站拦住时**：目标站拦住 Orca 内置浏览器（如部分 Google 登录），改用 Claude in Chrome（`mcp__claude-in-chrome__*`，先 `ToolSearch` 加载）。

## 向人提问

- **问一个单选题**：`AskUserQuestion`（2–4 个选项），Chat UI 渲染为选项卡；人不在场配「推送」。

## 发布审阅页

- **发布一页**：`Artifact` 发布 HTML，权限一律私有，地址写进对话。工具不在或不能私有则写进工作区 `.tmp/`，经「交互浏览器」的「把一页摆给人看」打开。
- **收回人的批示**：人在会话（Orca chat）里回复。

## 推送

- **推一句话**：`PushNotification`，写明要人做什么。Orca 在会话停下等人时也会自动通知桌面端与配对手机（SSH 工作区需 Settings → Notifications → Machines 未关闭该主机）。

## 发文件给人

- **发一个文件**：文件放进当前工作区 `.tmp/` 下，跑 `orca file open <绝对路径> --worktree path:<会话自己的 worktree> --focus --json` 在 Orca 标签页打开，并在回复写出路径（工作区外先拷入；SSH 工作区需开 SSH CLI 控制权限）。

## 调用 MCP

- **调一个 MCP 工具**：调原生工具，延迟加载先 `ToolSearch` 的 `select:<工具名>`。用用户级（`~/.claude.json`）与 Orca 共享 MCP，不在两处重复登记。

## 装与设置

- **MCP**：用户级 `claude mcp add --scope user …`，终端 `claude` 后 `/mcp` 授权，查 `claude mcp get <名字>`；或 Orca 设置界面登记共享 MCP（查 `orca mcp list --json`），不重复登记。
- **`@playwright/cli`**：全局装 `npm i -g @playwright/cli`，查 `playwright-cli --version`；不在 `PATH` 上就重装。
- **Mobbin MCP**：属 `design-studio`（可选，找参考用，不随 `idea-loop` 带）。在 Orca MCP 设置界面加 HTTP 服务 `mobbin`（`https://api.mobbin.com/mcp`，全 provider 开启并 OAuth 登录），查 `orca mcp list --json`。
- **TasteLabs MCP**：属 `design-studio`（可选，免费 200 credits 起步，不随 `idea-loop` 带）。在 Orca MCP 设置界面加 HTTP 服务 `taste-engine`（`https://mcp.tastelabs.com/mcp`，全 provider 开启并 OAuth 登录或配 Bearer API Key），查 `orca mcp list --json`。
- **允许规则**：Orca 默认 `--dangerously-skip-permissions` 起 Claude；改逐条批准时规则打印给人加进 `~/.claude/settings.json` 的 `permissions.allow`。SSH 工作区：提醒开启 Settings → SSH → 编辑主机 → Advanced Connection → Allow this host's orca CLI to control Orca。
- **把目录加成 Orca 的项目**：home 和各项目 clone 跑 `orca repo add --path <目录>`；查 `orca repo list`。
- **看板状态**：Orca 看板设置（左下角「|ı|」→ 齿轮）把 Todo 改名 Triage，后加 Design 列给 `in-design`，并确认 Blocked 列给 `blocked`；从 `profiles/<profile>/profile-state.db` 的 `workspaceStatuses` 读出列 id，与默认值不同时写入：`in-design` 默认 `status-7`（`dyna env set orca.status.in-design <id>`），`blocked` 默认 `status-6`（`dyna env set orca.status.blocked <id>`）。可选新增 Todo 列供跨阶段交接等待，`dyna env set orca.status.todo <id>` 配置其 id（默认空）；未配置时 `dyna session set --group todo` 保留原列并提示，`dyna session list --group todo` 返回空列表。

## 盯 PR

用 Orca `watch-pr` 自动化（需先在设备配好 `orca.watch-pr.bot`，指向已连 GitHub 连接器的 Orca bot；未配置时走能力清单退路）。

- **挂载监听**：先跑 `dyna env get orca.watch-pr.bot --json` 读 `value`（空则走退路）；再挂监听取 id（单引号 heredoc 防 zsh 展开反引号）：

```sh
orca automations watch-pr "<owner/repo#n>" --bot "<bot 名>" --for 24h --json --prompt "$(cat <<'EOF'
<prompt>
EOF
)"
```

`watch-pr` 是 `--once` 一次性监听：首条匹配事件或到期（默认 `2h`，传 `--for 24h`）即删，续盯需重挂。

- **取消监听**：`orca automations remove <id> --json`。
