# 那一页审阅页：生成、发出、更新

编排者每次要给人看东西（阶段一每轮、阶段二与阶段三停下）都走这一页。每份 spec 一页，链接不变，每轮由命令从文件生成后重发；人只拿到这一个链接，本地服务器的地址不给人。页面从上到下是：当前设计（最新一版画布，阶段一、二一个画框，阶段三起验收矩阵有几个视口就有几个画框；下面一行版本与分数）→ 这一轮要人定的 → 当前意图（已排除的不显示）。

## 生成

命令把页面连同最新一版及其素材写进页面目录 `<项目目录>/docs/design/tmp/<spec-slug>/page/`（每次整个换掉，只放它生成的东西，不提交）：

阶段一（`--questions`：问题与候选参考）：

```
dyna design report --intent "<…>/intent.md" --canvas "<…>/canvas" --scores "<…>/canvas/work/scores.json" \
  --viewport desktop=1280x800 --title <spec-slug> --out "<…>/page" \
  --questions "<…>/canvas/work/questions.json"
```

阶段二、阶段三停下（`--judge`：评委意见、思路评估、变了什么；与 `--questions` 二选一）：

```
dyna design report --intent "<…>/intent.md" --canvas "<…>/canvas" --scores "<…>/canvas/work/scores.json" \
  --viewport desktop=1280x800 --title <spec-slug> --out "<…>/page" \
  --judge "<…>/canvas/work/round-<N>/critic.json" --thoughts "<…>/canvas/work/round-<N>/thoughts.md" \
  --diff "<…>/canvas/work/round-<N>/canvas-diff.json" --self-check "<…>/canvas/work/round-<N>/self-check.json"
```

- `--viewport` 取 spec 验收矩阵里的视口，一个视口一个参数：阶段一、二只传主端一个 `--viewport`（上面两条命令就是这个写法，例中 `desktop=1280x800` 是主端），阶段三起传全部（例：再加 `--viewport mobile=390x844`）。没有矩阵就不写，页面放一个占满宽度的画框。
- 阶段二的 `--scores` 传 `canvas/work/scores.json`，阶段三的 `--scores` 传 `canvas/work/page-scores.json`（主端与适配两份分数合成的，每一版都有分数，合成办法见 [phase-three.md](phase-three.md)「停下以后」），上面两条命令例的是阶段二的写法。`--scores` 在阶段一可以没有；`--diff`、`--self-check`、`--dissatisfied` 在阶段二才有，缺了页面照出（写没有可比的上一版、不提自检理由、不推荐重开）。
- 退出码 `2` 是输入不对，输出逐条说哪一份、哪一项，补齐了重跑；`1` 是页面目录里有别的东西，换个目录，不删。输出摘要里有分数和要人注意的项，对话里引用它。
- 页面只放保留下来的意图；意图文件里的相对图片路径从 `intent.md` 所在的目录起算。

## 发出和更新

- **第一次**：照 `dyna runtime show 发布审阅页` 的「发布一页」发 `page/` 整个目录（`index.html` 是页面，旁边的画布和素材一起带上）。把返回的链接写进 `canvas/work/page-url.txt`，对话里给人。
- **之后每一轮**：重跑上面的命令，把 `page/` 用同一个链接更新，不新建；链接变了就是错的，核对 `page-url.txt`。
- **每次发出后**：把页面最上面那一版的版本号写进 `canvas/work/seen.txt`（阶段二停下时「从你上次看的那版到现在变了什么」靠它）。
- **发不了页面**：把 `page/index.html` 的完整路径告诉人，请人用浏览器打开；不起本地服务器、不给本地地址。

## 对话里放什么

链接、这一轮要人定的事（阶段一：问题和候选；阶段二停下：停的原因、分数、最高分是哪一版）、一条推荐和理由。其余留在页面里。人在对话里回。每个问题都要人回应过才往下，没提到的接着问，不替人定；候选参考人没点到的不算选中。
