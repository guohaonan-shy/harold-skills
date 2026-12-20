package designmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

const validMinimalDesignMD = `## 审美标杆

- **Linear**：克制的暗色层次与紧凑信息密度。
- **Stripe Docs**：清晰的层级节奏与留白对比。

## 全局视觉原则

- 界面与封面共享同一套克制的品牌气质，优先用层级和留白建立主次，不用装饰性渐变。
- 主端视口：1440。正文与背景对比度不低于 4.5:1，参考讨论 #823。

## Never

- 不引入第二强调色，避免视觉重心分散。
- 不手写页面私有色号，所有颜色归属代码 token。

## 代码与资产真值指针

- 主题与样式 token：@src/styles/tokens.css
- 共用失败视图：@src/components/FailureView.tsx
`

func exec1(stdin string, args ...string) (out, errs string, code int) {
	c := Command()
	var o, e bytes.Buffer
	c.SetArgs(args)
	c.SetIn(strings.NewReader(stdin))
	c.SetOut(&o)
	c.SetErr(&e)
	if err := c.Execute(); err != nil {
		var ex *nexterr.Exit
		if errors.As(err, &ex) {
			if ex.Msg != "" {
				e.WriteString(ex.Msg + "\n")
			}
			return o.String(), e.String(), ex.Code
		}
		return o.String(), e.String() + err.Error() + "\n", 1
	}
	return o.String(), e.String(), 0
}

func writeDesignMD(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "DESIGN.md")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func hookEvent(path string) string { return `{"tool_input":{"file_path":"` + path + `"}}` }

func parseLintReport(t *testing.T, raw string) Report {
	t.Helper()
	var r Report
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatalf("unmarshal lint report %q: %v", raw, err)
	}
	return r
}

func TestIsDesignMdMatchesOnlyExactFilename(t *testing.T) {
	for p, want := range map[string]bool{
		"/repo/DESIGN.md":                 true,
		"/repo/apps/web/DESIGN.md":        true,
		"/repo/docs/design/x/x-design.md": false,
		"/repo/design.md":                 false,
		"":                                false,
	} {
		if IsDesignMd(p) != want {
			t.Errorf("IsDesignMd(%q) = %v, want %v", p, !want, want)
		}
	}
}

func TestValidMinimalDesignMDPassesLintAndHookWithoutFalsePositives(t *testing.T) {
	p := writeDesignMD(t, validMinimalDesignMD)

	out, errs, code := exec1("", "lint", p)
	if code != 0 || errs != "" {
		t.Fatalf("lint valid file: code=%d errs=%q out=%s", code, errs, out)
	}
	rep := parseLintReport(t, out)
	if rep.Summary.Errors != 0 || rep.Summary.Warnings != 0 || len(rep.Findings) != 0 {
		t.Fatalf("expected clean report, got %+v", rep)
	}

	out, errs, code = exec1(hookEvent(p), "lint", "--hook")
	if code != 0 || out != "" || errs != "" {
		t.Fatalf("hook valid file: code=%d out=%q errs=%q", code, out, errs)
	}
}

func TestHookSilentlyAllowsNonDesignMDMissingFileAndInvalidJSON(t *testing.T) {
	other := filepath.Join(t.TempDir(), "README.md")
	if err := os.WriteFile(other, []byte("# bad #1d4ed8 2026-07-16\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "DESIGN.md")
	for _, in := range []string{hookEvent(other), hookEvent(missing), "not json", "", "{}"} {
		if out, errs, code := exec1(in, "lint", "--hook"); code != 0 || out != "" || errs != "" {
			t.Errorf("stdin=%q: code=%d out=%q errs=%q", in, code, out, errs)
		}
	}
}

func hasRule(rep Report, severity, rule string) bool {
	for _, f := range rep.Findings {
		if f.Severity == severity && f.Rule == rule {
			return true
		}
	}
	return false
}

func TestNewFormatViolationsFailLintWithExit1AndHookWithExit2(t *testing.T) {
	over2000 := validMinimalDesignMD + "\n" + strings.Repeat("字", 2001)
	missingNever := `## 审美标杆
- Linear

## 全局视觉原则
- 克制留白。

## 代码与资产真值指针
- @src/tokens.css
`
	duplicateNever := validMinimalDesignMD + "\n## Never\n- 重复一节。\n"
	tokenMirror := "---\ncolors:\n  brand: blue\n---\n\n" + validMinimalDesignMD
	rawHex6 := validMinimalDesignMD + "\n强调色写成 #1d4ed8。\n"
	rawHex8 := validMinimalDesignMD + "\n半透明色 #1d4ed8cc。\n"
	rawHex3Alpha := validMinimalDesignMD + "\n短色号 #abc。\n"
	rawHexInFence := validMinimalDesignMD + "\n```css\n:root { --brand: #1d4ed8; }\n```\n"
	rawTable := validMinimalDesignMD + "\n| 级 | 大小 |\n|---|---|\n| sm | 12px |\n| md | 1rem |\n| lg | 24px |\n"
	rawTableTwoCol := validMinimalDesignMD + "\n级 | 大小\n---|---\nsm | 12px\nmd | 1rem\nlg | 24px\n"
	rawList := validMinimalDesignMD + "\n- 小间距：8px\n- 中间距：16px\n- 大间距：2rem\n"
	rawListOrderedParen := validMinimalDesignMD + "\n1) 小间距：8px\n2) 中间距：16px\n3) 大间距：2rem\n"
	dateISO := validMinimalDesignMD + "\n2026-07-16 确认首页例外。\n"
	dateCN := validMinimalDesignMD + "\n2026年7月 起允许阴影。\n"
	pagePrecedentEN := validMinimalDesignMD + "\n保留一条 named exception。\n"
	pagePrecedentCN := validMinimalDesignMD + "\n某月某页确认过特殊字号。\n"

	cases := []struct {
		name    string
		content string
		rule    string
	}{
		{"over-2000-chars", over2000, "max-length"},
		{"missing-never", missingNever, "required-sections"},
		{"duplicate-never", duplicateNever, "required-sections"},
		{"frontmatter-token-mirror", tokenMirror, "no-token-mirror"},
		{"raw-hex-6", rawHex6, "no-raw-values"},
		{"raw-hex-8", rawHex8, "no-raw-values"},
		{"raw-hex-3-alpha", rawHex3Alpha, "no-raw-values"},
		{"raw-hex-in-fenced-code-block", rawHexInFence, "no-raw-values"},
		{"raw-table-px-rem", rawTable, "no-raw-values"},
		{"raw-table-two-col-no-outer-pipes", rawTableTwoCol, "no-raw-values"},
		{"raw-list-px-rem", rawList, "no-raw-values"},
		{"raw-list-ordered-paren", rawListOrderedParen, "no-raw-values"},
		{"date-iso", dateISO, "no-date-or-page-precedent"},
		{"date-cn", dateCN, "no-date-or-page-precedent"},
		{"page-precedent-en", pagePrecedentEN, "no-date-or-page-precedent"},
		{"page-precedent-cn", pagePrecedentCN, "no-date-or-page-precedent"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := writeDesignMD(t, tc.content)

			out, errs, code := exec1("", "lint", p)
			if code != 1 || errs != "" {
				t.Fatalf("lint %s: code=%d errs=%q out=%s", tc.name, code, errs, out)
			}
			rep := parseLintReport(t, out)
			if rep.Summary.Errors == 0 || !hasRule(rep, "error", tc.rule) {
				t.Fatalf("lint %s: want error rule %q, got %+v", tc.name, tc.rule, rep)
			}

			_, herrs, hcode := exec1(hookEvent(p), "lint", "--hook")
			if hcode != 2 || !strings.Contains(herrs, tc.rule) || !strings.Contains(herrs, "修复") {
				t.Fatalf("hook %s: code=%d errs=%q", tc.name, hcode, herrs)
			}
		})
	}
}

func TestExclusionsDoNotTriggerFalsePositives(t *testing.T) {
	base := `---
title: Minimal Design
---

## 审美标杆

- 参考 [锚点](#abcdef) 与 https://example.com/2026-07-16/spec#1d4ed8 。

## 全局视觉原则

- 主端视口：1440px，不超宽。
- 对比度保持 4.5:1，相关讨论 #823。
- 仅两处提及：12px 与 1rem 不构成数值表。

## Never

- 不堆叠单页例外。

## 代码与资产真值指针

- 样式文件：@src/styles/grid-16px.css、@src/styles/card-24px.css、@src/styles/gap-2rem.css

` + "```text\n2026-07-16 example log\n## Never\n```\n"

	p := writeDesignMD(t, base)
	out, errs, code := exec1("", "lint", p)
	if code != 0 || errs != "" {
		t.Fatalf("exclusions failed: code=%d errs=%q out=%s", code, errs, out)
	}
	rep := parseLintReport(t, out)
	if rep.Summary.Errors != 0 || rep.Summary.Warnings != 0 {
		t.Fatalf("expected 0 findings, got %+v", rep)
	}

	bodyLen := len([]rune(strings.TrimSpace(validMinimalDesignMD)))
	exact2000 := "---\ntitle: " + strings.Repeat("头", 500) + "\n---\n\n" + strings.TrimSpace(validMinimalDesignMD) + strings.Repeat("字", MaxBodyChars-bodyLen) + "\n\n"
	pExact := writeDesignMD(t, exact2000)
	if out, errs, code := exec1("", "lint", pExact); code != 0 || errs != "" {
		t.Fatalf("exact 2000 runes failed: code=%d errs=%q out=%s", code, errs, out)
	}
}

func TestLegacyFormatEmitsWarningOnlyAndNeverBlocks(t *testing.T) {
	legacyWithFM := `---
name: Demo
colors:
  brand: "#1d4ed8"
typography:
  body: 16px
---

## Overview

Calm interface.

## Colors

Brand uses #1d4ed8.

## Components

Button padding 12px / 16px / 24px.
`
	legacyHeadingsOnly := `## Overview

Calm interface.

## Components

Button uses #1d4ed8 on 2026-07-16.
`
	for name, content := range map[string]string{
		"frontmatter-and-legacy-headings": legacyWithFM,
		"legacy-headings-only":            legacyHeadingsOnly,
	} {
		t.Run(name, func(t *testing.T) {
			p := writeDesignMD(t, content)

			out, errs, code := exec1("", "lint", p)
			if code != 0 || errs != "" {
				t.Fatalf("lint %s: code=%d errs=%q out=%s", name, code, errs, out)
			}
			rep := parseLintReport(t, out)
			if rep.Summary.Errors != 0 || rep.Summary.Warnings != 1 || !hasRule(rep, "warning", "legacy-format") {
				t.Fatalf("lint %s: want 1 legacy-format warning, got %+v", name, rep)
			}
			if !strings.Contains(rep.Findings[0].Message, "design-studio:design-modeling") {
				t.Fatalf("lint %s: warning should mention design-studio:design-modeling, got %q", name, rep.Findings[0].Message)
			}

			hout, herrs, hcode := exec1(hookEvent(p), "lint", "--hook")
			if hcode != 0 || hout != "" || !strings.Contains(herrs, "legacy-format") || !strings.Contains(herrs, "design-studio:design-modeling") {
				t.Fatalf("hook %s: code=%d out=%q errs=%q", name, hcode, hout, herrs)
			}
		})
	}
}

func TestHalfMigratedLegacyFileIsCheckedStrictlyAsNewFormat(t *testing.T) {
	halfMigrated := `---
colors:
  brand: "#1d4ed8"
---

## 审美标杆

- Linear

## Overview

Old overview still around.

## Colors

Old colors still around.
`
	p := writeDesignMD(t, halfMigrated)
	out, _, code := exec1("", "lint", p)
	if code != 1 {
		t.Fatalf("half-migrated lint should fail with exit 1, got %d out=%s", code, out)
	}
	rep := parseLintReport(t, out)
	if hasRule(rep, "warning", "legacy-format") {
		t.Fatalf("half-migrated file must not be treated as legacy: %+v", rep)
	}
	if !hasRule(rep, "error", "required-sections") || !hasRule(rep, "error", "no-token-mirror") {
		t.Fatalf("half-migrated file should report new-format errors, got %+v", rep)
	}

	_, herrs, hcode := exec1(hookEvent(p), "lint", "--hook")
	if hcode != 2 || !strings.Contains(herrs, "required-sections") {
		t.Fatalf("half-migrated hook should exit 2, got code=%d errs=%q", hcode, herrs)
	}
}

func parseDiffReport(t *testing.T, raw string) DiffReport {
	t.Helper()
	var r DiffReport
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatalf("unmarshal diff report %q: %v", raw, err)
	}
	return r
}

func TestDiffDetectsAddedErrorAsRegressionAndExits1(t *testing.T) {
	before := writeDesignMD(t, validMinimalDesignMD)
	after := writeDesignMD(t, validMinimalDesignMD+"\n误写裸色号 #1d4ed8。\n")

	out, errs, code := exec1("", "diff", before, after)
	if code != 1 || errs != "" {
		t.Fatalf("diff regression: code=%d errs=%q out=%s", code, errs, out)
	}
	rep := parseDiffReport(t, out)
	if !rep.Regression || rep.Before.Errors != 0 || rep.After.Errors != 1 {
		t.Fatalf("unexpected diff summary: %+v", rep)
	}
	if len(rep.Findings.Added) != 1 || rep.Findings.Added[0].Rule != "no-raw-values" || len(rep.Findings.Resolved) != 0 {
		t.Fatalf("unexpected diff findings: %+v", rep.Findings)
	}
}

func TestDiffPassesWhenNoNewErrorIsAdded(t *testing.T) {
	beforeBad := writeDesignMD(t, validMinimalDesignMD+"\n误写裸色号 #1d4ed8。\n")
	afterClean := writeDesignMD(t, validMinimalDesignMD)

	out, errs, code := exec1("", "diff", beforeBad, afterClean)
	if code != 0 || errs != "" {
		t.Fatalf("diff resolved: code=%d errs=%q out=%s", code, errs, out)
	}
	rep := parseDiffReport(t, out)
	if rep.Regression || rep.Before.Errors != 1 || rep.After.Errors != 0 {
		t.Fatalf("unexpected resolved summary: %+v", rep)
	}
	if len(rep.Findings.Added) != 0 || len(rep.Findings.Resolved) != 1 || rep.Findings.Resolved[0].Rule != "no-raw-values" {
		t.Fatalf("unexpected resolved findings: %+v", rep.Findings)
	}

	afterShifted := writeDesignMD(t, "\n"+validMinimalDesignMD+"\n误写裸色号 #1d4ed8。\n")
	out, errs, code = exec1("", "diff", beforeBad, afterShifted)
	if code != 0 || errs != "" {
		t.Fatalf("diff shifted: code=%d errs=%q out=%s", code, errs, out)
	}
	rep = parseDiffReport(t, out)
	if rep.Regression || len(rep.Findings.Added) != 0 || len(rep.Findings.Resolved) != 0 {
		t.Fatalf("shifted line should not count as regression: %+v", rep)
	}
}

func TestLintAndDiffUsageErrors(t *testing.T) {
	if _, errs, code := exec1("", "lint"); code != 1 || !strings.Contains(errs, "用法") {
		t.Fatalf("lint no args: code=%d errs=%q", code, errs)
	}
	if _, errs, code := exec1("", "diff", "only-one"); code != 1 || !strings.Contains(errs, "用法") {
		t.Fatalf("diff 1 arg: code=%d errs=%q", code, errs)
	}
	if _, errs, code := exec1("", "lint", filepath.Join(t.TempDir(), "missing.md")); code != 1 || errs == "" {
		t.Fatalf("lint missing file: code=%d errs=%q", code, errs)
	}
	if _, errs, code := exec1("", "diff", filepath.Join(t.TempDir(), "a.md"), filepath.Join(t.TempDir(), "b.md")); code != 1 || errs == "" {
		t.Fatalf("diff missing files: code=%d errs=%q", code, errs)
	}
}
