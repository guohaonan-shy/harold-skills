# 改模板、新增版式

版式文件为 `assets/<名字>.html`，`dyna design og layouts` 列出它们（下划线开头的文件是共享部分，不算版式）。每个版式是一个自包含的 1200×630 页面，不硬编码任何项目信息：颜色、字体、logo、文字均通过占位注入。

## 项目自己的版式目录

调用方传入或项目 `DESIGN.md`「代码与资产真值指针」指向的项目版式目录，格式与插件自带 `assets/` 相同：每个版式一个 `<名字>.html`，配套共享的 `_shared.css`、`_shared.js`，占位同下。`dyna design og layouts`、`dyna design og render` 带 `--assets <目录>` 即可使用。版式名不在 `dyna design og` 默认标题字号范围表里的，标题范围默认取 `96:40`，需要调整时在 `params` 里写 `titleSize`。

## 占位

`{{lang}}` `{{fontLink}}` `{{vars}}`（CSS 变量：`--bg --surface --ink --muted --accent --accent-ink --font`，派生的 `--accent-soft --line`）`{{css}}`（`_shared.css`）`{{js}}`（`_shared.js`）`{{title}}` `{{titleFit}}` `{{kicker}}` `{{sub}}` `{{site}}` `{{brandHtml}}` `{{visual}}`（含该占位符的任意版式均可接收 `image` 或 `stat`，均未传时退回同心圆）。模板内不写颜色字面量或品牌字样；需要新颜色时作为 `{{vars}}` 的派生变量。

## 放得下，靠 `data-fit`

每个文字块写 `data-fit="最大:最小"`（像素），或只写单个数字表示不许缩。页面加载后 `_shared.js` 从最大缩到最小直到放进父元素；仍放不下的块记在 `<html data-overflow>`，整页 `data-fit` 为 `ok` 或 `overflow`：

- 每个带 `data-fit` 的块，父元素必须有确定尺寸（定高，或可收缩的 flex 子项加 `min-height:0`）。
- 单行块（`kicker`、`site`）写 `white-space:nowrap; overflow:hidden`，并给 `max-width`。
- 长文字区域不设 `overflow:hidden` 静默裁切，确保页面能准确上报 `overflow`。

## 改完怎么验

- 新增内置版式：放进 `assets/`，并在 `dyna design og` 的默认标题字号范围表补充它的标题范围；`dyna design og` 的测试会按版式名跑长短、中英文标题矩阵。
- 改任何模板：跑 `dyna` 单元测试、`graphic-assets` 文档与无硬编码色值测试，以及项目隔离测试。
- 颗粒用 canvas 像素噪点且固定种子：同输入渲出同字节，`md5` 校验才有效；不换 `feTurbulence`（截图里常不渲染）。
- 渲染必须在浏览器里做：`rsvg-convert`、`magick` 这类命令行光栅化工具不认网页字体和现代 CSS，字形会出错。
