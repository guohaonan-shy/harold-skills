package writer

// The three checks that need more than the text (corner quotes, the CTA link, correcting other people's claims), the
// article type read through `--seo-md`, and the per-type sentence limit. SEO.md itself is read by the seo package;
// here a stub stands in for it, and the seo package's own test runs the real thing.

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// the site's own type values, mapped to the general types
var stubTypes = Types{Field: "category", Map: map[string]string{"评测": "对比与研究", "指南": "教程", "随笔": "故事"}}

func lintTyped(types Types, args ...string) result {
	d := Deps{ReadTypes: func(path string) (Types, error) {
		if filepath.Base(path) == "missing.md" {
			return Types{}, errors.New("cannot read " + path)
		}
		return types, nil
	}}
	return lintWith(d, args...)
}

// zhArticle is the clean zh base article with extra frontmatter lines and an extra body after it.
func zhArticle(fmLines, add string) string {
	text := strings.Replace(article("zh", add), "faqs:", fmLines+"faqs:", 1)
	return text
}

const ctaConfig = `{"fields":{"cta":"cta.buttonHref"}}`

const quotedBody = "先煮饭。其余的「菜」刚好同时做完。\n\n大多数测评都搞错了，其实只要看火候。"

func TestTheThreeNewRulesEachReportOnceOnTheRightLineAndTheCtaOneIsAnError(t *testing.T) {
	d := t.TempDir()
	text := zhArticle("category: 评测\ncta:\n  buttonHref: \"#\"\n", quotedBody)
	file := put(t, d, names["zh"], text)
	cfg := put(t, d, "lint.json", ctaConfig)
	r := lintTyped(stubTypes, "--config="+cfg, "--seo-md="+filepath.Join(d, "SEO.md"), file)
	if r.code != 1 || strings.Join(ruleNames(r.report), ",") != "correction-phrasing,cta-link,zh-corner-quote" {
		t.Fatalf("%+v", r)
	}
	for rule, want := range map[string]struct {
		needle, severity string
	}{
		"zh-corner-quote":     {"「菜」", "warn"},
		"cta-link":            {"buttonHref", "error"},
		"correction-phrasing": {"大多数测评", "warn"},
	} {
		list := r.report.Rules[rule]
		if len(list) != 1 || list[0].Line != lineOf(t, text, want.needle) || list[0].Severity != want.severity || list[0].File != file {
			t.Errorf("%s: %v", rule, list)
		}
	}
	if r.report.Total != 3 || len(r.report.Skipped) != 0 {
		t.Errorf("total %d, skipped %v", r.report.Total, r.report.Skipped)
	}
}

func TestACorrectionPhraseInAnArticleMappedToATutorialIsNotReported(t *testing.T) {
	d := t.TempDir()
	file := put(t, d, names["zh"], zhArticle("category: 指南\n", quotedBody))
	r := lintTyped(stubTypes, "--seo-md="+filepath.Join(d, "SEO.md"), file)
	if len(r.report.Rules["correction-phrasing"]) != 0 || len(r.report.Skipped) != 0 {
		t.Fatalf("%+v", r.report)
	}
}

func TestWithoutSeoMdTheCorrectionRuleSkipsEveryFileAndSaysWhyWithoutChangingTheExitCode(t *testing.T) {
	d := t.TempDir()
	a := put(t, d, "a.zh-CN.md", zhArticle("category: 评测\n", quotedBody))
	b := put(t, d, "b.en.md", article("en", "Most reviews get it wrong, and the pan is hot."))
	r := lint(a, b)
	if len(r.report.Rules["correction-phrasing"]) != 0 {
		t.Fatal("reported without a type")
	}
	if len(r.report.Skipped) != 2 {
		t.Fatalf("%+v", r.report.Skipped)
	}
	for i, file := range []string{a, b} {
		s := r.report.Skipped[i]
		if s.File != file || s.Rule != "correction-phrasing" || !strings.Contains(s.Reason, "--seo-md") {
			t.Errorf("%+v", s)
		}
	}
	// the corner quote in `a` is the only finding; a clean pair still exits 0
	clean := lint(put(t, d, "c.en.md", article("en", "")))
	if clean.code != 0 || !clean.report.Clean || len(clean.report.Skipped) != 1 {
		t.Fatalf("%+v", clean)
	}
	if !strings.Contains(lint("--format=text", put(t, d, "c2.en.md", article("en", ""))).stdout, "skipped") {
		t.Error("text format drops skipped")
	}
}

func TestAFileWhoseTypeCannotBeReadIsSkippedWithTheReason(t *testing.T) {
	d := t.TempDir()
	noField := put(t, d, "nofield.zh-CN.md", article("zh", quotedBody))
	unmapped := put(t, d, "unmapped.zh-CN.md", zhArticle("category: 周报\n", quotedBody))
	seo := "--seo-md=" + filepath.Join(d, "SEO.md")
	r := lintTyped(stubTypes, seo, noField, unmapped)
	reasons := map[string]string{}
	for _, s := range r.report.Skipped {
		reasons[s.File] = s.Reason
	}
	if len(reasons) != 2 || !strings.Contains(reasons[noField], "category") || !strings.Contains(reasons[unmapped], "周报") {
		t.Fatalf("%v", r.report.Skipped)
	}
	if len(r.report.Rules["correction-phrasing"]) != 0 {
		t.Fatal("reported on a file with no usable type")
	}
	// SEO.md names no type field at all
	r = lintTyped(Types{}, seo, noField)
	if len(r.report.Skipped) != 1 || !strings.Contains(r.report.Skipped[0].Reason, "类型字段") {
		t.Fatalf("%v", r.report.Skipped)
	}
}

func TestSwitchingTheThreeRulesOffSilencesThemAndTheSkipList(t *testing.T) {
	d := t.TempDir()
	file := put(t, d, names["zh"], zhArticle("category: 评测\ncta:\n  buttonHref: \"#\"\n", quotedBody))
	cfg := put(t, d, "lint.json", `{"fields":{"cta":"cta.buttonHref"},"disableRules":["zh-corner-quote","cta-link","correction-phrasing"]}`)
	r := lint("--config="+cfg, file)
	if r.code != 0 || len(r.report.Rules) != 0 || len(r.report.Skipped) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestEnglishArticlesAreNotCheckedForCornerQuotesAndAnUnsetCtaFieldMeansNoCtaRule(t *testing.T) {
	en := article("en", "Pick the 「right」 pan.")
	if n := len(findings(t, "zh-corner-quote", en, "en", nil)); n != 0 {
		t.Fatal(n)
	}
	zh := zhArticle("cta:\n  buttonHref: \"#\"\n", "")
	if n := len(findings(t, "cta-link", zh, "zh", nil)); n != 0 {
		t.Fatal("ran with no field name", n)
	}
}

func TestCornerQuotesAreFoundInEveryKindOfBlockAndTheFrontmatterButNotInCode(t *testing.T) {
	text := strings.Replace(article("zh", "## 「标题」\n\n- 列表「项」\n\n> 引用『句』\n\n| 菜 | 做法 |\n| :--- | :--- |\n| 汤 | 「煮」 |\n\n![「图」](/img/rice.png \"二十分钟煮好的「米饭」\")\n\n`「行内」`\n\n```\n「代码」\n```"), "excerpt: 忙碌的晚上也能吃好。", "excerpt: 忙碌的晚上「也能」吃好。", 1)
	got := findings(t, "zh-corner-quote", text, "zh", nil)
	var lines []int
	for _, f := range got {
		lines = append(lines, f.Line)
	}
	for _, needle := range []string{"excerpt:", "## 「标题」", "列表「项」", "引用『句』", "| 汤 |", "![「图」]"} {
		want := lineOf(t, text, needle)
		found := false
		for _, l := range lines {
			found = found || l == want
		}
		if !found {
			t.Errorf("%q (line %d) not reported; got %v", needle, want, lines)
		}
	}
	if len(got) != 6 {
		t.Errorf("code or inline code reported: %v", lines)
	}
	if n := len(findings(t, "zh-corner-quote", article("zh", "她说“你好”，又说‘好的’。"), "zh", nil)); n != 0 {
		t.Error("curved quotes reported", n)
	}
}

func TestTheCtaLinkIsMissingEmptyAPlaceholderOrFine(t *testing.T) {
	cfg := map[string]any{"fields": map[string]any{"cta": "cta.buttonHref"}}
	for _, c := range []struct {
		name, fm, severity string
	}{
		{"missing", "", "warn"},
		{"missing key under cta", "cta:\n  buttonText: 开始\n", "warn"},
		{"empty", "cta:\n  buttonHref: \"\"\n", "error"},
		{"null", "cta:\n  buttonHref:\n", "error"},
		{"hash", "cta:\n  buttonHref: \"#\"\n", "error"},
		{"placeholder", "cta:\n  buttonHref: https://example.com/PLACEHOLDER-link\n", "error"},
		{"fine", "cta:\n  buttonHref: /start\n", ""},
	} {
		got := findings(t, "cta-link", zhArticle(c.fm, ""), "zh", cfg)
		if c.severity == "" {
			if len(got) != 0 {
				t.Errorf("%s: %v", c.name, got)
			}
			continue
		}
		if len(got) != 1 || got[0].Severity != c.severity {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	// a flat key written with the dotted name is also the field
	if n := len(findings(t, "cta-link", zhArticle("cta.buttonHref: /start\n", ""), "zh", cfg)); n != 0 {
		t.Error("flat key", n)
	}
}

func TestTheCorrectionPhrasesAreTheConfiguredOnesPerLanguage(t *testing.T) {
	d := t.TempDir()
	cfg := put(t, d, "lint.json", `{"wordlists":{"correctionPhrases":{"en":["the textbooks lie"]}}}`)
	seo := "--seo-md=" + filepath.Join(d, "SEO.md")
	typed := func(name, add string) string {
		return put(t, d, name, strings.Replace(article("en", add), "faqs:", "category: 评测\nfaqs:", 1))
	}
	a, b := typed("c.en.md", "Honestly, The textbooks lie about this."), typed("d.en.md", "Most reviews get it wrong, and the pan is hot.")
	if n := len(lintTyped(stubTypes, "--config="+cfg, seo, a).report.Rules["correction-phrasing"]); n != 1 {
		t.Errorf("configured phrase: %d", n)
	}
	if n := len(lintTyped(stubTypes, "--config="+cfg, seo, b).report.Rules["correction-phrasing"]); n != 0 {
		t.Errorf("the default list should be replaced: %d", n)
	}
	if n := len(lintTyped(stubTypes, seo, b).report.Rules["correction-phrasing"]); n != 1 {
		t.Errorf("default phrase: %d", n)
	}
}

func TestTheSentenceLimitCanBeSetPerTypeAndOtherTypesKeepTheGeneralOne(t *testing.T) {
	d := t.TempDir()
	five := "先切洋葱。再热锅。然后倒油。接着翻炒米饭。最后装盘端上桌。"
	story := put(t, d, "story.zh-CN.md", zhArticle("category: 随笔\n", five))
	tutorial := put(t, d, "tutorial.zh-CN.md", zhArticle("category: 指南\n", five))
	seo := "--seo-md=" + filepath.Join(d, "SEO.md")
	cfg := put(t, d, "lint.json", `{"thresholds":{"maxSentencesPerParagraphByType":{"故事":6}}}`)
	r := lintTyped(stubTypes, "--config="+cfg, seo, story, tutorial)
	list := r.report.Rules["para-sentences"]
	if len(list) != 1 || list[0].File != tutorial {
		t.Fatalf("%v", list)
	}
	// without the config both are over the general limit of 4
	if n := len(lintTyped(stubTypes, seo, story, tutorial).report.Rules["para-sentences"]); n != 2 {
		t.Errorf("default: %d", n)
	}
	// without --seo-md the per-type limit has no type to match, so the general one applies
	if n := len(lint("--config="+cfg, story).report.Rules["para-sentences"]); n != 1 {
		t.Errorf("no seo-md: %d", n)
	}
}

func TestThePerTypeLimitMustNameAGeneralTypeAndBeANonNegativeNumber(t *testing.T) {
	d := t.TempDir()
	file := put(t, d, names["en"], article("en", ""))
	for _, bad := range []string{
		`{"thresholds":{"maxSentencesPerParagraphByType":{"随笔":6}}}`,
		`{"thresholds":{"maxSentencesPerParagraphByType":{"故事":"six"}}}`,
		`{"thresholds":{"maxSentencesPerParagraphByType":{"故事":-1}}}`,
		`{"thresholds":{"maxSentencesPerParagraphByType":[6]}}`,
		`{"fields":{"cta":""}}`,
	} {
		r := lint("--config="+put(t, d, "bad.json", bad), file)
		if r.code != 2 || !strings.Contains(r.stderr, "config") {
			t.Errorf("%s: %+v", bad, r)
		}
	}
}

func TestSeoMdThatCannotBeReadIsExit2AndSoIsTheFlagWithNothingToReadItWith(t *testing.T) {
	d := t.TempDir()
	file := put(t, d, names["en"], article("en", ""))
	if r := lintTyped(stubTypes, "--seo-md="+filepath.Join(d, "missing.md"), file); r.code != 2 || !strings.Contains(r.stderr, "missing.md") {
		t.Errorf("%+v", r)
	}
	if r := lint("--seo-md="+filepath.Join(d, "SEO.md"), file); r.code != 2 {
		t.Errorf("%+v", r)
	}
}

func TestTheNewDefaults(t *testing.T) {
	c := DefaultConfig()
	if len(c.Thresholds.MaxSentencesPerParagraphByType) != 0 || c.Thresholds.MaxNegativeParallelPerArticle != 1 || c.Fields.Cta != "" || len(c.Wordlists.CorrectionPhrases.En) == 0 || len(c.Wordlists.CorrectionPhrases.Zh) == 0 {
		t.Fatalf("%+v", c)
	}
	if len(Rules) != 23 {
		t.Fatal(Rules)
	}
}
