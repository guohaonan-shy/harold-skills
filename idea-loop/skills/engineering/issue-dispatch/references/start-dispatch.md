# 起调度

人敲 `/idea-loop:issue-dispatch`（在哪个目录都行）时按下面四步做完，再做第一轮。定时到点调起的轮次不走这里。完成条件：`dispatch-home` 开着，各项目旧「调度」节已处理（并入 `dyna env` 或人不同意），旧的 `dispatch-<仓库名>` 任务都停用了。

1. **建任务**：用『定时任务』在 home（`~/home`）建，已有就更新：任务 id `dispatch-home`，标题 `issue 调度`，cron `7,37 * * * *`（每 30 分钟，分钟避开 0 和 30），prompt 调起 `idea-loop:issue-dispatch`（写法照『定时任务』里的 prompt 写法，不带参数），工作目录 home。汇报里写下次运行的时间。
   - 模型：`SKILL.md` 不在开头钉模型和思考强度。汇报里提醒人：在运行环境里把 `dispatch-home` 的模型手动选成 Sonnet（在哪里选，照『会话管理』「调度」里写的）。
2. **调度参数（`dyna env`）**：
   - 默认时段与上限都在 dyna 里，不用建配置文件（`dyna env list` 看当前值，改时段或上限用 `dyna env set`）。
   - 项目清单里（`dyna home projects`）哪个项目的 `ISSUE_TRACKER.md`（项目目录下）还有「调度」一节，就把当前 `dyna env list` 和并入这一节的数之后的样子一起摆给人看（改前改后），人同意后才写入：旧表的「上限」并进 `dispatch.periods`（`dyna env set dispatch.periods "<开始–结束 派什么 每轮最多新开; ...>"`），状态上限照默认；几个项目的旧表不一样，逐个列出，让人选用哪一份。写入后删掉那个项目 `ISSUE_TRACKER.md` 里的「调度」一节，只提交删节后的文件（`dyna home commit "dispatch: 删旧调度节" ~/home/projects/<名字>/ISSUE_TRACKER.md`，写从 home 起的完整路径，在项目目录里起也提交得进去）。人不同意就都不动，汇报里写明。
3. **停用旧任务**：『定时任务』列出已有的，id 是 `dispatch-<仓库名>` 的逐个停用（只停用，不删）。不停的话旧任务和 `dispatch-home` 各跑各的，会给同一个 issue 各开一个会话。汇报里列出停了哪几个。
4. **第一轮**：立刻照 `SKILL.md` 的「每一轮」做。
