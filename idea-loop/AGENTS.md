# idea-loop 维护约定

## skill 分类

skill 放在 `skills/<分类>/<slug>/SKILL.md`。两个分类：

- **engineering**：按生产工程的标准，从一个想法走到合并进主干的代码：spec、工单、实现、review。
- **productivity**：不绑定某一段流程的能力和效率工具：追问想法、给 agent 写文档、知识库的约定与维护、决策规则、交付证据。

产出是界面、设计档案或 `DESIGN.md` 的不在这里，放插件 `design-studio`。一个 skill 同时沾两类时，按它服务谁归类：只服务从想法到代码那一条流程的，归 engineering；几条流程都要用、或只服务人自己的工作方式的，归 productivity。

## 参考资料归谁

plugin 级不设 `references/`，每份参考资料归一个 skill：

- **只服务一个流程的内部细节**，放在那个 skill 自己的 `references/`，只有这个 skill 和它起的 agent 读。别的 skill 也要读，说明它不只服务一个流程：升成 skill，或挪进真正用它的那个 skill。例外一处：`pr-review` 的审查标准由 `issue-session`、`pr`、`implement` 和操作者底线页 `runtime/worker-contract.md` 直接读（调 `pr-review` 会开跑一轮 review；底线页把其中的 Diff 注释审计交给每个改代码的子代理），写在 `writing-for-agents` 的 `SKILL-MECHANICS.md`。
- **一种独立的能力、多处要用**（`tdd`、`wiki-conventions`、`verify`、`evidence`、`issues`、`ui-measure`、`pr`），本身就是一个 skill，不设 `disable-model-invocation`，让别的 skill 和 agent 能取到。

## 登记

`plugin.json` 的 `skills` 按分类目录登记，新 skill 放进已有分类不用改它；新开一个分类要把目录加进去。现有清单以目录本身为准。
