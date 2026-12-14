package ui

import (
	"regexp"
	"strings"
	"testing"
)

// `dyna ui measure --help` is the one place the measuring conventions are written; the words below say what the
// command does, so a help text that drifts from it goes red.

func measureHelpText(t *testing.T) string {
	t.Helper()
	r := run(Deps{}, "measure", "--help")
	if r.code != 0 {
		t.Fatalf("--help exits %d: %s", r.code, r.all())
	}
	return r.out
}

func lineWith(t *testing.T, text, prefix, word string) string {
	t.Helper()
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, prefix) && strings.Contains(l, word) {
			return l
		}
	}
	t.Fatalf("no line starting %q with %q", prefix, word)
	return ""
}

func TestMeasureHelpHasTheFourConventionsAndTheUsage(t *testing.T) {
	contains(t, measureHelpText(t), "## 三条环境约定", "## 默认容差", "## 矩阵怎么写", "## 两版画布对比", "--concurrency")
}

func TestMeasureHelpEnvironmentRules(t *testing.T) {
	contains(t, measureHelpText(t), "`data-anchor`", "不走公共 CDN", "document.fonts.ready", "`?state=<名字>`", "设计档案的拍图不用")
}

func TestMeasureHelpTolerances(t *testing.T) {
	help := measureHelpText(t)
	position := lineWith(t, help, "|", "位置类")
	contains(t, position, "padding", "±1px")
	if regexp.MustCompile("margin|gap").MatchString(position) {
		t.Errorf("the position row lists margin or gap: %s", position)
	}
	contains(t, lineWith(t, help, "|", "像素层每格差异"), "≤ 1%")
	contains(t, lineWith(t, help, "|", "抗锯齿"), "3×3", "双向", "它跟位置容差是两回事，各管各的")
	contains(t, help, "margin 和 gap 不比", "8 位 sRGB", "oklch", "颜色差一个色阶是一条发现")
}

func TestMeasureHelpMatrix(t *testing.T) {
	contains(t, measureHelpText(t), `"reducedMotion": "reduce"`, `"no-preference"`, `"review": "human"`, `"shotAnchor"`, `"byAnchor"`)
}

// #650: the new canvas — a block per state and width, opened alone; `block` to pick one; the four cells that cannot be
// compared; whole blocks added or removed between two versions.
func TestMeasureHelpNewCanvas(t *testing.T) {
	help := measureHelpText(t)
	contains(t, help, "`?solo=<块 id>`", "`data-state`", "`data-w`", `"block"`, "Shadow DOM")
	contains(t, help, "找不到块", "找到几块", "宽度对不上", "一个锚点都没有", "退出 1")
	contains(t, help, "整块只在一版里有", "不附区域截图", "声明不了整块", "总在 `undeclared` 里")
}

func TestMeasureHelpTwoVersions(t *testing.T) {
	contains(t, measureHelpText(t), `"mode": "canvas-diff"`, `"changeSet"`, "`undeclared`", "`declaredUnchanged`", "`unchecked`", "没有上一版（第一版 `v1`）不跑这个模式")
}
