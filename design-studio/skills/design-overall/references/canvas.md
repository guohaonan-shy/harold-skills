# 轻量 Figma 参考板（无限缩放画布）

重档与多屏需求使用的无限缩放画布，定位为**轻量 Figma 参考板**：供人体验多屏整体用户路径与交互，并供实现者参考组件、页面与状态边界；不充当像素级冻结真值，不做逐格像素比对。

## 项目目录

设计的过程文件都在 `<项目目录>/docs/design/tmp/<设计名>/`。项目目录由调用方给，没给就是当前仓库的根。

## 放在哪

一次设计一个目录：

```
<设计名>/
├── intent.md                  意图文件（格式见 intent-file.md）
├── prototype/                 单屏或组件拍板后的内嵌 Prototype HTML 快照（可选）
└── canvas/
    ├── canvas.js、annotate.js、flow.js、LICENSE  画布脚本与许可，`dyna design canvas init` 写入（`flow.js` 渲染灰色 Flow 箭头与 Frame 灰字描述），各版共用，不改
    ├── v1.html, v2.html, …        参考板版本
    ├── motion-v1.html, …          动效参考板版本（开了动效才有）
    ├── assets/                    各块共用的 CSS、引用的素材；assets/refs/ 放参考图
    └── flows/                     静态用户路径图（可选，按需用 `dyna design flow compose` 生成）
```

lint hook 只认 `canvas/` 下直接放着的 HTML，所以参考板文件不放进子目录。

## 版本

- 起手版是 `dyna design canvas init` 建的 `v1.html`（把示例块换成第一块设计稿）。每次较大改动从上一版复制出 `v<N+1>.html` 再改，旧版不动；人说「从 v<k> 重来」就从 `v<k>.html` 复制。
- 最新一版（版号最大的）就是当前参考板；拍板后，轻量化「设计定稿摘要」里的参考指针指向拍板那一版。
- 动效参考板从拍板静态版复制出 `motion-v1.html`，往后递增。
- 按块读写与自检：`dyna design canvas list` 折叠列块摘要，`read` 按块读取（长内联资源折成短句柄），`write` 按块无损写回（须传 `--out` 才保留旧版派生新版，做法见 [drawing.md](drawing.md)「迭代与重来」），`inspect` 用无头 Chrome 出截图与几何/资源诊断（参数见各子命令 `--help`）。

## 一块一个状态 Frame

一块一个 `<template>`，写在 `<body>` 里：

```html
<template id="login-error--mobile" data-name="登录页 · 手机 390 · 出错"
          data-page="login" data-device="mobile" data-state="login-error"
          data-w="390" data-h="844"
          data-desc="密码错误时行内提示，不清空已填邮箱"
          data-flow-to="login-default--mobile:重新输入">
  <link rel="stylesheet" href="assets/login.css">
  <main>…</main>
</template>
```

- `id`：块 id，整张参考板不重复。`data-name`：画布上显示、点一下复制的那行字，用人的语言写全页面、端（含宽度）、状态。
- `data-page` 页面；`data-device` 取 `desktop`、`tablet`、`mobile`；`data-state` 状态名（与设计档案状态名保持一致）；`data-w`、`data-h` 视口宽高。
- `data-desc`（可选）：该 Frame 下方显示的**灰色文字描述**，说明这个状态解决什么意图或关键行为；`?solo=` 单块查看时自动隐藏。
- `data-flow-to`（可选）：按用户路径用**灰色箭头**串起后续 Frame（格式 `目标块id:触发词`，多条用分号 `;` 隔开），拖块与缩放时实时跟随；`?solo=` 单块查看时自动隐藏。
- 同一个状态在几端各画一块时，状态名相同、`id` 不同。三个 `data-page`、`data-device`、`data-state` 都不写的块是辅助说明块（色卡、变种说明）。

块装在 Shadow DOM 里，按块的宽度排版，浏览器窗口多宽都不影响它：看窗口的写法和漏标由 lint 当场拦，照它的说明改。共用样式写成 `assets/` 下的 CSS，各块用 `<link>` 引；颜色变量写在页面 `:root`，字体在页面 `<head>` 加载。

## 打开

参考板用 `file://` 地址直接打开，不起服务器：`file://<…>/canvas/v<N>.html` 是整张参考板，后面加 `?solo=<块 id>` 是单独一块。给人看多屏路径与全局实效时，在浏览器窗口打开或刷新最新一版参考板；**浏览器窗口只保留这一个正式参考板标签页，不再另开临时对比标签页**（高频方向对比与局部细节改用对话内嵌可交互 Prototype）。打不开就给完整路径。

## 旧画布

画布目录里有 `v<N>.html`、没有 `canvas.js` 的是旧画布（早先开始的设计）：照旧画下去，不改成新画布，`dyna design canvas init` 对它退出 1、一个文件都不写。旧画布一个文件放所有状态，`?state=<名字>` 切到一个状态；打开同样用 `file://`，给人看就逐个状态给 `file://<…>/v<N>.html?state=<名字>`。
