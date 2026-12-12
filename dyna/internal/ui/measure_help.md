## 三条环境约定

两个标签页比的必须是同一个东西。写画布的一方执行这三条，实现侧原样保持。这三条只给 UI 实现环；设计档案的拍图不用，拍法见设计档案自己的「拍档案截图」。

1. **锚点**：画布里的块和关键元素带稳定的 `data-anchor` 属性。移植到项目框架时原样保留（跟 test id 同理），两个 DOM 靠它对齐。锚点丢了，报的是最高严重度的缺失，不是「差一点」。
2. **渲染环境一致**：画布的字体走目标项目自己的加载方式（自托管文件或项目已有链路），不走公共 CDN；两个标签页同 viewport、同 DPR、同色彩模式；截图前等 `document.fonts.ready`，并关闭动画与过渡。
3. **状态格靠 URL，且只在开发构建里存在**：冻结摘要的矩阵每格记状态名，命令按名拼 URL。新画布（页面里有 `canvas.js` 的接口和 `<template data-name>` 块）一块是一个状态在一端的设计稿：命令找 `data-state` 等于这一格 `state`、`data-w` 等于这一格视口宽的那一块，用 `?solo=<块 id>` 单独打开，锚点和停动画的样式都穿进块的 Shadow DOM。旧画布每个状态是一帧，用 `?state=<名字>` 切。实现侧由项目里一条只在开发构建里注册的路由（下文叫状态路由）提供同名状态，同样用 `?state=<名字>`。状态路由覆盖不了的格标「人看」，不算绿。

## 默认容差

工单可以按格覆盖，覆盖要在工单里写明理由。

| 属性类别 | 判据 |
|---|---|
| 位置类（锚点盒子的 top / left / width / height，加 padding） | ±1px |
| token 类（颜色、字号、行高、字重、字距、圆角、边框、阴影、透明度） | 精确匹配 |
| 像素层每格差异 | ≤ 1% |
| 抗锯齿 | 感知色距 0.1（YIQ 归一化，与 pixelmatch 同源）：两个像素在光栅化意义上算同一个颜色。同位置不相近的像素，再看另一张图在它周围 1 个物理像素（3×3 邻域）的逐通道颜色范围，双向都落在对方范围里才算同一个，所以挪不到一个像素的字不报红，挪 2px 照样红。它跟位置容差是两回事，各管各的 |

margin 和 gap 不比：`margin-top`、`space-y`、`gap` 排出同一个位置，只看盒子落在哪。没有锚点的子元素排偏了，由像素层兜底。

颜色差一个色阶是一条发现，不是舍入误差：它意味着用错了 token。比颜色前两边都先换算成 8 位 sRGB（每通道 0–255 的整数）加透明度，再精确比：画布写 `#3b82f6`、实现写 `oklch(…)`，换算后相同就是同一个色。发现里同时给两边的原写法和换算值。认得 `rgb()`/`rgba()`、`oklch()`、`oklab()`、`color(srgb …)`；sRGB 色域外的按通道截到 0–255；阴影、边框这类复合值里嵌着的颜色同样换算；认不得的写法按原字符串比。

## 矩阵怎么写

矩阵是一份 JSON，喂给测量命令。`canvas` 指画布的本地 URL，`local` 指项目开发服务器上的状态路由：

```json
{
  "canvas": "http://localhost:8000/canvas/settings.html",
  "local": "http://localhost:5173/__design/settings",
  "dpr": 2,
  "tolerance": { "position": 1, "antialias": 0.1, "pixel": 1 },
  "cells": [
    { "name": "desktop/light/default", "viewport": { "width": 1440, "height": 900 }, "colorScheme": "light", "state": "default" },
    { "name": "mobile/dark/empty", "viewport": { "width": 390, "height": 844 }, "colorScheme": "dark", "state": "empty",
      "tolerance": { "pixel": 2 }, "byAnchor": { "chart": { "position": 3 } } },
    { "name": "desktop/light/reduced-motion", "viewport": { "width": 1440, "height": 900 }, "state": "default", "reducedMotion": "reduce" },
    { "name": "desktop/light/live-data", "viewport": { "width": 1440, "height": 900 }, "state": "live", "review": "human" }
  ]
}
```

- 格的 `name` 出现在每条发现的位置字段里，写得让人一眼知道是哪一格。
- `reducedMotion`（可选）：`"reduce"` 或 `"no-preference"`（缺省），两个标签页都按它模拟 `prefers-reduced-motion`，写法照 `colorScheme`。关动画与过渡的冻结样式照加：比的是这种偏好下的静止样式。不写的格跟没有这个字段时一样。
- `review: "human"` 的格命令跳过，单独列出来，不计入绿。
- `"block"`（可选，只对新画布）：块 id。同一状态、同一宽度有几块（深色和浅色、两种语言）时写它点名用哪一块，宽度照样核。`data-page`、`data-device`、`data-state` 三个都不写的块（色卡、说明）不是设计稿，不进比对。
- 比不成的格退出 1，点名哪一格（找不到块的格一次全列出），不算发现，不能当绿：
  - 找不到块：说状态、宽度，和画布里有哪些块；
  - 找到几块：列出块 id，在这一格写 `"block"`；
  - `"block"` 指的块宽度对不上：说两个宽度；
  - 画布这一侧一个锚点都没有：新旧画布都报；`review: "human"` 的格不跑，不受影响。
- 像素层默认看 viewport 那一帧（不是整页）。一格写 `"shotAnchor": "<锚点名>"`，这一格只截这个锚点的区域再比像素：两边按同一个框裁（框是这个锚点在两边范围的并集，再裁到两个页面都有的部分），尺寸一定相同，折叠线以下的锚点也能截。不写就照旧截 viewport。
- `canvas` 和 `local` 只是地址：两边都填画布的某一版（`.../v3.html`），就是两版画布对比，输出还是上面那种发现；要「变了哪些锚点」的清单，用下面的「两版画布对比」。

## 两版画布对比：找出「没声明却变了的地方」

拿这一版画布跟上一版比，只回答「变了哪些锚点」，再按改动集分成声明过的和没声明的。矩阵里 `"mode": "canvas-diff"`，两边写 `before`（上一版）和 `after`（这一版），其余（`cells`、`dpr`、`tolerance`、`byAnchor`）照上面；两版各自认新旧画布，新画布照上面按块单独打开，旧画布拼 `?state=`。没有上一版（第一版 `v1`）不跑这个模式。矩阵照样交给 `dyna ui measure`：

```json
{
  "mode": "canvas-diff",
  "before": "http://127.0.0.1:8000/v2.html",
  "after": "http://127.0.0.1:8000/v3.html",
  "changeSet": [
    { "decision": "2.1", "states": ["default", "empty"], "anchors": ["card", "card-title"] },
    { "decision": "2.3", "states": ["default"], "anchors": ["cta"] }
  ],
  "shotsDir": "shots",
  "cells": [
    { "name": "mobile/light/default", "viewport": { "width": 390, "height": 844 }, "state": "default" },
    { "name": "mobile/light/empty", "viewport": { "width": 390, "height": 844 }, "state": "empty" }
  ]
}
```

**改动集**是 designer 每版交的一份清单，一条对应人上一轮的一条决策：`decision` 是决策编号 `<轮次>.<序号>`，`states` 是动过的状态名，`anchors` 是动过的锚点名。一条可以写多个状态和锚点，同一个锚点可以被几条决策覆盖。状态名和锚点名要跟矩阵、画布里的写得一样。没有 `changeSet` 这个键时不分类，只列变了的锚点。

每个状态、每个锚点：先比计算样式（位置 ±1px，token 精确，规则同上），再按锚点区域截图比像素。**默认只要有一个像素可见地不同就算变了**（两版都是画布，没有渲染环境差）；矩阵的 `tolerance.pixel` 可以放宽。锚点只在一版里有，算 `added` / `removed`。新画布里这一格的块整块只在一版里有：记这一块一条 `added` / `removed`（`block` 是块 id，`anchor` 为空），不附区域截图；改动集按锚点声明，声明不了整块，所以给了改动集时它总在 `undeclared` 里，让人看一眼；两版都没有才报错，退出 1。两版这一格都一个锚点都没有，同样退出 1。

输出（`--json`）：

- `changed`：变了的锚点，每项有 `cell`、`state`、`anchor`、`kind`（`changed` / `added` / `removed`）、`changes`（`property`、`before`、`after`、`delta`）、`pixelPercent`，和 `shots.before` / `shots.after`：两版区域截图的文件路径（存在矩阵旁的 `shotsDir`，默认 `ui-measure-shots/`）。什么时候有、什么时候没有：只有两版里这个锚点都没有面积（两边都隐藏）时才没有 `shots`，别的变了的锚点都有。两版页面长短不同时照样有：新版在旧版页尾以下新加的一块（哪怕整块都在旧版页尾之外），两张图按同一个区域截，旧版那张是该处的空白（旧版页面补到够长，底色是旧版自己的页面底色），不会缺图，也不会只剩页尾内的一条细线。
- 给了改动集，另外有：`undeclared`（没声明却变了的，排在给人的报告最前面）、`declared`（每项多一个 `decisions`）、`declaredUnchanged`（改动集声明了、却没变：`decision`、`state`、`anchor`）、`unchecked`（改动集声明的状态，矩阵里没有这一格，没比，不算没变）。

退出码：`0` 两版没有变化，或有改动集且变的都声明过；`2` 其余（有改动集时有没声明的；没改动集时有任何变化）。`declaredUnchanged` 只列出来，不改退出码。

跟别的矩阵一样，canvas-diff 矩阵可以和普通矩阵一起交给同一条命令，共用一个浏览器、各占一个上下文。多份时 `--json` 的 `matrices` 里，它那一项是 `{ "matrix": <路径>, "mode": "canvas-diff", … }`，字段同上；两版对比不判瓶颈，不记上一轮。
