# 阶段一：合并前门禁

在改动合并进主分支之前，机械核验纯内容范围与构建产物，产出可交接的上线自查网址清单。前提：已通过 `dyna seo workspace show` 取得 `<seoMd>`，并通过 `dyna seo parse <seoMd>` 读出 `build.distDir`、`build.checkArgs`、`build.contentPaths`。

## 1. 核验纯内容范围

在目标代码仓库运行：

```
dyna seo scope <seoMd> --base=<基准分支>
```

若调用方已提供改动文件清单，改用 `--files=<清单文件>`（或 `--files=-` 从标准输入读）。

- `contentOnly` 为 `true`：全部改动均落在 `SEO.md`「构建与检查」的「内容路径」内，此项通过。
- `contentOnly` 为 `false`：记录输出里的 `outside`（越界文件清单）或空改动提示，此项拦截。

完成条件：拿到 `dyna seo scope` 的 `contentOnly` 布尔值与越界文件列表。

## 2. 核验构建产物

1. 检查 `<build.distDir>` 是否存在且对应当前提交的产物；不存在或不是当前提交构建的，先按目标仓库的构建命令重新构建一次。构建失败直接判定拦截并附错误摘要。
2. 运行产物 SEO 检查（原样拼接 `SEO.md` 中的 `build.checkArgs`）：

```
dyna seo check <build.distDir> <build.checkArgs>
```

- 退出码 `0`：无 SEO error，此项通过（warning 可列出提示但不拦截，除非 `checkArgs` 含 `--strict`）。
- 退出码非 `0`：记录全部 error 路由与原因，此项拦截。

完成条件：`dyna seo check` 跑完并记录退出码与错误摘要。

## 3. 生成上线自查网址清单

根据本次新增或修改的内容页面，整理上线自查网址清单，每行一条：

```
https://example.com/blog/sample-post 目标词：sample keyword
https://example.com/pricing
```

无目标词的页面可只写网址。清单为空时标记缺失，合并后无法执行线上自查。

完成条件：产出非空的上线自查网址清单，或明确标出缺失原因。

## 4. 输出门禁结论

汇总为固定结论交回调用方：

- **通过**：`contentOnly` 为 `true`、`dyna seo check` 退出码 `0`、网址清单非空。附通过明细与网址清单，可供合并后阶段直接复用。
- **拦截**：上述任一项不满足。逐条列出拦截项（`outside` 越界文件、构建/检查 error、缺失网址清单）与对应修复建议。
