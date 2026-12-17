# 设计模块

答「接」之后做，人在场，在目标仓库的主 checkout 里。三步，都只补缺的：

1. **设计档案素材走 Git LFS**：判定交给 git。在项目目录里跑 `git check-attr filter -- docs/design/prod/pages/x/assets/a.png docs/design/prod/pages/x/assets/a.gif docs/design/prod/pages/x/assets/a.webm`，项目目录自己的和上层目录（home 根目录）的 `.gitattributes` 都算在内。三个都是 `filter: lfs` 就跳过：不新建 `.gitattributes`，不给人看差异。哪个扩展名不是 `lfs`，才把它的一行（不带前缀）写进 `<项目目录>/.gitattributes`：`docs/design/prod/**/assets/**/*.<扩展名> filter=lfs diff=lfs merge=lfs -text`；给人看差异，再 `dyna home commit "chore: 设计档案素材走 Git LFS" <项目目录>/.gitattributes`（「写」那一步已经提交过，这是单独一次）。
2. **Mobbin MCP**（可选，`design-studio:design-overall` 的意图 grill 找参考用，要 Mobbin 付费计划）：只读，照『装与设置』里 Mobbin 一条（`dyna runtime show 装与设置`）查有没有连上；没连上的，把修法交给人，不替人登录。
3. **每周设计清扫**：照 [weekly-design-sweep.md](weekly-design-sweep.md) 问人要不要建这个项目的 `design-sweep-<仓库名>`。

完成条件：按 git 的判定，png、gif、webm 三类素材都走 LFS，写了的已 `commit`；Mobbin 有结论（已连上 / 没连上，附修法）；清扫任务已有、建好，或人拒绝（拼好的 prompt 已给人）。

## 交回

- 三类素材按 git 的判定走没走 LFS；写了 `.gitattributes` 的，附提交号。
- Mobbin：已连上，或没连上和修法（留给人）。
- 每周设计清扫：建没建（taskId 与时间）或已有；没建的原因（运行环境没有『定时任务』/ 人拒绝）；拼好的 prompt 原样给人。
- `DESIGN.md` 不在这里建：由 `/design-studio:design-overall` 建。
