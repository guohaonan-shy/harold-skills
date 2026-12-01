# refine 的画布

refine 的画布是这份 spec 定稿用的高保真设计：意图文件里写定的那一版，做到能让人签字冻结，下游 `idea-loop:implement` 拿它当真值比对。阶段一的原型和阶段二的打磨是同一个版本序列。

## 项目目录

设计的文件都在 `<项目目录>/docs/design/tmp/<spec-slug>/`。项目目录照 `idea-loop:wiki-conventions` 的「项目目录」拿（子代理读调用方给的，没给就停下，说缺项目目录）。

## 放在哪

一份 spec 一个目录。打磨时只在本地；冻结时删掉没签字的版本和 `work/`，其余 `commit` 到 home（[freeze.md](freeze.md)）：

```
<spec-slug>/
├── intent.md                  意图文件（格式见 intent-file.md）；冻结后随画布提交
├── page/                      给人看的那一页的目录，每轮整个换掉（artifact-page.md），不提交
└── canvas/
    ├── v1.html, v2.html, …        静态画布的各个版本，阶段一的原型也在里面
    ├── motion-v1.html, …          动效画布的各个版本（开了动效才有）
    ├── assets/                    画布引用的素材、矩阵截图、动效定格帧；assets/refs/ 放参考图
    ├── work/                      打磨过程：scores.json、adapt-scores.json、run.txt、seen.txt、questions.json、page-url.txt、每轮一个 round-<N>/
    ├── <spec-slug>-design.md      冻结记录（签字后才有）
    └── flows/                     写回 spec 的交互图（签字后才有）
```

lint hook 只认 `canvas/` 下直接放着的 HTML，所以画布不放进子目录。

## 版本

- 起手那一版是 `v1.html`。之后每一次改动，都从某一版复制出下一版 `v<N+1>.html` 再改，旧版不动：一般从最新一版复制；人说「从 v<k> 重来」就从 `v<k>.html` 复制。
- 最新一版（版号最大的）就是当前的画布：预览、截图、评委看的、页面最上面放的都是它。
- 一轮对应一个版本：`work/round-<N>/` 里放的是 `v<N>.html` 这一轮的东西（`notes.md`、`shots/`；阶段二再加评委的文件，见 [phase-two.md](phase-two.md)）。
- 签字签的是某一版，冻结记录和 spec 里的画布指针都写那一版的路径。
- 动效画布从签过字的静态版本复制出 `motion-v1.html`，往后同样递增。

## 三条约定

下游实现开两个标签页，一边是冻结的画布，一边是实现，逐格比对。画布照 `idea-loop:ui-measure` 的「三条环境约定」写：块与关键元素带 `data-anchor`，字体走目标项目自己的加载方式，每个状态用 `?state=<名字>` 打开。锚点名和状态名是契约，换版本、调构图都不改；状态名进验收矩阵和冻结摘要，设计档案的状态文件和交互图的每一格也用同一个名字。

## 预览

编排者在 `canvas/` 起一个静态服务器，`http://127.0.0.1:<port>/v<N>.html?state=<名字>` 就是某一版的某个状态。截图和测量都走它；这个地址只给 designer 和评委的截图用，不给人。
