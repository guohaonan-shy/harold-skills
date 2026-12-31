# 参考板绘制与自检

设计会话自己动手画内嵌 Prototype、组装或修改轻量 Figma 参考板（`canvas/v<N>.html`）之前读这份。

画成什么样读 [design/design-law.md](design/design-law.md)，跟这份一起在动手前读完。其余几份原则用到才读：

| 什么时候 | 读哪份 |
|---|---|
| 每一版交出之前 | [design/slop.md](design/slop.md)：静态一节；这一版有动效再加动效一节 |
| 界面有文案要写 | [design/copy.md](design/copy.md) |
| 画营销页 | [design/landing.md](design/landing.md) |
| 做动效 | [design/motion.md](design/motion.md) |

## 守则与真值

- **意图文件是唯一真值**：`<项目目录>/docs/design/tmp/<设计名>/intent.md`（格式见 [intent-file.md](intent-file.md)）里的意图条目是要做成的样子，「人的决定」是已定的、不许动的。读不出来的是意图文件漏了一句，直接问人确认，不翻参考图猜。
- **照意图文字画，不照参考图画**：参考点只读意图文件里的文字描述，不开参考原图照着画，防抄袭。
- **参考板按块组织**：参考板放在哪、版本怎么递增、一块怎么标、怎么打开，照 [canvas.md](canvas.md)：一块是一个页面在一端的一个状态，交付和查看都按块。
- **浏览器工具**：需要截参考板或线上页面对照时，用会话里现成的无头浏览器工具；调用方给了浏览器做法的，照它的。没有这种工具，那一步标「未完成」并告诉人。
- **边界**：参考板是设计参考，不是实现代码：它的 CSS 留在参考板里。只写设计过程目录（`docs/design/tmp/<设计名>/`），不写 `delta/`，不改需求文件，不提交。

## 动手前先认清

动手之前认清三样：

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

改已上线界面时，在参考板或 Prototype 旁放一块当前线上页面的「现在的样子」跟新设计并排，方便对照。The judge of that
block is fidelity, not improvement:

1. **Read the code first**: the component, its direct parent, shared primitives, exact tokens/classes, data/state
   sources, i18n strings. Build from the code's real styles; never guess hex from a screenshot.
2. **Capture the shipped surface in the right state**: production URL, or the real app on local dev when a state is
   hard to reach; behind auth use the project's QA/test account (its `CLAUDE.md`, or ask). A wrong-state screenshot
   is a wrong baseline.
3. **Preserve shipped warts**: lint findings against legacy styling are redesign backlog, not permission to change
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
reference board.

Any dynamic, animated or media-bearing section also exposes six runtime states: `normal / reduced / offscreen /
failed / loading / settled`. **Reduced** has an equivalent settled state and no required autoplay; **offscreen** work
pauses; **failed** hides broken media while the claim, proof and CTA remain; **loading** reserves dimensions and never pretends success; **settled** is
deterministic, the state a screenshot captures. A static section may mark reduced/offscreen `not-required` but still
needs the image/font failure path.

## 出原型与组装参考板

- **方向探索**：面对「还没定的分叉」或首次方向选择，先用**对话内嵌可交互 Prototype** 对比 2–3 个拉开差距的变种（遵守 `DESIGN.md` 与已有组件），不在参考板堆未定变种。
- **组装 `v1`**：核心方向拍板后，从意图条目组装 `canvas/v1.html`：对齐 `DESIGN.md`（没有就用 plugin 的内置底线，建议调 `design-studio:design-modeling` 的「新建」起草一份），把关键状态画成块并用 `data-flow-to` 灰色箭头和 `data-desc` 灰色文字串起用户路径。画成什么样照 [design/design-law.md](design/design-law.md)。
- **迭代与重来**：迭代多屏参考板优先用 `dyna design canvas list`、`dyna design canvas read`、`dyna design canvas write --out v<N+1>.html` 按块派生新版，旧版不动，未点名的已定块字节原样保留（避免整份读写误伤）；人说「从 v<k> 重来，改 X」时，以 `v<k>.html` 为底用同一组命令派生下一版，只做人点名的改动。
- **明暗和整体色调**：照 [intent-file.md](intent-file.md) 的「明暗和整体色调」；想出相反的，先摆进对话里「这一轮要人定的」问人，人答了才出。
- **动效**：人点到哪处就做哪处，照 [design/motion.md](design/motion.md)，先在内嵌 Prototype（或 `/design-studio:polish-details`）调定，再按需合进 `motion-v1.html`。

完成条件：每条意图条目在参考板或拍板 Prototype 里都找得到，关键状态与用户路径连贯。

## 交付前自检

每一版出完后、给人看之前过一遍，改在这一版里：

- **对应逐条核对**：每处改动都对得上一条意图条目或人的原话，不顺手改人没提的已定块。
- **哪里可以没有**：多余的容器、能删的装饰、图能说清还留着的标签、可有可无的入场动作。
- **AI tells**：对着 [design/slop.md](design/slop.md) 逐条过（有动效加动效一节），再过 [design/design-law.md](design/design-law.md) 的「Close-out」。
- **渲染期自检**：必跑 `dyna design canvas inspect` 产出 1:1 渲染图（参考板与单文件 Prototype 通用），错误级诊断清零，提示级结合 PNG 核对。
- **红线与可访问性**：lint hook 报的 P0 清零；对照 [design/design-law.md](design/design-law.md) 的「Floors」核对对比度与基础可访问性。

自检改的地方在交给人看时附一句「自检说明」（`状态 · 改了什么 · 为什么改`），由人定留还是撤。
