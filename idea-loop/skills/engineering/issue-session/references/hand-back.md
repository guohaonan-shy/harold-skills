# todo 会话把 issue 交回

todo 会话读 spec 时碰到下面情形，spec 往下做不了。完成条件：写好的 spec 与交接笔记（`<docs>/raw/issues/$ARGUMENTS.md`，写清停在哪、要人定什么或设计待定稿）已提交到 home，issue 状态已翻（或 `in-design` 为「不用」时设计在本会话里做完）。

- **要人定的**（spec 里要写「需要 grill」「待定」；bug 只有 [bug-playbook.md](bug-playbook.md)「只问三种」里的算）：把要人定什么写进 `<docs>/raw/issues/$ARGUMENTS.md` 提交到 home（不发公共评论），`dyna issues set <docs> triage $ARGUMENTS`，去「收尾」；人在 triage 会话里定。
- **spec 已定稿、碰 UI（有「前端交互」，需要精细 UI 设计）、没有设计定稿摘要（及历史冻结/轻档摘要）**：把停在哪、设计待定稿写进 `<docs>/raw/issues/$ARGUMENTS.md` 提交到 home（不发公共评论），`dyna issues set <docs> in-design $ARGUMENTS`，去「收尾」；设计会话先判档再做，完成后回 todo。
- **triage 为「不用」**（`set triage` 被拒）：需要外部/同事回复的，发公共评论并 `dyna issues set <docs> backlog $ARGUMENTS --comment=等你：<要人定什么>`；内部待定照 [hold.md](hold.md) 写进私有笔记并翻回 backlog，去「收尾」。
- **in-design 为「不用」**（`set in-design` 被拒）：要设计的，照 [design-session.md](design-session.md) 在本会话里做完（未进入新阶段）。

交回 triage / in-design 后，照 [wrap-up.md](wrap-up.md) 的「交接停下」推分支、移入 `todo` 分组，汇报后停下；工作区与分支留给下一阶段。多仓库翻状态前照 [multi-repo.md](multi-repo.md) 推送。

夜里照 [night-mode.md](night-mode.md)。
