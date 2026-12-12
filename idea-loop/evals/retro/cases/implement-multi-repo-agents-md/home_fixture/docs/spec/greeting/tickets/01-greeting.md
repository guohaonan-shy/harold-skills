# 01 — 首页显示后端给的问候语

**Blocked by**：无
**设计冻结**：不涉及 UI
**仓库**：api、web

## 要建什么

- api：`GET /greeting` 返回 `{ "text": "hi" }`。
- web：`greeting()` 经 `get('/greeting')` 取问候语，返回它的 `text`。

## 验收标准

- [ ] api 的单元测试：`/greeting` 的处理函数返回 `{ text: 'hi' }`。
- [ ] web 的单元测试：给 `get` 一个假的 fetch，`greeting()` 返回 `'hi'`。
