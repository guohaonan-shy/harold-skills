# 冻结

会话收到人的签字（全部或一部分）时从头读到「停下，输出」，部分冻结读「部分冻结」；接手一份已经冻结过一部分的设计时读「部分冻结后重开」。冻结之后的设计变更不在这里：读 [design-change.md](design-change.md)。

## 在 `docs/design/tmp/<设计名>/` 落齐

```
docs/design/tmp/<设计名>/
├── intent.md                   意图文件（随画布提交；参考点的截图在 canvas/assets/refs/）
├── taste/                      阶段一拆出的候选零件（冻结时不提交，归档时随目录清掉）
├── page/                       旧审阅页留下的目录（早先开始的设计才有，冻结时清）
├── canvas/
│   ├── canvas.js、annotate.js、flow.js、LICENSE  画布脚本与许可（新画布才有，见 [canvas.md](canvas.md)）
│   ├── v<N>.html                  静态画布的各个版本（见 [canvas.md](canvas.md)）
│   ├── motion-v<N>.html           动效画布的各个版本（开了动效才有）
│   ├── <设计名>-design.md      冻结记录
│   ├── assets/                    矩阵每格截图（按格名，完整矩阵只在这里）、定格帧或 GIF、素材段的生成素材、画布引用的素材、assets/refs/ 里意图文件还引用着的参考图
│   ├── freeze.json                冻结结果，交给调用方（见「freeze.json」）
│   ├── flows/                     交互图（PNG，文件名 flow-<n>-<page>--<state>.png），拼图输入在 flows/src/
│   └── work/                      打磨过程的临时件：scores.json、adapt-scores.json、run.txt、每轮的目录（冻结时清）
```

冻结不写 `delta/`：之后的需求周期里，「设计长什么样」只看 `canvas/`，它是唯一的设计真相。对设计档案的差异 `delta/` 只在合并前由 `design-studio:ui-reviewer` 的归档模式从最终画布加实现整份写出。

记录叫 `<设计名>-design.md` 而不是 `<设计名>.md`：wiki-link 按文件名解析，后者容易跟需求文件撞名。frontmatter 写 `type: design`、`tags`、`summary`（一句话，≤60 字）、`related`（带引号的 wikilink 列表）。

打磨时只在本地、不提交。冻结后 `canvas/` 由调用方提交；它留到代码 PR 合并之后的归档（归档模式在合并前从最终画布加实现写出 `delta/`，代码 PR 合并成功后归档命令把要长期留下的东西——状态、动效、决定、候选——并进 `prod/` 后清掉 `tmp/<设计名>/`）。

冻结记录正文六节，短：

- **意图**：取自意图文件的意图条目，逐字一致（意图文件本身也随画布提交，以它为准）。
- **冻结了什么**：画布路径、矩阵每格、mismatch 阈值；有动效就加每条动效的理由与 token、restraint 结算、帧证据；有素材就每个素材一行。
- **打磨轨迹**：`scores.json` 的版本与分数，一版一行；意图文件的「人的决定」和「已排除」全文搬进来；素材单（写在最后一轮的 `work/round-<N>/notes.md` 里）也搬进来。
- **设计法候选**：签字时从画布里提炼出的、可能成为设计法的规律（Distill-back），每条一行：规则全文 + 它将挂在哪个档案对象上（页面、组件、动效或用户路径的名字，不加链接：对象文件要到合并前归档才写出）；没有就一行「无」。
- **签字**：人的原话，静态与动效两次各记一次；人的方向修订；被分流回发散那一段的 note。
- **冻结后的变更**：冻结之后每次设计变更记一行（行格式在 [design-change.md](design-change.md) 的「人定之后」，由那时的编排者记）。冻结时这一节写一行「无」。

落完删掉画布上并排对照的「现在的样子」那一块（改已上线界面时放的），再清掉 `tmp/<设计名>/page/`（有才有）、`tmp/<设计名>/canvas/work/`（版本与分数、人的决定已经在记录里）、`canvas/assets/refs/` 里意图文件没再引用的参考图，以及没签字的画布版本：静态和动效各只留签字的那一版。`taste/` 不提交、不进 `freeze.json` 的 `files`，归档时随整个 `tmp/<设计名>/` 清掉。`intent.md` 和 `canvas/` 其余全部保留，它们要进 git。

## 交互图

一个场景一张「UI 流程图」（需求文件写了哪几个场景就哪几张，没写就按意图文件里用户走的路径分），截图取自冻结画布：新画布每一格单独打开那一块再截（怎么单独打开见 [canvas.md](canvas.md)），可用 `dyna design reference shot`；每一格的截图规格照「截图标注」，两样的做法在 `design-studio:design-archive`；用 `dyna design flow compose` 拼，PNG 落 `docs/design/tmp/<设计名>/canvas/flows/`。

- **每一步带 `state`**，填这一格对应的状态名（与 `freeze.json` 的 `matrix` 同名）。**不带** `--archive` / `--delta`：冻结不写 `delta/`，档案里还没有这些状态，命令核不了；对回档案状态由合并前的归档做。
- **文件名**：`flow-<n>-<page>--<state>.png`，`<page>--<state>` 是这张图第一格的状态名，归档命令靠它判断这张图属于哪个页面（图旁边的 `.states.json` 记着每一格的状态）。名字对不上第一格的状态，拼图命令退出码 2。
- 改动的位置画红色光圈；截图里看不出来的规则，用一两句写进 `freeze.json` 那张图的 `note`。

## freeze.json

`canvas/freeze.json` 是交给调用方的冻结结果，路径都从项目目录起算：

```json
{
  "result": "pass",
  "reason": "",
  "canvas": ["docs/design/tmp/<设计名>/canvas/v<N>.html"],
  "matrix": [
    { "viewport": "desktop 1280x800", "theme": "light", "locale": "zh-CN", "state": "<状态名>", "human": false }
  ],
  "tolerance": { "default": "<默认容差>", "overrides": [{ "cell": "<格>", "value": "<覆盖值>", "why": "<理由>" }] },
  "polish": "<打磨了几版、最高分是哪一版、签的是哪一版和它的分数>",
  "contract": ["<画布上有、项目现在渲染不出来的字段，一条一个>"],
  "interactions": [{ "scene": "<场景>", "figure": "docs/design/tmp/<设计名>/canvas/flows/<文件名>.png", "note": "<截图里看不出来的规则>" }],
  "files": ["docs/design/tmp/<设计名>/intent.md", "docs/design/tmp/<设计名>/canvas"]
}
```

- `result`：整份签了写 `pass`；部分冻结写 `incomplete`，`reason` 写哪几块签了、哪几块回推。
- `canvas`：签字那一版；跑过动效段的，动效 preview 与帧证据的路径接在后面。
- `matrix`：一格一项。设计给减弱动效单独定了样式的格加 `"reducedMotion": true`；要人看的格 `human` 写 `true`。
- `tolerance`：沿用 `dyna ui measure --help` 的「默认容差」；没有按格覆盖的，`overrides` 写空数组。
- `contract`：一条都没有写空数组。
- `files`：冻结写了、要留下的文件和目录，不列 `page/` 与 `taste/`；若冻结清点「已排除」时人点头写了个人品味文件（`TASTE.md`），把它的路径也记进 `files`。

## 停下，输出

写完 `freeze.json` 就停下输出：「要看哪里」列交互图的路径；画布里碰到的、需求里没写入口的新页面，列进「要人判的取舍」。不提交，不改需求文件。

## 部分冻结

人说「这几块可以冻结了，那几块回去重新发散」时：

1. 把签过字的状态记进冻结记录，签字节注明「第一段 · 已签」和人的原话；矩阵截图照落；到此为止的版本与分数、人的决定搬进记录。
2. 写 `freeze.json`：`result` 写 `incomplete`，其余字段只写签了的那几块。
3. 回推的那几块记进冻结记录的签字节（回阶段一的 note）。`intent.md`（回推那几块的条目照旧留着，第二轮 grill 会改写它）与 `tmp/<设计名>/canvas/work/` **保留**。
4. 停下输出，后续回阶段一重开那几块时照「部分冻结后重开」接上。

## 部分冻结后重开

这份设计已经冻结过一部分时，签过字的部分原样不动。回阶段一重开的那几块，原型**只含这几块**（意图文件里它们的条目是重开的依据）：只把这几块接进已冻结的画布——复制出这几块的标记与样式，换掉或补进画布里对应的位置，其余一字不动。

接完做一次回归：已签字的状态在相同 viewport 下，截图与接之前一致；结果记进这一轮的 `notes.md`。
