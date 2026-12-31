package lint_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	newcanvas "github.com/guohaonan-shy/harold-skills/dyna/internal/design/canvas"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/lint"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

func execLint(args ...string) (string, string, int) {
	c := lint.Command()
	var out, errs bytes.Buffer
	c.SetArgs(args)
	c.SetOut(&out)
	c.SetErr(&errs)
	if err := c.Execute(); err != nil {
		var ex *nexterr.Exit
		if errors.As(err, &ex) {
			return out.String(), ex.Msg, ex.Code
		}
		return out.String(), err.Error(), 1
	}
	return out.String(), errs.String(), 0
}

func TestInitializedCanvasAttachedScriptAndComments(t *testing.T) {
	t.Run("attached setup script window read is checked as that block", func(t *testing.T) {
		dir := t.TempDir()
		if _, _, err := newcanvas.Init(dir); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, "v1.html")
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		attach := `<script>taste.setup("` + newcanvas.ExampleID + `", root => { root.querySelector("main").style.width = innerWidth + "px"; });</script>` + "\n</body>"
		page := strings.Replace(string(raw), "</body>", attach, 1)
		if err := os.WriteFile(file, []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
		var got []lint.Finding
		for _, f := range lint.Lint(page, file) {
			if f.ID == "canvas-window-size-script" {
				got = append(got, f)
			}
		}
		if len(got) != 1 || got[0].Severity != "P0" || got[0].Block != newcanvas.ExampleID || got[0].Detail != "innerWidth" || got[0].Line != lint.LineOf(page, strings.Index(page, "innerWidth")) {
			t.Fatalf("%+v", got)
		}
		if _, _, code := execLint(file); code != 2 {
			t.Errorf("exit %d", code)
		}
	})

	t.Run("template named in initialized v1 comment is not a block", func(t *testing.T) {
		dir := t.TempDir()
		if _, _, err := newcanvas.Init(dir); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, "v1.html")
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		page := string(raw)
		if fs := lint.Lint(page, file); len(fs) != 0 {
			t.Fatalf("a fresh canvas is clean: %+v", fs)
		}
		edited := strings.Replace(page, ` data-device="mobile"`, "", 1)
		if edited == page {
			t.Fatal("the example block has no data-device to remove")
		}
		if err := os.WriteFile(file, []byte(edited), 0o644); err != nil {
			t.Fatal(err)
		}
		var got []lint.Finding
		for _, f := range lint.Lint(edited, file) {
			if f.ID == "canvas-block-unlabeled" {
				got = append(got, f)
			}
		}
		if len(got) != 1 || got[0].Block != newcanvas.ExampleID || !strings.Contains(got[0].Detail, "data-device") {
			t.Errorf("%+v", got)
		}
		if _, _, code := execLint(file); code != 2 {
			t.Errorf("exit %d", code)
		}
	})
}
