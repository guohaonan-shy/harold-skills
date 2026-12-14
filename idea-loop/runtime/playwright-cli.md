# 浏览器（agent 自己用）

各运行环境说明『浏览器』的「全部做法」指到这里。这份跟运行环境无关：agent 自己用、人不看的浏览器，在哪个运行环境里都照这份做。要人看一眼或介入一步的，用『交互浏览器』。

- **装与查**：全局装 `npm i -g @playwright/cli`，查 `playwright-cli --version`；查不到就照『装与设置』让人装，不现拉。
- **一个任务一个命名会话**：会话名取自己的任务名（子代理用自己的任务名），每条命令都带 `-s=<会话名>`；每个会话是自己的浏览器进程，几个子代理同时开互不干扰，不用排队。在 worktree 的 `.tmp/` 下跑命令，`playwright-cli` 写出的快照目录 `.playwright-cli/` 落在当前目录。
- **默认无头**：不加 `--headed`，不弹有界面的窗口。
- **命令**（`S` 是会话名；`--raw` 只印值）：

  ```
  playwright-cli -s=S open <url>                 # 起会话并打开
  playwright-cli -s=S snapshot                   # 找元素，拿 ref
  playwright-cli -s=S click <ref>                # 点
  playwright-cli -s=S fill <ref> "<值>"          # 填
  playwright-cli -s=S --raw eval "() => <表达式>" # 读页面上的值
  playwright-cli -s=S screenshot --filename=<路径>
  playwright-cli -s=S close                      # 收工，每个会话用完都关
  ```
- **本地文件**：`file:` 地址会被拦，先起静态服务器（`dyna serve` 或 `python3 -m http.server <port>`）再开 `http://127.0.0.1:<port>/…`。
- **执行长代码**：代码写成 `async (page) => { … }` 存进文件，`playwright-cli -s=S --raw run-code --filename=<文件>`；返回值直接印出来，要存成文件就重定向到文件。
- **造慢网络和失败的请求**：失败用 `playwright-cli -s=S route '<地址模式>' --status=500`（断网式失败用 `--abort`），`unroute` 撤掉；慢网络用 `run-code`，在 `page.route` 的处理函数里先等再 `route.continue()`。
- **登录态**：默认无登录。
  - 调用方给了测试账号的状态文件：开页前 `playwright-cli -s=S state-load <文件>`。
  - 没给又必须登录的：停下，交回里写「要登录：<站点>」，不自己弹有界面的窗口。
  - 人确认要介入时才这样临时登录一次：`playwright-cli show` 让人点一次登录，`playwright-cli -s=S state-save <worktree>/.tmp/auth/<站点>.json` 存下，用完即删这个文件。
- **要麦克风的流程**：读同目录的 `fake-mic.md`。
