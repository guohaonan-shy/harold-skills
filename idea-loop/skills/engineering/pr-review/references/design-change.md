# 设计变更

人接受了跟冻结画布不同的设计（接受实现，或自己改了主意）。画布只由 `design-studio:design-overall` 的「定稿后再改」改，`delta/` 和画布都不手改。**轻档**没有冻结画布，不走此入口：直接改代码，并在 `<项目目录>/docs/design/tmp/<spec-slug>/picked.json` 把对应块标成「人后来改了」（`"humanChanged": true`，`"humanChangedQuote"` 填人的原话）提交到 home，后续走查跳过该块。

1. **没装 design-studio**（会话的 skill 清单里没有 `design-studio:` 开头的）：停下，告诉人装了才能改画布，装法见 [ui-walkthrough.md](ui-walkthrough.md) 的「没装 design-studio」。
2. **委托**：调 `design-studio:design-overall`（模式「定稿后再改」），给项目目录、画布目录的绝对路径、人的原话、受影响的状态名、截图（UI 走查发现里的图，或人给的）。
3. **摆给人**：它交回改了哪几格、最终版本、人的原话、评委意见、改了的文件。停下，把评委意见（带编号）、分数、新旧两版截图摆给人，人逐条定：就用这一版、改哪几条、不改。人的话交回它，直到定下一版，或维持原画布（到此为止）。
4. **提交**：照 `idea-loop:wiki-conventions` 的「知识库落地」，把它定稿时交回的文件 `commit` 到 home，消息 `docs(design): <spec-slug> 设计变更 —— <一句话>`。画布不进代码分支；代码推送到 **PR 分支**。
5. **代码跟上**：代码跟新画布不一致、来源又不是「接受实现」的，照 `../SKILL.md` 的「回工单」追加设计变更那一格再派；接受实现的，代码不动。

提交链接记进「做了什么」；新画布与代码是否一致，在下一轮 UI 走查里核。
