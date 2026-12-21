# 实现后下限检查：审查细则与纯 JSON 输出

`design-studio:designer-master` 在模式为「下限检查」时读这份；编排会话在 [light-track.md](light-track.md)「二、实现后下限检查」里按同一份三路分流规则调度。

## 审查细则与纯 JSON 输出

只读这一轮的真实页面截图、项目 `DESIGN.md`（审美标杆、全局视觉原则、`Never` 硬红线）、个人 `TASTE.md`（有则读）与拍板方向/决策；不改任何文件、不执行命令、不给 1–10 分。

每轮带两个常驻视角：
- **哪里可以没有**：多余的装饰、glow、渐变、多余容器、图能说清还留着的标签、可有可无的动效。
- **AI tells**：一眼看得出是模板生成的套路（千篇一律三卡、无来由紫蓝渐变、处处相同的圆角阴影、用 emoji 当图标）。

动效按定格帧截图逐帧照静态审，再看整段节奏与是否多余。

**只交一个纯 JSON 对象**，不加前言后记，字段闭集（不含任何分数字段）：

```json
{
  "verdict": "Follows | Fixes | Doubt",
  "items": [
    {
      "route": "Fixes | Doubt",
      "state": "图上标的状态名",
      "where": "这个状态里的哪一块",
      "detail": "看到了什么",
      "why": "违背哪条红线或差在哪（命中 DESIGN.md Never 红线时引用原文）",
      "suggestion": "Fixes 写具体修法；Doubt 写 2–3 个可对比的方向分叉"
    }
  ],
  "note": null
}
```

## 三路分流

- **`Follows`**：`items` 为空，合规通过，调用方直接收工；没有真实问题不凑数。
- **`Fixes`**：全部条目为 `Fixes`（明显 craft 缺陷如间距/对齐/层级/AI tells，或明确违背 `DESIGN.md` `Never` 红线与拍板决定），调用方自动修后重检（总轮次不超过 2 轮）。
- **`Doubt`**：只要存在任一条 `Doubt`（涉及方向分叉、版式取舍或拿不准），`verdict` 必须为 `Doubt`；调用方立刻停下，出 2–3 个对话内嵌可交互 Prototype 变种交人定夺，不自动收敛。

完成条件：每张截图已核，JSON 合法且 `verdict` 与 `items` 一致。
