# 先放着

人说先放着或暂缓（会话的任何一步）时读这份。先分流：

- **有明确外部唤醒事件的等待**（等发版后特有收尾、等同事或外部 bot 回复）：不动 issue 状态、不关会话；有未提交的知识库或代码先照第 1–2 步落盘推送，需要外部回复时用 `dyna issues note` 发公共评论「等你：<在等什么>」，再执行 `dyna session block`（参数见 `--help`）进 `Blocked` 等唤醒。
- **其余主观先放着 / 无限期搁置**：照下面步骤让知识库改动、私有交接笔记和代码留在远端、issue 回 `backlog`，完成后回会话的「收尾」：

1. 把停在哪个阶段、卡点与暂停原因写进 `<docs>/raw/issues/$ARGUMENTS.md`，连同已写的知识库改动一起提交到 home（照 `idea-loop:wiki-conventions` 的「知识库落地」）。
2. 已有分支且有未推送的代码提交，用 `dyna git push` 推上去。
3. `dyna issues set <docs> backlog $ARGUMENTS`（个人暂停不发公共评论）。

下一个会话从 `dyna issues show` 拿状态、分支与 spec，读 `<docs>/raw/issues/$ARGUMENTS.md` 了解暂停原因接上。
