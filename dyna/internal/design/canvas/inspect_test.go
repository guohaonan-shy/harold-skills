package canvas

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/ui"
)

func TestPlanInspectCanvasDefaultFiltersDesignBlocks(t *testing.T) {
	html := `<!doctype html><html><head><script src="canvas.js"></script></head><body>
<template id="palette" data-name="色卡" data-w="300"><div>swatch</div></template>
<template id="home--mobile" data-name="首页" data-page="home" data-device="mobile" data-state="home" data-w="390" data-h="844"><p>hi</p></template>
<template id="detail--desktop" data-name="详情" data-page="detail" data-device="desktop" data-state="detail" data-w="1440"><p>detail</p></template>
</body></html>`

	plan, err := planInspect(InspectOptions{File: "/tmp/v1.html", Width: 1440, Height: 900}, html, "/tmp/v1.html")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Mode != "canvas" {
		t.Fatalf("mode = %q, want canvas", plan.Mode)
	}
	if len(plan.Items) != 2 {
		t.Fatalf("items = %d, want 2 (palette skipped when data-state blocks exist)", len(plan.Items))
	}
	if plan.Items[0].Block != "home--mobile" || plan.Items[0].Width != 390 || plan.Items[0].Height != 844 || plan.Items[0].FileName != "home--mobile.png" {
		t.Fatalf("item[0] = %+v", plan.Items[0])
	}
	if plan.Items[1].Block != "detail--desktop" || plan.Items[1].Width != 1440 || plan.Items[1].Height != 900 || plan.Items[1].FileName != "detail--desktop.png" {
		t.Fatalf("item[1] = %+v", plan.Items[1])
	}
	if !strings.Contains(plan.Items[0].URL, "solo=home--mobile") {
		t.Fatalf("url = %q, want ?solo=home--mobile", plan.Items[0].URL)
	}
}

func TestPlanInspectCanvasFallbackToAllTemplatesAndExplicitBlock(t *testing.T) {
	html := `<!doctype html><html><head><script src="canvas.js"></script></head><body>
<template id="a" data-name="A" data-w="320"><div>a</div></template>
<template id="b" data-name="B" data-w="480" data-h="600"><div>b</div></template>
</body></html>`

	plan, err := planInspect(InspectOptions{File: "/tmp/v1.html", Width: 1440, Height: 900}, html, "/tmp/v1.html")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Items) != 2 || plan.Items[0].Block != "a" || plan.Items[1].Block != "b" {
		t.Fatalf("fallback items = %+v", plan.Items)
	}

	plan, err = planInspect(InspectOptions{File: "/tmp/v1.html", Blocks: []string{"b", "b", "a"}, Width: 1440, Height: 900}, html, "/tmp/v1.html")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Items) != 2 || plan.Items[0].Block != "b" || plan.Items[1].Block != "a" {
		t.Fatalf("explicit items = %+v", plan.Items)
	}

	if _, err := planInspect(InspectOptions{File: "/tmp/v1.html", Blocks: []string{"missing"}, Width: 1440, Height: 900}, html, "/tmp/v1.html"); err == nil {
		t.Fatal("expected error for unknown block")
	}
}

func TestPlanInspectOrdinaryHTMLAndCommentIgnored(t *testing.T) {
	html := `<!doctype html><html><head><!-- <script src="canvas.js"></script> --></head><body><h1>Proto</h1></body></html>`
	plan, err := planInspect(InspectOptions{File: "/tmp/proto.html", Width: 390, Height: 844}, html, "/tmp/proto.html")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Mode != "html" {
		t.Fatalf("mode = %q, want html (canvas.js in comment must be ignored)", plan.Mode)
	}
	if len(plan.Items) != 1 || plan.Items[0].Width != 390 || plan.Items[0].Height != 844 || plan.Items[0].FileName != "proto.png" {
		t.Fatalf("items = %+v", plan.Items)
	}
	if strings.Contains(plan.Items[0].URL, "solo=") {
		t.Fatalf("ordinary HTML url must not contain solo=: %q", plan.Items[0].URL)
	}
	if _, err := planInspect(InspectOptions{File: "/tmp/proto.html", Blocks: []string{"x"}, Width: 390, Height: 844}, html, "/tmp/proto.html"); err == nil {
		t.Fatal("expected error when --block is passed on ordinary HTML")
	}
}

func TestInspectHelpersAndExitCodes(t *testing.T) {
	if got := parseBlockDim("390.4", 640); got != 390 {
		t.Fatalf("parseBlockDim = %d, want 390", got)
	}
	if got := parseBlockDim("bad", 900); got != 900 {
		t.Fatalf("parseBlockDim fallback = %d, want 900", got)
	}
	if got := fileStem("/a/b/my-proto.html"); got != "my-proto" {
		t.Fatalf("fileStem = %q", got)
	}
	if got := sanitizeShotName("a/b:c"); got != "a_b_c" {
		t.Fatalf("sanitizeShotName = %q", got)
	}

	res := InspectResult{
		File:   "v1.html",
		Mode:   "canvas",
		OutDir: "/tmp/out",
		Targets: []InspectTarget{
			{
				Block:      "adv",
				Width:      390,
				Height:     844,
				Screenshot: "/tmp/out/adv.png",
				Findings: []InspectFinding{
					{Rule: RuleTextClipped, Severity: SeverityAdvisory, Message: "clipped"},
				},
			},
		},
	}
	finalizeInspectResult(&res)
	if res.ErrorCount != 0 || res.AdvisoryCount != 1 {
		t.Fatalf("counts = %d/%d", res.ErrorCount, res.AdvisoryCount)
	}
	if got := inspectExitCode(res); got != 0 {
		t.Fatalf("advisory-only exit code = %d, want 0", got)
	}
	txt := renderInspectText(res)
	if !strings.Contains(txt, "/tmp/out/adv.png") || !strings.Contains(txt, "[advisory] text-clipped") {
		t.Fatalf("unexpected text output:\n%s", txt)
	}

	res.Targets[0].Findings = append(res.Targets[0].Findings, InspectFinding{Rule: RuleBrokenImage, Severity: SeverityError, Message: "broken"})
	finalizeInspectResult(&res)
	if res.ErrorCount != 1 || res.AdvisoryCount != 1 || inspectExitCode(res) != 2 {
		t.Fatalf("error exit code mismatch: errors=%d advisories=%d code=%d", res.ErrorCount, res.AdvisoryCount, inspectExitCode(res))
	}
}

func TestInspectCLIErrorContract(t *testing.T) {
	if _, errs, code := run("inspect"); code != 1 || !strings.Contains(errs, "dyna design canvas inspect") {
		t.Fatalf("missing arg: code=%d errs=%q", code, errs)
	}
	if _, _, code := run("inspect", filepath.Join(t.TempDir(), "does-not-exist.html")); code != 1 {
		t.Fatalf("missing file: code=%d, want 1", code)
	}
	dir := t.TempDir()
	proto := writeFile(t, dir, "proto.html", "<!doctype html><html><body>ok</body></html>")
	if _, _, code := run("inspect", proto, "--width", "0"); code != 1 {
		t.Fatalf("width=0: code=%d, want 1", code)
	}
	if _, _, code := run("inspect", proto, "--height", "-10"); code != 1 {
		t.Fatalf("height=-10: code=%d, want 1", code)
	}
	if _, _, code := run("inspect", proto, "--block", "nope"); code != 1 {
		t.Fatalf("block on ordinary html: code=%d, want 1", code)
	}

	canvasFile := writeFile(t, dir, "v1.html", `<!doctype html><html><head><script src="canvas.js"></script></head><body><template id="a" data-name="A" data-w="390"><p>hi</p></template></body></html>`)
	if _, _, code := run("inspect", canvasFile, "--block", "unknown"); code != 1 {
		t.Fatalf("unknown block: code=%d, want 1", code)
	}

	// Missing browser must return exit code 3 (wrapping ui.ErrNoBrowser), distinct from layout exit 2.
	t.Setenv(ui.EnvChrome, filepath.Join(dir, "no-such-chrome"))
	_, errs, code := run("inspect", proto)
	if code != 3 {
		t.Fatalf("no browser: code=%d errs=%q, want 3", code, errs)
	}
	_, err := Inspect(context.Background(), InspectOptions{
		File: proto,
		Env: func(k string) string {
			if k == ui.EnvChrome {
				return filepath.Join(dir, "no-such-chrome")
			}
			return ""
		},
	})
	if !errors.Is(err, ui.ErrNoBrowser) {
		t.Fatalf("Inspect error = %v, want wrapping ui.ErrNoBrowser", err)
	}
	// Ensure no stale file created when browser is missing.
	if _, err := os.Stat(filepath.Join(dir, "proto.png")); err == nil {
		t.Fatal("should not write screenshot when browser missing")
	}
}
