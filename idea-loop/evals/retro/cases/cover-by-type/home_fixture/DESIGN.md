---
name: Cookbook
colors:
  primary: "#c2410c"
  surface: "#1c1917"
  ink: "#fafaf9"
typography:
  headline:
    fontFamily: Georgia
    fontSize: 48px
---

# Cookbook 设计

## Components

### blog-cover
按文章 frontmatter 里 `category` 的值分套。

- 默认：出图方式 `生图`；底色 `#1c1917`；主体风格 一个母题，橙红色粗线稿；提示词骨架 16:9 的抽象图形，不是照片。一个清晰的母题：<主体>，用橙红色的粗线稿表达。背景是深色暖调渐变。画面里没有文字、没有 logo。
- 类型 `HOW-TO`：出图方式 `模板`，模板文件 `design/cover/howto.html`；底色 `#0f172a`；主体风格 大色块上一行白色大标题；字：标题
- 类型 `DATA`：出图方式 `模板`，模板文件 `design/cover/stat.html`；底色 `#c2410c`；主体风格 一个大号数字；字：一个大号数字，取 frontmatter 的 `headlineStat`
