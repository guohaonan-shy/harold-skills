# 设计的画布

设计的画布是定稿用的高保真设计：意图文件里写定的那一版，做到能让人签字冻结，下游的实现拿它当真值比对。阶段一的原型和阶段二的打磨是同一个版本序列。画布是一张可缩放的无限画布：一块是一个页面在一端的一个状态，各端、各状态摊在同一张上。

## 项目目录

设计的文件都在 `<项目目录>/docs/design/tmp/<设计名>/`。项目目录由调用方给，没给就是当前仓库的根。

## 放在哪

一次设计一个目录。打磨时只在本地；冻结时删掉没签字的版本和 `work/`，其余由调用方提交（[freeze.md](freeze.md)）：

```
<设计名>/
├── intent.md                  意图文件（格式见 intent-file.md）；冻结后随画布提交
└── canvas/
    ├── canvas.js、annotate.js、flow.js、LICENSE  画布脚本与许可，`dyna design canvas init` 写入（`canvas.js`/`annotate.js` 为上游原件，`flow.js` 渲染灰色 Flow 箭头与 Frame 灰字描述），各版共用，不改
    ├── v1.html, v2.html, …        静态画布的各个版本，阶段一的原型也在里面
    ├── motion-v1.html, …          动效画布的各个版本（开了动效才有）
    ├── assets/                    各块共用的 CSS、画布引用的素材、矩阵截图、动效定格帧；assets/refs/ 放参考图
    ├── work/                      打磨过程：scores.json、adapt-scores.json、run.txt、每轮一个 round-<N>/
    ├── <设计名>-design.md      冻结记录（签字后才有）
    ├── freeze.json                冻结结果（签字后才有）
    └── flows/                     交互图（签字后才有）
```

lint hook 只认 `canvas/` 下直接放着的 HTML，所以画布不放进子目录。

## 版本

- 起手那一版是 `dyna design canvas init` 建的 `v1.html`（带一块示例，换成第一块设计稿）。之后每一次改动，都从某一版复制出下一版 `v<N+1>.html` 再改，旧版不动：一般从最新一版复制；人说「从 v<k> 重来」就从 `v<k>.html` 复制。
- 最新一版（版号最大的）就是当前的画布：截图、评委看的、停下时给人看的都是它。
- 一轮对应一个版本：`work/round-<N>/` 里放的是 `v<N>.html` 这一轮的东西（`notes.md`、`shots/`；阶段二再加评委的文件，见 [phase-two.md](phase-two.md)）。
- 签字签的是某一版，冻结记录和 `freeze.json` 的画布指针都写那一版的路径。
- 动效画布从签过字的静态版本复制出 `motion-v1.html`，往后同样递增。

## 一块一张设计稿

一块一个 `<template>`，写在 `<body>` 里：

```html
<template id="login-error--mobile" data-name="登录页 · 手机 390 · 出错"
          data-page="login" data-device="mobile" data-state="login-error"
          data-w="390" data-h="844">
  <link rel="stylesheet" href="assets/login.css">
  <main data-anchor="login-form">…</main>
</template>
```

- `id`：块 id，整张画布里不重复。`data-name`：画布上显示、点一下复制的那行字，用人的语言写全页面、端（含宽度）、状态。
- `data-page` 页面；`data-device` 只有 `desktop`、`tablet`、`mobile`；`data-state` 状态名；`data-w` 这一端的视口宽，`data-h` 视口高。
- `data-desc`（可选）：该 Frame 下方显示的**灰色文字描述**，说明这个状态解决什么意图或关键行为；`?solo=` 单块截图时自动隐藏。
- `data-flow-to`（可选）：按 Flow 用**灰色箭头**串起后续 Frame（格式 `目标块id:触发词`，多条用分号 `;` 隔开），拖块与缩放时实时跟随；`?solo=` 单块截图时自动隐藏。
- 同一个状态在几端各画一块：状态名相同、`id` 不同。深色、另一种语言也各画一块，状态名、宽度都相同，矩阵那一格写块 id 点名。
- 三个 `data-page`、`data-device`、`data-state` 都不写的块不是设计稿（色卡、变种说明），不进比对。

块装在 Shadow DOM 里，按块的宽度排版，浏览器窗口多宽都不影响它：所以块里的样式只看块自己，看窗口的写法和漏标由 lint 当场拦，照它的说明改。共用的样式写成 `assets/` 下的 CSS，各块用 `<link>` 引；颜色变量写在页面 `:root`，传得进块里；字体在页面 `<head>` 加载，写在块里不生效。固定在窗口底的条用绝对定位画在块底，块高写成矩阵那一格的视口高。

## 三条约定

下游实现开两个标签页，一边是冻结的画布，一边是实现，逐格比对。画布照 `dyna ui measure --help` 的「三条环境约定」写：块与关键元素带 `data-anchor`，字体走目标项目自己的加载方式，每个状态是上面那样标好的一块。锚点名和状态名是契约，换版本、调构图都不改；状态名进验收矩阵和 `freeze.json`，设计档案的状态文件和交互图的每一格也用同一个名字。矩阵只写状态名和视口，哪一块由命令按标注找。

## 打开

画布用 `file://` 地址直接打开，不起服务器：`file://<…>/canvas/v<N>.html` 是整张画布，后面加 `?solo=<块 id>` 是单独一块、照它的宽度，截图和测量都用这一种。给人看全局和 1:1 实效时，在浏览器窗口打开或刷新最新一版正式画布；**浏览器窗口只保留这一个正式画布标签页，不再另开临时对比标签页**（局部细节与多方案对比改用对话内嵌可交互 Prototype）。打不开就给完整路径。

## 旧画布

画布目录里有 `v<N>.html`、没有 `canvas.js` 的是旧画布（早先开始的设计）：照旧画下去，不改成新画布，`dyna design canvas init` 对它退出 1、一个文件都不写。旧画布一个文件放所有状态，`?state=<名字>` 切到一个状态；打开同样用 `file://`，给人看就逐个状态给 `file://<…>/v<N>.html?state=<名字>`。冻结、比对照旧，命令自己认得。
