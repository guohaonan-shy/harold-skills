# todo 会话把 issue 交回

todo 会话读 spec 时碰到下面情形，spec 往下做不了。完成条件：写好的 spec 已提交到 home，issue 状态翻了（或 `in-design` 为「不用」时设计在本会话里做完），评论写清停在哪、spec 在 home 的提交号。

- **要人定的**（spec 里要写「需要 grill」「待定」；bug 只有 [bug-playbook.md](bug-playbook.md)「只问三种」里的算）：`dyna issues set <docs> triage $ARGUMENTS --comment=<要人定什么、spec 在 home 的提交号>`，去「收尾」；人在 triage 会话里定。
- **spec 已定稿、碰 UI（有「前端交互」，需要精细 UI 设计）、没有冻结摘要也没有轻档摘要**：`dyna issues set <docs> in-design $ARGUMENTS --comment=<停在哪、spec 在 home 的提交号>`，去「收尾」；设计会话先判档再做，完成后回 todo。
- **triage 为「不用」**（`set triage` 被拒）：要人定的，照「先放着」翻回 backlog（`dyna issues set <docs> backlog $ARGUMENTS --comment=等你：<要人定什么>，spec 在 home 的提交号`），去「收尾」。
- **in-design 为「不用」**（`set in-design` 被拒）：要设计的，照 [design-session.md](design-session.md) 在本会话里做完（未进入新阶段）。

夜里照 [night-mode.md](night-mode.md)。
