# 项目对不上唯一一个

`list_projects` 之后，按 `SEO.md` 的域名或人说的站点找不到唯一匹配项目时：

- 有多个相近项目：列给人选定一个。
- 一个都没有：经人确认后调 `create_project`（项目名、纯主机名域名、市场 `locationCode`/`languageCode`）；若返回要求 `organizationId`，把组织列表给人选。

完成条件：拿到人确认过的唯一项目 id。
