package home_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

func TestCheckDocsExemptsDesignIntentAcrossDesignsAndCase(t *testing.T) {
	docs := t.TempDir()
	write(t, docs, "index.md", "# index\n")
	write(t, docs, "design/tmp/alpha/intent.md", "# alpha\n\n[[index]]\n")
	write(t, docs, "design/tmp/beta/INTENT.MD", "# beta\n\n[[index]]\n")
	write(t, docs, "design/tmp/gamma/Intent.md", "# gamma\n\n[[index]]\n")

	rep, err := home.CheckDocs(docs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK() {
		t.Fatalf("expected no errors, got %+v", rep)
	}

	scope := map[string]home.DocText{
		"index.md":                   func() (string, error) { return "# index\n", nil },
		"design/tmp/alpha/intent.md": func() (string, error) { return "# alpha\n\n[[index]]\n", nil },
		"design/tmp/beta/INTENT.MD":  func() (string, error) { return "# beta\n\n[[index]]\n", nil },
		"design/tmp/gamma/Intent.md": func() (string, error) { return "# gamma\n\n[[index]]\n", nil },
	}
	rep, err = home.CheckDocs(docs, scope)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK() {
		t.Fatalf("expected no errors with explicit scope, got %+v", rep)
	}
}

func TestCheckDocsRejectsNonExemptIntentAndOtherDuplicates(t *testing.T) {
	cases := []struct {
		name      string
		files     map[string]string
		wantSlug  string
		wantFiles []string
	}{
		{
			name: "deeper subdirectory intent.md",
			files: map[string]string{
				"design/tmp/a/sub/intent.md": "a\n",
				"design/tmp/b/sub/intent.md": "b\n",
			},
			wantSlug:  "intent",
			wantFiles: []string{"design/tmp/a/sub/intent.md", "design/tmp/b/sub/intent.md"},
		},
		{
			name: "three-segment design/tmp/intent.md",
			files: map[string]string{
				"design/tmp/intent.md": "a\n",
				"adr/intent.md":        "b\n",
			},
			wantSlug:  "intent",
			wantFiles: []string{"adr/intent.md", "design/tmp/intent.md"},
		},
		{
			name: "outside design/tmp intent.md alongside exempt intent.md",
			files: map[string]string{
				"design/tmp/a/intent.md": "exempt\n",
				"adr/intent.md":          "a\n",
				"raw/intent.md":          "b\n",
			},
			wantSlug:  "intent",
			wantFiles: []string{"adr/intent.md", "raw/intent.md"},
		},
		{
			name: "non-intent markdown inside design/tmp",
			files: map[string]string{
				"design/tmp/a/notes.md": "a\n",
				"design/tmp/b/notes.md": "b\n",
			},
			wantSlug:  "notes",
			wantFiles: []string{"design/tmp/a/notes.md", "design/tmp/b/notes.md"},
		},
		{
			name: "uppercase non-intent markdown extension",
			files: map[string]string{
				"design/tmp/a/NOTES.MD": "a\n",
				"design/tmp/b/notes.md": "b\n",
			},
			wantSlug:  "NOTES",
			wantFiles: []string{"design/tmp/a/NOTES.MD", "design/tmp/b/notes.md"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			docs := t.TempDir()
			for rel, content := range tc.files {
				write(t, docs, rel, content)
			}

			rep, err := home.CheckDocs(docs, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(rep.Duplicates) != 1 {
				t.Fatalf("expected 1 duplicate, got %+v", rep.Duplicates)
			}
			got := rep.Duplicates[0]
			if got.Slug != tc.wantSlug || !reflect.DeepEqual(got.Files, tc.wantFiles) {
				t.Fatalf("got duplicate %+v, want slug=%q files=%v", got, tc.wantSlug, tc.wantFiles)
			}
			if len(rep.DeadLinks) != 0 {
				t.Fatalf("unexpected dead links: %+v", rep.DeadLinks)
			}
			if desc := rep.Describe("docs/"); !strings.Contains(desc, "design/tmp/<设计名>/intent.md") {
				t.Fatalf("Describe missing intent exemption notice: %s", desc)
			}
		})
	}
}

func TestCheckDocsAllowsSingleNonExemptIntentWithExemptDesignIntent(t *testing.T) {
	docs := t.TempDir()
	write(t, docs, "design/tmp/a/intent.md", "exempt\n")
	write(t, docs, "adr/intent.md", "outside\n")

	rep, err := home.CheckDocs(docs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK() {
		t.Fatalf("expected exempt design intent not to collide with adr/intent.md, got %+v", rep)
	}
}

func TestCheckDocsChecksDeadLinksInDesignIntent(t *testing.T) {
	docs := t.TempDir()
	write(t, docs, "index.md", "# index\n")
	write(t, docs, "design/tmp/a/intent.md", "# a\n\n见 [[missing]]。\n")
	write(t, docs, "design/tmp/b/INTENT.MD", "# b\n\n见 [[also-missing]]。\n")
	write(t, docs, "design/tmp/c/intent.md", "# c\n\n见 [[index]]。\n")

	want := []home.DeadLink{
		{File: "design/tmp/a/intent.md", Line: 3, Slug: "missing"},
		{File: "design/tmp/b/INTENT.MD", Line: 3, Slug: "also-missing"},
	}

	rep, err := home.CheckDocs(docs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Duplicates) != 0 || !reflect.DeepEqual(rep.DeadLinks, want) {
		t.Fatalf("got %+v, want dead links %+v", rep, want)
	}

	scope := map[string]home.DocText{
		"index.md":               func() (string, error) { return "# index\n", nil },
		"design/tmp/a/intent.md": func() (string, error) { return "# a\n\n见 [[missing]]。\n", nil },
		"design/tmp/b/INTENT.MD": func() (string, error) { return "# b\n\n见 [[also-missing]]。\n", nil },
		"design/tmp/c/intent.md": func() (string, error) { return "# c\n\n见 [[index]]。\n", nil },
	}
	rep, err = home.CheckDocs(docs, scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Duplicates) != 0 || !reflect.DeepEqual(rep.DeadLinks, want) {
		t.Fatalf("with scope got %+v, want dead links %+v", rep, want)
	}
}
