# 先放着

人说先放着（会话的任何一步）时读这份。交付：知识库改动、私有交接笔记和代码都留在远端，issue 回 backlog；完成后回会话的「收尾」。

1. 把停在哪个阶段、卡点与在等什么写进 `<docs>/raw/issues/$ARGUMENTS.md`，连同已写的知识库改动一起提交到 home（照 `idea-loop:wiki-conventions` 的「知识库落地」）。
2. 已有分支且有未推送的代码提交，用 `dyna git push` 推上去。
3. `dyna issues set <docs> backlog $ARGUMENTS`（仅需要外部/同事回复的卡点加 `--comment=等你：<在等什么>` 发公共评论，个人暂停不发公共评论）。

下一个会话从 `dyna issues show` 拿状态、分支与 spec，读 `<docs>/raw/issues/$ARGUMENTS.md` 了解暂停原因接上。
