package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

func TestWriterModuleInRegistryWithFlags(t *testing.T) {
	out, errs, code := run(nil, "registry", "--json")
	if code != 0 {
		t.Fatal(errs)
	}
	var reg registry.Registry
	if err := json.Unmarshal([]byte(out), &reg); err != nil {
		t.Fatal(err)
	}
	flags := func(name string) string {
		c, ok := reg.Find(name)
		if !ok {
			t.Fatalf("%s missing from registry", name)
		}
		if c.Caller != registry.CallerSession || c.Summary == "" {
			t.Errorf("%s: %+v", name, c)
		}
		var fs []string
		for _, a := range c.Args {
			if a.Kind == "flag" {
				fs = append(fs, a.Name)
			}
		}
		sort.Strings(fs)
		return strings.Join(fs, ",")
	}
	if got := flags("writer lint"); got != "config,format,lang,profile,seo-md" {
		t.Errorf("writer lint flags = %q", got)
	}
	if got := flags("writer map"); got != "site" {
		t.Errorf("writer map flags = %q", got)
	}
	if got := flags("seo writing lint"); got != "config,format,lang,seo-md" {
		t.Errorf("seo writing lint flags = %q", got)
	}
	if got := flags("seo writing map"); got != "site" {
		t.Errorf("seo writing map flags = %q", got)
	}
}

func TestWriterLintProfilesAndUnknownProfileViaCLI(t *testing.T) {
	dir := t.TempDir()
	writeFile := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	plain := writeFile("essay.en.md", "## Morning walk\n\nI walked along the river before sunrise. The air was cold and quiet.\n")
	out, errs, code := run(nil, "writer", "lint", "--profile=essay", plain)
	if code != 0 || errs != "" {
		t.Fatalf("essay clean plain: code=%d errs=%q out=%s", code, errs, out)
	}

	blogPost := writeFile("post.en.md", "---\ntitle: River walk\nexcerpt: Notes from the bank.\ncover: /img/river.png\n---\n\n## Morning\n\nThe air was cold and quiet.\n")
	out, errs, code = run(nil, "writer", "lint", "--profile=blog", blogPost)
	if code != 0 || errs != "" {
		t.Fatalf("blog without faqs should pass: code=%d errs=%q out=%s", code, errs, out)
	}

	_, errs, code = run(nil, "writer", "lint", "--profile=invalid-name", plain)
	if code != 2 {
		t.Fatalf("unknown profile exit = %d, want 2 (stderr=%q)", code, errs)
	}
	for _, valid := range []string{"seo", "blog", "essay", "tech", "social"} {
		if !strings.Contains(errs, valid) {
			t.Errorf("stderr %q missing valid profile %q", errs, valid)
		}
	}

	cfgThreshold := writeFile("threshold.json", `{"thresholds": {"maxSentencesPerParagraph": 1}}`)
	out, errs, code = run(nil, "writer", "lint", "--profile=essay", "--config="+cfgThreshold, plain)
	if code != 1 || errs != "" {
		t.Fatalf("essay + threshold override: code=%d errs=%q out=%s", code, errs, out)
	}
	var rep struct {
		Rules map[string][]any `json:"rules"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Rules["para-sentences"]) == 0 {
		t.Errorf("expected para-sentences finding with threshold=1: %s", out)
	}
	if len(rep.Rules["required-fields"]) != 0 || len(rep.Rules["faqs-field"]) != 0 {
		t.Errorf("essay disabled rules must stay disabled when config omits disableRules: %s", out)
	}

	cfgReplace := writeFile("replace.json", `{"disableRules": []}`)
	out, errs, code = run(nil, "writer", "lint", "--profile=essay", "--config="+cfgReplace, plain)
	if code != 1 || errs != "" {
		t.Fatalf("essay + explicit disableRules=[]: code=%d errs=%q out=%s", code, errs, out)
	}
	rep.Rules = nil
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Rules["required-fields"]) == 0 {
		t.Errorf("explicit disableRules=[] should re-enable required-fields: %s", out)
	}
}

func TestSeoWritingAliasMatchesWriterCommands(t *testing.T) {
	dir := t.TempDir()
	writeFile := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	seoMd := writeFile("SEO.md", "# SEO\n\n## 写作\n- 类型字段：`category`\n- 类型映射：`评测` → 对比与研究\n")
	cfg := writeFile("cfg.json", `{"thresholds": {"maxSentencesPerParagraph": 2}}`)
	article := writeFile("review.en.md", "---\ntitle: River review\nexcerpt: Notes from the bank.\ncover: /img/river.png\ncategory: 评测\nfaqs:\n  - q: How long?\n    a: \"Most of the walks along this river take about twenty minutes from the footbridge to the old weir, depending on how muddy the bank is.\"\n---\n\n## Overview\n\nMost reviews get it wrong. Read [guide](https://example.com/guide) or [notes](/notes).\n")

	wOut, wErr, wCode := run(nil, "writer", "lint", "--profile=seo", "--seo-md="+seoMd, "--config="+cfg, article)
	sOut, sErr, sCode := run(nil, "seo", "writing", "lint", "--seo-md="+seoMd, "--config="+cfg, article)
	if wCode != 1 || sCode != wCode || sOut != wOut || sErr != wErr {
		t.Fatalf("lint mismatch:\nwriter (%d, err=%q):\n%s\nseo writing (%d, err=%q):\n%s", wCode, wErr, wOut, sCode, sErr, sOut)
	}

	wMapOut, wMapErr, wMapCode := run(nil, "writer", "map", "--site=example.com", article)
	sMapOut, sMapErr, sMapCode := run(nil, "seo", "writing", "map", "--site=example.com", article)
	if wMapCode != 0 || sMapCode != wMapCode || sMapOut != wMapOut || sMapErr != wMapErr {
		t.Fatalf("map mismatch:\nwriter (%d, err=%q):\n%s\nseo writing (%d, err=%q):\n%s", wMapCode, wMapErr, wMapOut, sMapCode, sMapErr, sMapOut)
	}
}

func TestEnglishSyntaxRulesViaWriterAndSeoWritingAlias(t *testing.T) {
	dir := t.TempDir()
	writeFile := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	article := writeFile("post.en.md", "---\ntitle: Practice notes\nexcerpt: Notes on targeted drills.\ncover: /img/cover.png\nfaqs:\n  - q: How long?\n    a: \"Most targeted practice sessions take about fifteen minutes from listening to the prompt through repeating the weak segment cleanly three times in a row.\"\n---\n\n## Overview\n\nThat's not practice. That's repetition.\n\nThe report tracks every pause, highlighting where rhythm breaks.\n")
	cfgZero := writeFile("zero.json", `{"thresholds": {"maxNegativeParallelPerArticle": 0}}`)

	wOut, wErr, wCode := run(nil, "writer", "lint", "--profile=seo", "--config="+cfgZero, article)
	sOut, sErr, sCode := run(nil, "seo", "writing", "lint", "--config="+cfgZero, article)
	if wCode != 1 || sCode != wCode || wOut != sOut || wErr != sErr {
		t.Fatalf("syntax rules alias mismatch:\nwriter (%d, err=%q):\n%s\nseo writing (%d, err=%q):\n%s", wCode, wErr, wOut, sCode, sErr, sOut)
	}
	var rep struct {
		Rules map[string][]any `json:"rules"`
	}
	if err := json.Unmarshal([]byte(wOut), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Rules["negative-parallel"]) != 1 || len(rep.Rules["participial-tail"]) != 1 {
		t.Fatalf("expected 1 negative-parallel and 1 participial-tail, got: %s", wOut)
	}
}
