# 画布绘制与自检

设计会话自己动手画画布、改画布、做签字前检查之前读这份。交付物是画布的下一个版本（`canvas/v<N>.html`）以及落在 `canvas/work/round-<N>/` 的截图与流水账。

画成什么样读 [design/design-law.md](design/design-law.md)，跟这份一起在动手前读完。其余几份原则用到才读：

| 什么时候 | 读哪份 |
|---|---|
| 每一版交出之前 | [design/slop.md](design/slop.md)：静态一节；这一版有动效再加动效一节 |
| 签字前检查 | [design/critique.md](design/critique.md) |
| 界面有文案要写 | [design/copy.md](design/copy.md) |
| 画营销页 | [design/landing.md](design/landing.md) |
| 做动效 | [design/motion.md](design/motion.md) |
| 查无障碍 | [design/accessibility-baseline.md](design/accessibility-baseline.md) |
| 拿不准怎么排 | [design/laws-of-ux.md](design/laws-of-ux.md) |

## 守则与真值

- **意图文件是唯一真值**：`<项目目录>/docs/design/tmp/<设计名>/intent.md`（格式见 [intent-file.md](intent-file.md)）里的意图条目是要做成的样子，「人的决定」是已定的、不许动的。读不出来的是意图文件漏了一句，直接问人确认，不翻参考图猜。
- **照意图文字画，不照参考图画**：参考点只读意图文件里的文字描述，不开参考原图照着画，防抄袭。
- **画布按块组织**：画布放在哪、版本怎么递增、一块怎么标、三条约定、怎么打开和截图，照 [canvas.md](canvas.md)：一块是一个页面在一端的一个状态，交付和截图都按块。
- **浏览器工具**：开浏览器用会话里现成的无头浏览器工具；调用方给了浏览器做法、锁目录的，照它的。没有这种工具，那一步标「未完成」并告诉人。
- **边界**：画布是设计，不是实现：它的 CSS 留在画布里。只写画布目录（`docs/design/tmp/<设计名>/canvas/`），不写 `delta/`，不改需求文件，不提交。

## 动手前先认清

出 `v1` 之前（回阶段一只改一块时也一样）认清三样，结论写进这一版的 `notes.md`。

### 改的是整页、区块还是零件

The route is the **highest altitude changed by the work**, not the filename or noun in the prompt:

| Route | Use when… |
|---|---|
| **Surface** (整页) | Route/page IA, user journey, module order, dominant reading path, or responsive composition changes |
| **Module** (区块) | One bounded section's internal grouping, hierarchy, density, or local responsive composition changes while page IA, module order, the dominant reading path and the journey stay stable |
| **Component** (零件) | All hold: one bounded subtree changes; parent module order and page IA stay stable; the journey stays stable; no new cross-page flow; the uncertainty is signal priority, treatment, or state presentation |

- **Crossing altitude**: a change whose effect reaches outside its own DOM subtree (a sibling's rendered size or
  position, the parent's scroll or grouping, module order, which module leads the page, a page-level state or flow,
  the mobile IA, the journey) has crossed altitude: route from the higher one, even when a local CSS/JS patch could
  make the symptom go away. Downward: a module change with no spatial composition change inside it is a Component.
- **Descending**: a higher route goes into lower altitudes only where they carry a decision. Inventory modules as
  **unchanged** (preserve or stub, never redesign for completeness), **changed composition**, or **new**; a changed
  module's children are an **existing primitive** (reuse exactly), a **deterministic composition** (already governed
  by `DESIGN.md` or siblings; build once), **decision-bearing** (several legitimate treatments) or **conditional**
  (external state changes it). Only the last two get the component-altitude work of design-law's "Hierarchy".
- **Build in the parent context**, never as a flattering isolated tile; reuse the project's UI primitives and
  shipped siblings before inventing chrome; third-party libraries are parts, not skin, translated into the project's
  tokens.

### 改已上线的先照原样复刻

改已上线界面时，画布上放一块当前线上页面的「现在的样子」跟新设计并排，方便对照；冻结时删掉这一块。The judge of that
block is fidelity, not improvement:

1. **Read the code first**: the component, its direct parent, shared primitives, exact tokens/classes, data/state
   sources, i18n strings. Build from the code's real styles; never guess hex from a screenshot.
2. **Capture the shipped surface in the right state**: production URL, or the real app on local dev when a state is
   hard to reach; behind auth use the project's QA/test account (its `CLAUDE.md`, or ask). A wrong-state screenshot
   is a wrong baseline. Capture the exact scope inside enough parent context to judge width, weight and competition,
   at the primary viewport, into the canvas folder's `assets/`; record URL, viewport and selector in the block.
3. **Diff until no major differences**: capture the replica at the same size, compare side by side (spacing, color,
   type, weight, radius, layout), and for a falsifiable number run a pixel diff
   (`npx -y pixelmatch-cli prod.png replica.png diff.png 0.1`). Sub-pixel noise is fine; structural, color and
   spacing deltas are not.
4. **Preserve shipped warts**: lint findings against legacy styling are redesign backlog, not permission to change
   the baseline. The new version evolves this block, so new and old can always be diffed.

Brand-new work has nothing to replicate: build an honest context frame from the real app shell, parent, siblings
and tokens, never a generic product frame.

### 各状态先列全

Ask whether product or container conditions change the UI's **visibility, content, available action, fallback, or
visual priority**. If so, list the states before drawing one "default" that silently ignores the rest:

1. Name each state dimension and trace its real source in code/data (business eligibility such as plan, role or
   permission; data lifecycle: loading, success, empty, stale, recoverable error, terminal error; container context:
   expanded/collapsed, desktop/drawer, standard/short height). Do not invent product states from UI convention.
2. Mark reachable and impossible combinations (impossible ones removed with evidence); do not build the blind
   Cartesian product.
3. Record render / content / action / recovery behavior for every reachable combination.
4. Collapse behaviorally identical cells into **visual equivalence classes**, keeping their source conditions
   separate for tests.
5. Keep local hover/focus/pressed/selected/disabled states in a separate interaction strip unless they change the
   business contract.

Page-level maps decide which modules exist, module-level maps which child groups exist, component matrices bounded
behavior; do not cross-product the three levels. Every reachable, behaviorally distinct cell is a block on the
canvas and becomes an implementation test.

Any dynamic, animated or media-bearing section also exposes six runtime states: `normal / reduced / offscreen /
failed / loading / settled`. **Reduced** has an equivalent settled state and no required autoplay; **offscreen** work
pauses; **failed** hides broken media while the claim, proof and CTA remain; **loading** reserves dimensions and
never pretends success (timing bands: [laws-of-ux.md](design/laws-of-ux.md), Doherty Threshold); **settled** is
deterministic, the state a screenshot captures. A static section may mark reduced/offscreen `not-required` but still
needs the image/font failure path.

## 出原型

- **没有 `v1`**：从意图条目出 `v1`：对齐 `DESIGN.md`（没有就用 plugin 的内置底线，说明里写一句，建议调 `design-studio:design-modeling` 的「新建」起草一份）、主端视口下验收矩阵里每个状态画一块、补上三条约定。画成什么样照 [design/design-law.md](design/design-law.md)。
- **之后的原型**：从最新一版复制出下一版 `v<N+1>.html`，旧版不动，只改这一轮变了的意图条目；「人的决定」里已有的不动。
- **明暗和整体色调**：照 [intent-file.md](intent-file.md) 的「明暗和整体色调」出原型；想出相反的，先摆进对话里「这一轮要人定的」问人，人答了才出。
- **「还没定的分叉」有条目**：同一版里上下并排出 2–3 个变种，每个变种标分叉里的名字，不加切换条；人选了就收回一版。
- **已经冻结过一部分**：照 [freeze.md](freeze.md) 的「部分冻结后重开」。
- **画布已有版本、还没签字**：会话中断后恢复，从最新一版、最新一轮的 `notes.md` 和意图文件接着做。

完成条件：每条意图条目在画布里都找得到，主端视口下的每个状态都有一块、单独打开截过图。

## 按意见改与重来

- **按评委意见改**：拿到 `critic.json` 后，`craft` 和 `pattern` 意见按顺序做，每条意见做了就在 `notes.md` 记它对应哪处改动。`direction` 意见不自己改（方向由人定）。
- **冲突处理**：意见跟意图条目、「人的决定」或设计法（[design/design-law.md](design/design-law.md)，听谁的照它的「Whose word wins」）冲突时，不自行取舍：阶段二只提一轮的不照做、不停，连续两轮冲突时停下写成决定题问人（见 [phase-two.md](phase-two.md)）；两条意见互相打架也停下问人。
- **意见之外不乱改**：看到别处想改，停下时问人，不顺手改掉。
- **重来**：人说「从 v<k> 重来，改 X」时，以 `v<k>` 为底从 `v<k>.html` 复制出下一个版号再改，旧版不动；只做人点名的改动，意图文件的其余条目照旧守着。
- **动效**：人点到哪处就做哪处，照 [design/motion.md](design/motion.md)，从签过字的静态版本起 `motion-v1.html`，每处动效一块；每块配几张定格帧（t = 0 / 中 / 末）放进 `shots/`。

完成条件：每处改动都对得上一条意图条目、一条评委意见或人的原话，单独打开截过图并记入 `notes.md`。

## 交付前自检

每一版出完后、送评委或给人看之前过一遍，改在这一版里，不留给下一轮：

- **对应逐条核对**：这一版的每处改动都对得上一条意图条目或评委意见，本轮要处理的每条意见都有对应改动（或因冲突跳过）。对不上的改动，要么补上对应，要么撤掉。
- **哪里可以没有**：多余的容器、能删的装饰、图能说清还留着的标签、可有可无的入场动作。
- **AI tells**：对着 [design/slop.md](design/slop.md) 逐条过（有动效加动效一节），再过 [design/design-law.md](design/design-law.md) 的「Close-out」。

自检改的地方不算「对应」里的改动：记在 `notes.md` 的「自检说明」里（同一状态加 `data-anchor` 锚点写一条：`状态 · 锚点 · 改了什么 · 为什么改`），停下时列进「变了什么」旁边，由人定留还是撤。

## 落盘

每一版的截图和流水账放进 `canvas/work/round-<N>/`（`<N>` 是这一版的版本号）：

- `shots/`：这一版每一块单独打开截的图（按块命名）；
- `notes.md`：这一版从哪版改来、每处改动对上哪条意图条目或评委意见（「对应」）、自检说明、用上的人的原话（素材单也写在这里）。

画布和 `notes.md` 每版落盘，会话中断后靠它们和 `intent.md` 接着做。

## 签字前检查

人说主端静态定了之后做（阶段三适配后只看其余视口，主端不重跑），没过的改掉再让人签：

- lint hook 报的 P0 清零；
- [design/critique.md](design/critique.md) 的 Nielsen 十条、认知负荷与五人格三项（排版阈值与渲染完整性一并量）；
- 对比度与 a11y 按 [design/accessibility-baseline.md](design/accessibility-baseline.md) 从真 DOM 的 computed style 读；
- [design/critique.md](design/critique.md) 的「DESIGN.md drift check」；
- 验收矩阵里主端那几格看过（适配后看其余视口那几格），三条约定都在；
- 画布里总结出的、可能成为设计法的规律写成候选（写进冻结记录的「设计法候选」，注明挂在哪个档案对象上，没有写「无」；改 `DESIGN.md` 只走候选）。

完成条件：上述六项全过，向人汇报矩阵覆盖、意图条目与「人的决定」的处置、偏离 `DESIGN.md` 的地方。
