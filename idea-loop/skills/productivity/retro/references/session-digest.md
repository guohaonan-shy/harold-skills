# 取会话记录并压缩

1. 定位：默认跑不带参数的 `dyna retro locate`，它按这场会话自己的 id（依次读环境变量 `CLAUDE_CODE_SESSION_ID`、`ANTIGRAVITY_CONVERSATION_ID`、`CODEX_THREAD_ID`）在 Claude Code（`~/.claude/projects/`）、Antigravity（`~/.gemini/antigravity-cli/brain/` 与 `$ANTIGRAVITY_APP_DATA_DIR/brain/`）与 Codex（`~/.codex/sessions/`）的会话目录里找，跟当前目录无关。没有 id 或找不到文件时才加 `--marker "<开场标记>"`：issue 会话用 `issue-session，参数 <号>`（调度发给会话的任务原文）；手动调时，用这场会话开场第一句里不带引号的一小段，记不得就问人。标记只认第一条人的发言里有没有，别处出现过不算。
2. 退出码为 2（按 id 和标记都找不到文件，或对上了不止一份——会话恢复会新起一份带着旧历史的文件，两份开场相同）：用『会话管理』读本会话的记录（做法照 `dyna runtime show 会话管理`），拿到的会话记录文件当下一步的输入；导出的是压缩包就先解开。
3. 压缩：`dyna retro digest <文件> > .tmp/retro/<YYYY-MM-DD>-<主题>/digest.md`（支持 Claude Code / Antigravity / Codex 三种转录格式），只读这份。它是人的每一条发言，每条前面带着上一条 AI 回复的结论（前略的部分是被截掉的开头）；人在提问卡片里的回答也是一条人的发言，标着「提问卡片」，带着题干和选项；别的工具调用和输出都没有。压缩点在里面有一行标出。

取不到记录就停下告诉人；完成条件：`digest.md` 在 `.tmp/retro/` 下生成。
