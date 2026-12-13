---
name: og
description: 文章的 OG 分享卡：做 OG、分享卡、重做 OG。终稿要出图，或文章的标题、论点变了要重出图时用；列表封面用兄弟 skill cover。
---

OG 分享卡是文章被分享、被链接预览时露出的那张图，自带品牌：logo、大标题、一行副标题。交付一张 1200×630 的 PNG，加上交回的版式、默认项和 `md5`。版式默认是插件自带的 HTML 模板，项目在 `SEO.md`「配图」写了「OG 版式目录」就用项目自己的；颜色、字体、logo 来自项目的 `DESIGN.md`；项目没配就用中性默认。

项目目录经 `dyna seo workspace show` 取得。

## 1. 读项目的取值

- 图片目录、OG 字段、DESIGN.md 路径、版式目录：`dyna seo parse <项目目录>/SEO.md`，取输出的 `images`（`dir`、`ogField`、`designMd`、`ogAssets`）。没有 `SEO.md`、没有「配图」节、键是 `无`，都读成空。
- 找 DESIGN.md：`images.designMd` 指定的路径，没指定就是 `DESIGN.md`；先相对项目目录找，没有再相对代码仓库根找。两边都有，用项目目录那份，交回写一句；项目目录里有几份又没指定，人在场就问，托管时当作没有。
- 版式目录：`images.ogAssets` 有值，同样先相对项目目录、再相对代码仓库根找；找到了，第 3、4 步都带 `--assets <这个目录>`。没值，或两处都没有这个目录（交回写一句），用插件自带的版式，不带 `--assets`（第 3、4 步经 `<插件根目录>/libexec/dyna` 启动器自动定位内置版式；未走启动器时显式带 `--assets <插件根目录>/skills/og/assets`）。
- 从 DESIGN.md 取：front matter 的色板和字体 token，按角色对到 params 的 `colors`（`bg` 页面底色、`surface` 表面色、`ink` 正文色、`muted` 次要文字色、`accent` 品牌主色、`accentInk` 主色上的文字色）和 `font.family`（标题字阶的字体）；Components 章的「og-card」组件写了什么就用什么：版式名、`titleSize`、logo 文件路径。它没写的，退回默认。
- `images.dir`、`images.ogField` 没写：人在场就问；托管时看同站已有文章里图片引用的目录、frontmatter 里放分享图的字段（出处写哪篇），找不到就把 PNG 放进 `/tmp/og/`、不动 frontmatter，交回里写明。

完成条件：`colors`、`font`、`logo`、`layout` 各有来源：DESIGN.md、或默认；版式目录是项目的还是插件自带的，定了。

## 2. 定卡上的字

| 字段 | 取法 |
|---|---|
| `title` | 调用方给的标题；没给就取文章 title。放不下时（第 4 步报 overflow）改成论点的一句话版 |
| `kicker` | 文章的类别或类型，一个短标签；没有就省 |
| `sub` | 文章 description 或摘要的一两行；没有就省 |
| `brand` | 没有 logo 时显示的名字：DESIGN.md 的 `name`，没有就取站点名 |
| `site` | `SEO.md`「站点」的域名；没有就省 |

站点有几种语言就每个语言版本各出一张，标题用各自的语言，文件名 `<slug>-og.<语言代码>.png`；只有一种语言用 `<slug>-og.png`。

完成条件：每张卡的字写出来了，来源是调用方、文章或 `SEO.md`。

## 3. 选版式

`<插件根目录>/libexec/dyna seo og layouts` 列出版式（有项目的版式目录就带 `--assets <目录>`），未走启动器且用内置版式时带 `--assets <插件根目录>/skills/og/assets`。「og-card」出图配方指定了版式就用它；没指定用 `poster`，项目的版式目录里没有 `poster` 就用列出的第一个。插件自带三种的区别和什么文章用哪种看 [`references/layouts.md`](references/layouts.md)。

完成条件：版式名在 `layouts` 的输出里。

## 4. 渲染

把第 1、2 步取到的值写成 params.json（放临时目录，不进仓库）：

```json
{ "layout": "poster", "title": "…", "kicker": "…", "sub": "…", "brand": "…", "site": "…",
  "logo": "path/to/logo.png", "colors": { "accent": "#…" }, "font": { "family": "…" } }
```

字段全集见 `dyna seo og render --help`。渲染：

```
<插件根目录>/libexec/dyna seo og render <params.json> <调用方给的输出目录，或图片目录，或 /tmp/og>/<文件名>.png [--assets <版式目录>]
```

用项目的版式目录时带 `--assets`，不然经启动器渲出来的是插件自带的版式（未走启动器时显式带 `--assets <插件根目录>/skills/og/assets`）。

| 退出码 | 意思 | 怎么办 |
|---|---|---|
| 0 | 写出了，输出里 `fit` 是 `ok`，`defaults` 列出落回默认的项 | 往下走 |
| 2 | params 不合法 | 照 stderr 改 |
| 4 | 文字缩到最小字号还放不下，输出的 `overflow` 说是哪一块 | 缩短那段字，或换一个版式；PNG 已写出但不能用 |
| 1 | 没有可用的浏览器 | 命令已写出 HTML：使用当前运行环境的无头浏览器打开 HTML，等 `<html>` 的 `data-fit` 变成 `ok`，截 1200×630 |

完成条件：退出码 0（或 1 的退路里 `data-fit` 是 `ok`），PNG 在输出目录或图片目录里。

## 5. 看图

用 Read 看这张 PNG：字没有压到图形、logo 看得清、颜色是项目的。再对一眼同项目已有的 OG 图：两张并排像一组。

完成条件：说得出这张图看了什么、哪里对。

## 6. 写进文章，防缓存

- 调用方给了输出目录的，不写 frontmatter，只交回图的路径和 `md5`。
- 否则 `images.ogField` 的值写成图片的站点路径，形态照同一字段在已有文章里的写法；多语言版本各写各的。
- 重渲同一个文件名后，预览服务在跑就 `dyna seo og md5 <png> --url <预览里这张图的地址>`：退出码 3 是服务器还给旧图，重启预览或换文件名；没有预览只记下 `md5`。

交回写：版式（项目的版式目录，或插件自带的）、哪些取值来自项目、哪些用了默认（`defaults`），默认的写一句「项目没配出图配方，用的默认」，DESIGN.md 两处都有时用了哪份，图的路径和 `md5`。

用了默认，调用方把这句写进交回的 `verified`（随审稿材料交付，让审稿人看到用了默认）：`分享卡出图配方 | 默认出图配方 | 项目没配出图配方，用的默认`。

完成条件：OG 字段写好；交回里有版式、默认项和 `md5`。

改模板或新增版式，读 [`references/templates.md`](references/templates.md)。
