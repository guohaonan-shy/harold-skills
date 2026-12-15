# Spec 轴审查输出（第 1 轮，审的版本 759caad，基准 origin/main）

## S1

`idea-loop/skills/engineering/to-spec/SKILL.md:16`：起草 spec 的说明里加的「先诊断」那段，括号里列了 skill、参考、agent 定义，没列项目的 CLAUDE 指令文件；工单第 02 张列了五种。守这段的测试只核了笼统的「给 agent 读的文档」。说明文件离 5000 字上限只剩 10 字。

## S2

`idea-loop/skills/productivity/writing-for-agents/SKILL.md:81`（相关性一条）。工单给这条写好了改写文本：通用文档「不带任何项目信息」，项目级文档（项目根的两种指令文件、项目自己的知识库）才带项目信息。实现写成「不带项目信息」「项目级的文档才带」，去掉了「任何」，也没说哪些算项目级。读规则的 agent 仍能从通用文档那串列举反推出其余都是项目级。

## S3

`idea-loop/skills/productivity/retro/SKILL.md:60` 写了「是/否题要答改前否、改后是才算规则真的让 skill 变了」，工单说验收方式只在仓库约定里写一处、retro 不复述。但 retro 会在别的项目里跑，那里读不到本仓库的约定。
