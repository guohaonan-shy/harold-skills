package canvas

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/upstream"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

func run(args ...string) (out, errs string, code int) {
	c := Command()
	var o, e bytes.Buffer
	c.SetArgs(args)
	c.SetOut(&o)
	c.SetErr(&e)
	if err := c.Execute(); err != nil {
		var ex *nexterr.Exit
		if errors.As(err, &ex) {
			return o.String(), ex.Msg, ex.Code
		}
		return o.String(), err.Error(), 1
	}
	return o.String(), e.String(), 0
}

// listing is every file under dir with its content, to tell "nothing was written" from "something was".
func listing(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		out[rel] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func keys(m map[string]string) []string {
	var k []string
	for name := range m {
		k = append(k, name)
	}
	sort.Strings(k)
	return k
}

func TestInitInAnEmptyDirectoryWritesTheUpstreamScriptItsLicenseAndAFirstVersion(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "canvas") // not there yet: init makes it
	out, errs, code := run("init", dir)
	if code != 0 {
		t.Fatal(code, errs)
	}
	got := listing(t, dir)
	if strings.Join(keys(got), " ") != "LICENSE annotate.js canvas.js flow.js v1.html" {
		t.Fatalf("files: %v", keys(got))
	}
	for file, from := range map[string]string{"canvas.js": "canvas/canvas.js", "annotate.js": "canvas/annotate.js", "LICENSE": "LICENSE"} {
		want, _ := upstream.Read(from)
		if got[file] != string(want) {
			t.Errorf("%s is not upstream's %s byte for byte", file, from)
		}
	}
	for _, want := range []string{"data-flow-to", "data-desc", "solo"} {
		if !strings.Contains(got["flow.js"], want) && !strings.Contains(got["flow.js"], "flowTo") {
			t.Errorf("flow.js missing %s", want)
		}
	}
	page := got["v1.html"]
	for _, want := range []string{`<script src="canvas.js"></script>`, `<script src="flow.js"></script>`, `data-name=`, `data-page=`, `data-device="mobile"`, `data-state=`, `data-w="390"`, `data-h=`, `<template id="` + ExampleID + `"`} {
		if !strings.Contains(page, want) {
			t.Errorf("v1.html has no %s", want)
		}
	}
	if strings.Contains(page, "Palette") || strings.Contains(page, "Type scale") {
		t.Error("v1.html carries the taste card")
	}
	if !strings.Contains(out, "v1.html") {
		t.Errorf("says nothing of the page to open: %q", out)
	}
}

func TestInitWhereTheCanvasScriptIsAlreadyThereChangesNothing(t *testing.T) {
	dir := t.TempDir()
	if _, errs, code := run("init", dir); code != 0 {
		t.Fatal(errs)
	}
	os.WriteFile(filepath.Join(dir, "v1.html"), []byte("drawn by hand"), 0o644)
	os.WriteFile(filepath.Join(dir, "v2.html"), []byte("a second version"), 0o644)
	before := listing(t, dir)
	out, errs, code := run("init", dir)
	if code != 0 || !strings.Contains(out+errs, "新画布") {
		t.Fatal(code, out, errs)
	}
	after := listing(t, dir)
	if strings.Join(keys(before), " ") != strings.Join(keys(after), " ") || after["v1.html"] != "drawn by hand" {
		t.Fatalf("files changed: %v → %v", keys(before), keys(after))
	}
}

func TestInitOnAnOldCanvasWritesNothingAndExitsOne(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "v3.html"), []byte("<p>an old canvas, ?state= per state</p>"), 0o644)
	os.WriteFile(filepath.Join(dir, "motion-v3.html"), []byte("old motion"), 0o644)
	_, errs, code := run("init", dir)
	if code != 1 || !strings.Contains(errs, "旧画布") || !strings.Contains(errs, "v3.html") {
		t.Fatal(code, errs)
	}
	if got := keys(listing(t, dir)); strings.Join(got, " ") != "motion-v3.html v3.html" {
		t.Fatalf("files after: %v", got)
	}
}

func TestInitWithoutADirectoryIsAUsageError(t *testing.T) {
	if _, errs, code := run("init"); code != 1 || !strings.Contains(errs, "dyna design canvas init") {
		t.Fatal(code, errs)
	}
}
