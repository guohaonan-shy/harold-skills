package writer

import (
	"strings"
	"testing"
)

func TestEssayNegativeParallelAndParticipialTail(t *testing.T) {
	dir := t.TempDir()
	doc := strings.Join([]string{
		"## Practice notes",
		"",
		"That's not practice. That's repetition.",
		"",
		"The breakthrough doesn't come from doing more of the same — it comes from fixing one weak spot.",
		"",
		"The dashboard logs every attempt, highlighting the exact pause that broke rhythm.",
	}, "\n") + "\n"
	file := put(t, dir, "essay.en.md", doc)

	r := lint("--profile=essay", file)
	if r.code != 1 {
		t.Fatalf("exit code = %d, want 1 (stderr=%q stdout=%s)", r.code, r.stderr, r.stdout)
	}
	if r.report == nil {
		t.Fatalf("expected JSON report, got: %s", r.stdout)
	}
	if r.report.Clean {
		t.Fatalf("expected clean=false, got true")
	}

	np := r.report.Rules["negative-parallel"]
	if len(np) != 2 {
		t.Fatalf("negative-parallel count = %d, want 2: %+v", len(np), np)
	}
	wantLines := []int{lineOf(t, doc, "That's not practice."), lineOf(t, doc, "The breakthrough doesn't")}
	for i, f := range np {
		if f.Severity != "note" {
			t.Errorf("negative-parallel[%d] severity = %q, want note", i, f.Severity)
		}
		if f.Line != wantLines[i] {
			t.Errorf("negative-parallel[%d] line = %d, want %d", i, f.Line, wantLines[i])
		}
		if !strings.Contains(f.Message, "2") || !strings.Contains(f.Message, "1") {
			t.Errorf("negative-parallel[%d] message should mention total count (2) and limit (1): %q", i, f.Message)
		}
	}

	pt := r.report.Rules["participial-tail"]
	if len(pt) != 1 {
		t.Fatalf("participial-tail count = %d, want 1: %+v", len(pt), pt)
	}
	if pt[0].Severity != "note" {
		t.Errorf("participial-tail severity = %q, want note", pt[0].Severity)
	}
	if want := lineOf(t, doc, "highlighting the exact pause"); pt[0].Line != want {
		t.Errorf("participial-tail line = %d, want %d", pt[0].Line, want)
	}
}

func TestNegativeParallelSingleHitAndExemptionsClean(t *testing.T) {
	dir := t.TempDir()
	doc := strings.Join([]string{
		"## The point isn't speed — it's control, highlighting why headings are skipped",
		"",
		"Fluency under pressure isn't talking faster, it's having spare attention.",
		"",
		`A weak sample says "That's not practice. That's repetition." and “The goal isn't speed, it's clarity, underscoring the point.”`,
		"",
		"> The point isn't memorizing templates — it's building habits, showcasing steady progress.",
		"",
		"```",
		"The goal isn't speed — it's control, demonstrating the pattern.",
		"```",
		"",
		"| Claim | Note |",
		"| --- | --- |",
		"| The issue isn't time — it's focus | Works well, reinforcing the idea. |",
	}, "\n") + "\n"
	file := put(t, dir, "exempt.en.md", doc)

	r := lint("--profile=essay", file)
	if r.code != 0 {
		t.Fatalf("expected clean exit 0, got %d (stderr=%q stdout=%s)", r.code, r.stderr, r.stdout)
	}
	if r.report == nil || !r.report.Clean {
		t.Fatalf("expected clean=true report, got: %s", r.stdout)
	}
}

func TestNegativeParallelAllPatternsAndDeduplication(t *testing.T) {
	dir := t.TempDir()
	doc := strings.Join([]string{
		"## Patterns",
		"",
		"The point isn't to memorize rules — it's to notice patterns.",
		"",
		"So the real question isn’t speed.",
		"",
		"This is not a guess. This is a measurement.",
		"",
		"These scores aren't random; they're computed from timing.",
		"",
		"That's not a shortcut. That's not a trick either.",
		"",
		"- The goal is not perfection.",
		"- It's not a hack. It's a habit.",
	}, "\n") + "\n"
	file := put(t, dir, "patterns.en.md", doc)

	r := lint("--profile=essay", file)
	if r.code != 1 || r.report == nil {
		t.Fatalf("code=%d stderr=%q stdout=%s", r.code, r.stderr, r.stdout)
	}
	np := r.report.Rules["negative-parallel"]
	if len(np) != 6 {
		t.Fatalf("negative-parallel count = %d, want 6: %+v", len(np), np)
	}
	noNegLine := lineOf(t, doc, "That's not a shortcut.")
	for _, f := range np {
		if f.Line == noNegLine {
			t.Errorf("parallel negation without positive contrast should not trigger: %+v", f)
		}
	}
}

func TestParticipialTailVerbsAndListBlock(t *testing.T) {
	dir := t.TempDir()
	doc := strings.Join([]string{
		"## Tails",
		"",
		"The chart compares both cohorts, underscoring the gap.",
		"",
		"- Each round logs timing, fostering steady improvement.",
		"- The report flags missed words, reflecting real speech.",
	}, "\n") + "\n"
	file := put(t, dir, "tails.en.md", doc)

	r := lint("--profile=essay", file)
	if r.code != 1 || r.report == nil {
		t.Fatalf("code=%d stderr=%q stdout=%s", r.code, r.stderr, r.stdout)
	}
	pt := r.report.Rules["participial-tail"]
	if len(pt) != 3 {
		t.Fatalf("participial-tail count = %d, want 3: %+v", len(pt), pt)
	}
}

func TestSyntaxRulesConfigThresholdDisableValidationAndChineseSkip(t *testing.T) {
	dir := t.TempDir()
	single := put(t, dir, "single.en.md", "## Note\n\nThat's not practice. That's repetition.\n\nThe report logs every pause, signaling where fluency drops.\n")

	cfgZero := put(t, dir, "zero.json", `{"thresholds": {"maxNegativeParallelPerArticle": 0}}`)
	r := lint("--profile=essay", "--config="+cfgZero, single)
	if r.code != 1 || r.report == nil {
		t.Fatalf("threshold 0: code=%d stderr=%q stdout=%s", r.code, r.stderr, r.stdout)
	}
	if len(r.report.Rules["negative-parallel"]) != 1 {
		t.Fatalf("threshold 0: negative-parallel count = %d, want 1", len(r.report.Rules["negative-parallel"]))
	}

	cfgDisable := put(t, dir, "disable.json", `{"disableRules": ["required-fields", "image-field", "faqs-field", "faq-thin", "cta-link", "locale-parity", "correction-phrasing", "negative-parallel", "participial-tail"]}`)
	r = lint("--profile=essay", "--config="+cfgDisable, single)
	if r.code != 0 || r.report == nil || !r.report.Clean {
		t.Fatalf("disableRules: expected clean exit 0, got code=%d stderr=%q stdout=%s", r.code, r.stderr, r.stdout)
	}

	cfgNeg := put(t, dir, "neg.json", `{"thresholds": {"maxNegativeParallelPerArticle": -1}}`)
	r = lint("--profile=essay", "--config="+cfgNeg, single)
	if r.code != 2 {
		t.Fatalf("negative threshold exit code = %d, want 2 (stderr=%q)", r.code, r.stderr)
	}

	cfgFloat := put(t, dir, "float.json", `{"thresholds": {"maxNegativeParallelPerArticle": 1.5}}`)
	r = lint("--profile=essay", "--config="+cfgFloat, single)
	if r.code != 2 {
		t.Fatalf("fractional threshold exit code = %d, want 2 (stderr=%q)", r.code, r.stderr)
	}

	zhDoc := "## 练习记录\n\nThat's not practice. That's repetition.\n\nThe goal isn't speed; it's control, highlighting every detail.\n"
	zhFile := put(t, dir, "note.zh-CN.md", zhDoc)
	r = lint("--profile=essay", zhFile)
	if r.code != 0 || r.report == nil || !r.report.Clean {
		t.Fatalf("zh file should not trigger English syntax rules: code=%d stderr=%q stdout=%s", r.code, r.stderr, r.stdout)
	}
}

func TestListSoftWrapQuotesExempt(t *testing.T) {
	dir := t.TempDir()
	cleanDoc := strings.Join([]string{
		"## Wrapped list quotes",
		"",
		`- A weak sample says "The goal isn't speed,`,
		`  it's control, highlighting the point."`,
		`- Another sample says “That's not practice.`,
		`  That's repetition, underscoring the gap.”`,
		`1. Numbered item quotes "The issue isn't time;`,
		`   it's focus, reinforcing the claim."`,
	}, "\n") + "\n"
	cleanFile := put(t, dir, "wrapped-quotes.en.md", cleanDoc)

	r := lint("--profile=essay", cleanFile)
	if r.code != 0 || r.report == nil || !r.report.Clean {
		t.Fatalf("soft-wrapped quoted list items should be clean: code=%d stderr=%q stdout=%s", r.code, r.stderr, r.stdout)
	}

	hitDoc := strings.Join([]string{
		"## Wrapped list hits",
		"",
		`- First item has an "unclosed quote`,
		`- Second item logs every pause,`,
		`  highlighting the exact break in rhythm.`,
	}, "\n") + "\n"
	hitFile := put(t, dir, "wrapped-hit.en.md", hitDoc)

	r = lint("--profile=essay", hitFile)
	if r.code != 1 || r.report == nil {
		t.Fatalf("unquoted soft-wrapped list item should still trigger: code=%d stderr=%q stdout=%s", r.code, r.stderr, r.stdout)
	}
	pt := r.report.Rules["participial-tail"]
	if len(pt) != 1 {
		t.Fatalf("participial-tail count = %d, want 1: %+v", len(pt), pt)
	}
	if want := lineOf(t, hitDoc, "logs every pause,"); pt[0].Line != want {
		t.Errorf("participial-tail line = %d, want %d", pt[0].Line, want)
	}
}

func TestTildeFencedCodeBlockExempt(t *testing.T) {
	dir := t.TempDir()
	cleanDoc := strings.Join([]string{
		"## Tilde fences",
		"",
		"~~~markdown",
		"That's not practice. That's repetition.",
		"The goal isn't speed — it's control, highlighting the gap.",
		"```",
		"The issue isn't time — it's focus, underscoring the point.",
		"~~~",
		"",
		"~~~~",
		"The point isn't speed — it's control, fostering steady habits.",
		"~~~",
		"That's not a shortcut. That's a system, demonstrating the pattern.",
		"~~~~",
		"",
		"````",
		"The answer isn't volume — it's precision, reflecting real speech.",
		"~~~",
		"```",
		"The problem isn't luck — it's timing, reinforcing the claim.",
		"````",
	}, "\n") + "\n"
	cleanFile := put(t, dir, "tilde-clean.en.md", cleanDoc)

	r := lint("--profile=essay", cleanFile)
	if r.code != 0 || r.report == nil || !r.report.Clean {
		t.Fatalf("tilde and nested fenced code blocks should be clean: code=%d stderr=%q stdout=%s", r.code, r.stderr, r.stdout)
	}

	afterDoc := strings.Join([]string{
		"## After tilde fence",
		"",
		"~~~",
		"The goal isn't speed — it's control, highlighting the gap.",
		"~~~",
		"",
		"The report tracks every pause, showcasing the drop in pace.",
	}, "\n") + "\n"
	afterFile := put(t, dir, "tilde-after.en.md", afterDoc)

	r = lint("--profile=essay", afterFile)
	if r.code != 1 || r.report == nil {
		t.Fatalf("prose after closing tilde fence should still be scanned: code=%d stderr=%q stdout=%s", r.code, r.stderr, r.stdout)
	}
	pt := r.report.Rules["participial-tail"]
	if len(pt) != 1 {
		t.Fatalf("participial-tail count = %d, want 1: %+v", len(pt), pt)
	}
	if want := lineOf(t, afterDoc, "showcasing the drop"); pt[0].Line != want {
		t.Errorf("participial-tail line = %d, want %d", pt[0].Line, want)
	}
}
