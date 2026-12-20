package writer

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

func TestProfileDisableRulesMatchesAllFivePresets(t *testing.T) {
	want := map[string][]string{
		"seo":  {},
		"blog": {"faqs-field", "faq-thin", "cta-link", "correction-phrasing"},
		"essay": {
			"required-fields", "image-field", "faqs-field", "faq-thin",
			"cta-link", "locale-parity", "correction-phrasing",
		},
		"tech": {
			"required-fields", "image-field", "faqs-field", "faq-thin",
			"cta-link", "locale-parity", "correction-phrasing",
			"visual-break", "stray-italic",
		},
		"social": {
			"required-fields", "image-field", "faqs-field", "faq-thin",
			"cta-link", "locale-parity", "correction-phrasing",
			"visual-break", "image-caption", "table-div-align",
		},
	}
	if !reflect.DeepEqual(Profiles, []string{"seo", "blog", "essay", "tech", "social"}) {
		t.Fatalf("Profiles = %v, want [seo blog essay tech social]", Profiles)
	}
	for name, expected := range want {
		cfg, err := ProfileConfig(name)
		if err != nil {
			t.Fatalf("ProfileConfig(%q) returned error: %v", name, err)
		}
		got := cfg.DisableRules
		if got == nil {
			got = []string{}
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("ProfileConfig(%q).DisableRules = %v, want %v", name, got, expected)
		}
	}
}

func TestUnknownProfileReturnsErrorListingAllValidProfiles(t *testing.T) {
	for _, fn := range []struct {
		name string
		call func() error
	}{
		{"ProfileConfig", func() error { _, err := ProfileConfig("newsletter"); return err }},
		{"MergeConfigWithProfile", func() error { _, err := MergeConfigWithProfile("newsletter", nil); return err }},
	} {
		err := fn.call()
		if err == nil {
			t.Fatalf("%s: expected error for unknown profile", fn.name)
		}
		msg := err.Error()
		for _, valid := range []string{"seo", "blog", "essay", "tech", "social"} {
			if !strings.Contains(msg, valid) {
				t.Errorf("%s error %q does not list valid profile %q", fn.name, msg, valid)
			}
		}
	}
}

func TestProfileWithConfigOverlayPreservesOrReplacesDisableRules(t *testing.T) {
	essayCfg, err := ProfileConfig("essay")
	if err != nil {
		t.Fatal(err)
	}

	userWithoutDisable, err := parseJSON([]byte(`{
		"thresholds": { "maxSentencesPerParagraph": 2 },
		"wordlists": { "aiSlop": { "en": ["custom-slop"] } }
	}`))
	if err != nil {
		t.Fatal(err)
	}
	merged, err := MergeConfigWithProfile("essay", userWithoutDisable)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(merged.DisableRules, essayCfg.DisableRules) {
		t.Errorf("disableRules changed when omitted in user config: got %v, want %v", merged.DisableRules, essayCfg.DisableRules)
	}
	if merged.Thresholds.MaxSentencesPerParagraph != 2 {
		t.Errorf("maxSentencesPerParagraph = %v, want 2", merged.Thresholds.MaxSentencesPerParagraph)
	}
	if !reflect.DeepEqual(merged.Wordlists.AISlop.En, []string{"custom-slop"}) {
		t.Errorf("aiSlop.en = %v, want [custom-slop]", merged.Wordlists.AISlop.En)
	}

	userWithDisable, err := parseJSON([]byte(`{ "disableRules": ["ai-slop"] }`))
	if err != nil {
		t.Fatal(err)
	}
	replaced, err := MergeConfigWithProfile("essay", userWithDisable)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(replaced.DisableRules, []string{"ai-slop"}) {
		t.Errorf("explicit disableRules should replace profile list: got %v", replaced.DisableRules)
	}

	userWithEmptyDisable, err := parseJSON([]byte(`{ "disableRules": [] }`))
	if err != nil {
		t.Fatal(err)
	}
	cleared, err := MergeConfigWithProfile("essay", userWithEmptyDisable)
	if err != nil {
		t.Fatal(err)
	}
	if len(cleared.DisableRules) != 0 {
		t.Errorf("explicit empty disableRules should clear profile list: got %v", cleared.DisableRules)
	}
}

func TestLintPathsWithProfilesOnPlainMarkdownAndBlog(t *testing.T) {
	dir := t.TempDir()
	longProse := strings.Repeat("The river bends past the bridge. ", 45)
	plain := "## Morning walk\n\n" +
		"Furthermore, this has *italic* emphasis.\n\n" +
		longProse + "\n\n" +
		"![river](/img/river.png)\n\n" +
		"| A | B |\n| --- | --- |\n| <div style=\"text-align:center\">1</div> | 2 |\n"
	plainPath := filepath.Join(dir, "note.en.md")
	if err := os.WriteFile(plainPath, []byte(plain), 0o644); err != nil {
		t.Fatal(err)
	}
	zhSibling := "## 晨走\n\n安静的河岸。\n\n## 另一节\n\n继续走。\n"
	if err := os.WriteFile(filepath.Join(dir, "note.zh-CN.md"), []byte(zhSibling), 0o644); err != nil {
		t.Fatal(err)
	}

	hasRule := func(rep Report, rule string) bool {
		return len(rep.Rules[rule]) > 0
	}

	essayCfg, err := ProfileConfig("essay")
	if err != nil {
		t.Fatal(err)
	}
	essayRep, err := LintPaths([]string{plainPath}, essayCfg, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, off := range []string{"required-fields", "image-field", "faqs-field", "faq-thin", "cta-link", "locale-parity", "correction-phrasing"} {
		if hasRule(essayRep, off) {
			t.Errorf("essay should disable %s, got findings: %+v", off, essayRep.Rules[off])
		}
	}
	if len(essayRep.Skipped) != 0 {
		t.Errorf("essay disables correction-phrasing so skipped should be empty, got %+v", essayRep.Skipped)
	}
	for _, on := range []string{"ai-slop", "visual-break", "stray-italic", "image-caption", "table-div-align"} {
		if !hasRule(essayRep, on) {
			t.Errorf("essay should report %s", on)
		}
	}

	techCfg, err := ProfileConfig("tech")
	if err != nil {
		t.Fatal(err)
	}
	techRep, err := LintPaths([]string{plainPath}, techCfg, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, off := range []string{"required-fields", "image-field", "faqs-field", "locale-parity", "visual-break", "stray-italic"} {
		if hasRule(techRep, off) {
			t.Errorf("tech should disable %s", off)
		}
	}
	for _, on := range []string{"ai-slop", "image-caption", "table-div-align"} {
		if !hasRule(techRep, on) {
			t.Errorf("tech should report %s", on)
		}
	}

	socialCfg, err := ProfileConfig("social")
	if err != nil {
		t.Fatal(err)
	}
	socialRep, err := LintPaths([]string{plainPath}, socialCfg, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, off := range []string{"required-fields", "image-field", "faqs-field", "locale-parity", "visual-break", "image-caption", "table-div-align"} {
		if hasRule(socialRep, off) {
			t.Errorf("social should disable %s", off)
		}
	}
	for _, on := range []string{"ai-slop", "stray-italic"} {
		if !hasRule(socialRep, on) {
			t.Errorf("social should report %s", on)
		}
	}

	blogCfg, err := ProfileConfig("blog")
	if err != nil {
		t.Fatal(err)
	}
	blogCfg.Fields.Cta = "cta.href"
	blogRep, err := LintPaths([]string{plainPath}, blogCfg, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, off := range []string{"faqs-field", "faq-thin", "cta-link", "correction-phrasing"} {
		if hasRule(blogRep, off) {
			t.Errorf("blog should disable %s", off)
		}
	}
	if len(blogRep.Skipped) != 0 {
		t.Errorf("blog disables correction-phrasing so skipped should be empty, got %+v", blogRep.Skipped)
	}
	for _, on := range []string{"required-fields", "image-field", "ai-slop"} {
		if !hasRule(blogRep, on) {
			t.Errorf("blog should still check %s", on)
		}
	}
}

func TestCLILintProfileFlagAndUnknownProfileExitTwo(t *testing.T) {
	dir := t.TempDir()
	cleanPlain := filepath.Join(dir, "clean.en.md")
	if err := os.WriteFile(cleanPlain, []byte("## Morning walk\n\nI walked along the river before sunrise. The air was cold and quiet.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	runWriter := func(args ...string) (string, string, int) {
		var out bytes.Buffer
		cmd := Command(Deps{Stdout: &out})
		cmd.SetArgs(args)
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		err := cmd.Execute()
		if err == nil {
			return out.String(), "", 0
		}
		var ex *nexterr.Exit
		if errors.As(err, &ex) {
			return out.String(), ex.Msg, ex.Code
		}
		return out.String(), err.Error(), 1
	}

	out, errMsg, code := runWriter("lint", "--profile=essay", cleanPlain)
	if code != 0 || errMsg != "" {
		t.Fatalf("essay clean plain: code=%d err=%q out=%s", code, errMsg, out)
	}
	var rep struct {
		Clean bool `json:"clean"`
		Total int  `json:"total"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil || !rep.Clean || rep.Total != 0 {
		t.Fatalf("expected clean JSON report, got %s", out)
	}

	_, errMsg, code = runWriter("lint", "--profile=bogus", cleanPlain)
	if code != 2 {
		t.Fatalf("unknown profile exit code = %d, want 2 (err=%q)", code, errMsg)
	}
	for _, valid := range []string{"seo", "blog", "essay", "tech", "social"} {
		if !strings.Contains(errMsg, valid) {
			t.Errorf("unknown profile stderr %q missing %q", errMsg, valid)
		}
	}
}
