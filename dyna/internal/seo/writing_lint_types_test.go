package seo

// `dyna seo writing lint --seo-md`: the type field and the type mapping come from the SEO.md parse, the same one
// `dyna seo parse` prints.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const typedMd = "# SEO\n\n## 写作\n- 类型字段：`category`\n- 类型映射：`评测` → 对比与研究；`指南` → 教程\n"

const typedArticle = "---\ntitle: Weeknight dinners\nexcerpt: Quick meals for busy evenings.\ncover: /img/cover.png\ncategory: %s\nfaqs:\n  - q: How long does it take?\n    a: \"Most of the recipes here take about twenty minutes from start to table, including the time you spend chopping, washing the vegetables and cleaning up the stove afterwards.\"\n---\n\n## Planning\n\nMost reviews get it wrong, and the pan is hot.\n"

func TestLintSeoMdTypesComeFromTheSeoMdParse(t *testing.T) {
	d := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	md := write("SEO.md", typedMd)
	review := write("review.en.md", strings.Replace(typedArticle, "%s", "评测", 1))
	guide := write("guide.en.md", strings.Replace(typedArticle, "%s", "指南", 1))
	other := write("other.en.md", strings.Replace(typedArticle, "%s", "周报", 1))

	out, _, code := runCLI(t, "writing", "lint", "--seo-md="+md, review, guide, other)
	var rep struct {
		Skipped []struct{ File, Rule, Reason string }
		Rules   map[string][]struct {
			File string
			Line int
		}
	}
	if code != 1 || json.Unmarshal([]byte(out), &rep) != nil {
		t.Fatal(code, out)
	}
	if got := rep.Rules["correction-phrasing"]; len(got) != 1 || got[0].File != review {
		t.Errorf("only the 评测 article is a comparison: %+v", got)
	}
	if len(rep.Skipped) != 1 || rep.Skipped[0].File != other || !strings.Contains(rep.Skipped[0].Reason, "周报") {
		t.Errorf("only the unmapped article is skipped: %+v", rep.Skipped)
	}

	// an SEO.md that cannot be read, or maps to a type that is not general, is a usage error (exit 2)
	if _, msg, code := runCLI(t, "writing", "lint", "--seo-md="+filepath.Join(d, "none.md"), review); code != 2 || !strings.Contains(msg, "none.md") {
		t.Errorf("%d %s", code, msg)
	}
	bad := write("bad.md", "# SEO\n\n## 写作\n- 类型字段：`category`\n- 类型映射：`评测` → 评论\n")
	if _, _, code := runCLI(t, "writing", "lint", "--seo-md="+bad, review); code != 2 {
		t.Errorf("%d", code)
	}
}
