package canvas

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/ui"
)

func requireChrome(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("starts a browser")
	}
	if _, err := ui.FindChrome(os.Getenv); err != nil {
		t.Skip("no Chrome or Chromium on this machine: ", err)
	}
}

func assertValidPNG(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing screenshot %s: %v", path, err)
	}
	if len(data) < 24 || !bytes.HasPrefix(data, []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}) {
		t.Fatalf("invalid or empty PNG at %s (%d bytes)", path, len(data))
	}
}

func TestInspectCanvasFixtureInRealChrome(t *testing.T) {
	requireChrome(t)
	dir := filepath.Join(t.TempDir(), "canvas")
	if _, errs, code := run("init", dir); code != 0 {
		t.Fatal(errs)
	}
	// Minimal real 1x1 PNG so the valid image passes while broken.png fails.
	validImg := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	canvasHTML := `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<title>Inspect Fixture</title>
<style>
@font-face {
  font-family: "MissingTestFont";
  src: url("file:///definitely-missing-font-907.woff2") format("woff2");
}
</style>
<script src="canvas.js"></script>
</head>
<body>
<template id="palette" data-name="色卡" data-w="300" data-h="120">
  <style>:host{display:block;height:100%;background:#fff;font:14px/1.4 sans-serif}</style>
  <div>Palette swatch</div>
</template>

<template id="normal--mobile" data-name="正常 · 手机 390" data-page="normal" data-device="mobile" data-state="normal" data-w="390" data-h="300">
  <style>:host{display:block;height:100%;background:#fff;font:14px/1.5 sans-serif;color:#111} main{padding:16px} .scroll{overflow-x:auto;width:200px} .wide-in-scroll{width:500px;height:20px}</style>
  <main>
    <h1>Normal</h1>
    <p>Everything fits cleanly inside 390px.</p>
    <img src="` + validImg + `" width="16" height="16" alt="ok">
    <div class="scroll"><div class="wide-in-scroll">scroll ok</div></div>
  </main>
</template>

<template id="overflow--mobile" data-name="溢出 · 手机 390" data-page="overflow" data-device="mobile" data-state="overflow" data-w="390" data-h="300">
  <style>:host{display:block;height:100%;background:#fff;font:14px/1.5 sans-serif} .wide{width:460px;height:40px;background:#fee}</style>
  <div class="wide">overflows 390px</div>
</template>

<template id="broken-img--mobile" data-name="破图 · 手机 390" data-page="img" data-device="mobile" data-state="broken-img" data-w="390" data-h="300">
  <style>:host{display:block;height:100%;background:#fff;font:14px/1.5 sans-serif}</style>
  <main><img src="does-not-exist-907.png" width="48" height="48" alt="broken"></main>
</template>

<template id="bad-font--mobile" data-name="字体失败 · 手机 390" data-page="font" data-device="mobile" data-state="bad-font" data-w="390" data-h="300">
  <style>:host{display:block;height:100%;background:#fff} p{font-family:"MissingTestFont",sans-serif;font-size:16px;margin:16px}</style>
  <p>Uses broken font</p>
</template>

<template id="clipped--mobile" data-name="裁切 · 手机 390" data-page="clip" data-device="mobile" data-state="clipped" data-w="390" data-h="300">
  <style>:host{display:block;height:100%;background:#fff;font:14px/1.4 sans-serif} .cut{width:100px;height:22px;overflow:hidden;white-space:nowrap}</style>
  <div class="cut">This long sentence is clipped without ellipsis</div>
</template>

<template id="ellipsis-badge--mobile" data-name="省略号与角标 · 手机 390" data-page="safe" data-device="mobile" data-state="ellipsis-badge" data-w="390" data-h="300">
  <style>
    :host{display:block;height:100%;background:#fff;font:14px/1.4 sans-serif;color:#111}
    .card{position:relative;width:160px;margin:20px;padding:12px;border:1px solid #ddd}
    .title{display:block;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
    .clamp{display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;margin-top:8px}
    .badge{position:absolute;top:0;right:0;background:#000;color:#fff;padding:2px 6px;font-size:11px}
    .allow-a,.allow-b{margin:0;padding:4px}
    .allow-b{margin-top:-10px}
  </style>
  <div class="card">
    <div class="title">Very long legitimate title truncated with ellipsis</div>
    <div class="clamp">Line clamp content that wraps across multiple lines safely without triggering advisory warnings.</div>
    <span class="badge">NEW</span>
  </div>
  <div style="margin:20px">
    <p class="allow-a" data-allow-overlap>Allowed A</p>
    <p class="allow-b">Allowed B</p>
  </div>
</template>

<template id="overlap--mobile" data-name="重叠 · 手机 390" data-page="overlap" data-device="mobile" data-state="overlap" data-w="390" data-h="300">
  <style>:host{display:block;height:100%;background:#fff;font:16px/1.5 sans-serif} p{margin:0;height:28px} .b{margin-top:-14px}</style>
  <main><p class="a">First text line</p><p class="b">Second overlapping line</p></main>
</template>
</body>
</html>`
	file := writeFile(t, dir, "v1.html", canvasHTML)
	outDir := filepath.Join(t.TempDir(), "shots")

	out, errs, code := run("inspect", file, "--out", outDir, "--json")
	if code != 2 {
		t.Fatalf("code=%d want 2; errs=%s\nout=%s", code, errs, out)
	}
	var got InspectResult
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.Mode != "canvas" || got.TempDir || len(got.Targets) != 7 {
		t.Fatalf("unexpected header: mode=%s tempDir=%v targets=%d", got.Mode, got.TempDir, len(got.Targets))
	}

	byBlock := map[string]InspectTarget{}
	for _, tgt := range got.Targets {
		assertValidPNG(t, tgt.Screenshot)
		byBlock[tgt.Block] = tgt
	}
	if _, ok := byBlock["palette"]; ok {
		t.Fatal("default canvas inspect should skip block without data-state when design blocks exist")
	}

	assertRule := func(block, rule, severity string) {
		t.Helper()
		tgt, ok := byBlock[block]
		if !ok {
			t.Fatalf("missing target %q", block)
		}
		for _, f := range tgt.Findings {
			if f.Rule == rule && f.Severity == severity {
				return
			}
		}
		t.Errorf("block %s: expected [%s] %s, got %+v", block, severity, rule, tgt.Findings)
	}

	if len(byBlock["normal--mobile"].Findings) != 0 {
		t.Errorf("normal--mobile unexpected findings: %+v", byBlock["normal--mobile"].Findings)
	}
	if len(byBlock["ellipsis-badge--mobile"].Findings) != 0 {
		t.Errorf("ellipsis-badge--mobile unexpected findings: %+v", byBlock["ellipsis-badge--mobile"].Findings)
	}
	assertRule("overflow--mobile", RuleHorizontalOverflow, SeverityError)
	assertRule("broken-img--mobile", RuleBrokenImage, SeverityError)
	assertRule("bad-font--mobile", RuleFontFallback, SeverityError)
	assertRule("clipped--mobile", RuleTextClipped, SeverityAdvisory)
	assertRule("overlap--mobile", RuleElementOverlap, SeverityAdvisory)

	// Explicitly naming a non-design block works and exits 0 when clean.
	out2, errs2, code2 := run("inspect", file, "--block", "palette", "--json")
	if code2 != 0 {
		t.Fatalf("palette inspect code=%d errs=%s out=%s", code2, errs2, out2)
	}
	var got2 InspectResult
	if err := json.Unmarshal([]byte(out2), &got2); err != nil {
		t.Fatal(err)
	}
	if !got2.TempDir || len(got2.Targets) != 1 || got2.Targets[0].Block != "palette" {
		t.Fatalf("unexpected palette result: %+v", got2)
	}
	assertValidPNG(t, got2.Targets[0].Screenshot)
	t.Cleanup(func() { _ = os.RemoveAll(got2.OutDir) })
}

func TestInspectAdvisoryOnlyExitsZeroInRealChrome(t *testing.T) {
	requireChrome(t)
	dir := filepath.Join(t.TempDir(), "canvas")
	if _, errs, code := run("init", dir); code != 0 {
		t.Fatal(errs)
	}
	html := `<!doctype html><html><head><meta charset="utf-8"><script src="canvas.js"></script></head><body>
<template id="clip-only" data-name="仅提示" data-page="p" data-device="mobile" data-state="clip-only" data-w="390" data-h="200">
  <style>:host{display:block;height:100%;background:#fff;font:14px/1.4 sans-serif} .c{width:80px;height:20px;overflow:hidden;white-space:nowrap}</style>
  <div class="c">Too long text clipped here</div>
</template>
</body></html>`
	file := writeFile(t, dir, "v1.html", html)
	out, errs, code := run("inspect", file, "--json")
	if code != 0 {
		t.Fatalf("advisory-only should exit 0, got %d errs=%s out=%s", code, errs, out)
	}
	var got InspectResult
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(got.OutDir) })
	if got.ErrorCount != 0 || got.AdvisoryCount < 1 {
		t.Fatalf("expected 0 errors and >=1 advisory, got %+v", got)
	}
	assertValidPNG(t, got.Targets[0].Screenshot)
}

func TestInspectOrdinaryHTMLPrototypeInRealChrome(t *testing.T) {
	requireChrome(t)
	dir := t.TempDir()
	protoHTML := `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<style>body{margin:0;font:14px/1.5 sans-serif} .box{width:410px;height:100px;background:#eef}</style>
</head>
<body><div class="box">20px wider than 390px viewport</div></body>
</html>`
	proto := writeFile(t, dir, "proto.html", protoHTML)
	outDir := filepath.Join(t.TempDir(), "proto-shots")

	out, errs, code := run("inspect", proto, "--width", "390", "--height", "844", "--out", outDir, "--json")
	if code != 2 {
		t.Fatalf("code=%d want 2; errs=%s\nout=%s", code, errs, out)
	}
	var got InspectResult
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.Mode != "html" || len(got.Targets) != 1 {
		t.Fatalf("unexpected result: %+v", got)
	}
	wantPNG := filepath.Join(outDir, "proto.png")
	if got.Targets[0].Screenshot != wantPNG {
		t.Fatalf("screenshot=%q want %q", got.Targets[0].Screenshot, wantPNG)
	}
	assertValidPNG(t, wantPNG)
	found := false
	for _, f := range got.Targets[0].Findings {
		if f.Rule == RuleHorizontalOverflow && f.Severity == SeverityError {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected horizontal-overflow error, got %+v", got.Targets[0].Findings)
	}

	// Clean ordinary HTML without @font-face produces zero findings and exits 0.
	clean := writeFile(t, dir, "clean.html", `<!doctype html><html><head><meta charset="utf-8"><style>body{margin:0;padding:16px;font:14px/1.5 system-ui,sans-serif}</style></head><body><p>Clean</p></body></html>`)
	out2, errs2, code2 := run("inspect", clean, "--width", "390", "--height", "844", "--out", outDir, "--json")
	if code2 != 0 {
		t.Fatalf("clean html code=%d errs=%s out=%s", code2, errs2, out2)
	}
	var got2 InspectResult
	if err := json.Unmarshal([]byte(out2), &got2); err != nil {
		t.Fatal(err)
	}
	if got2.ErrorCount != 0 || got2.AdvisoryCount != 0 {
		t.Fatalf("clean html should have 0 findings, got %+v", got2)
	}
	assertValidPNG(t, filepath.Join(outDir, "clean.png"))
}

func TestInspectUnicodeRangeMainAndShadowInRealChrome(t *testing.T) {
	requireChrome(t)
	dir := t.TempDir()

	// 1. Ordinary HTML: @font-face with unicode-range not hit by visible text must not report font-fallback.
	htmlMiss := writeFile(t, dir, "ur-miss.html", `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<style>
@font-face {
  font-family: "DigitsOnly";
  src: url("file:///definitely-missing-digits-907.woff2") format("woff2");
  unicode-range: U+0030-0039;
}
@font-face {
  font-family: "CJKOnly";
  src: url("file:///definitely-missing-cjk-907.woff2") format("woff2");
  unicode-range: U+4E00-9FFF;
}
body { margin: 0; padding: 16px; font-size: 16px; }
.digits { font-family: "DigitsOnly", sans-serif; }
.cjk { font-family: "CJKOnly", sans-serif; }
.mixed { font-family: "DigitsOnly", sans-serif; }
.mixed .num { font-family: sans-serif; }
</style>
</head>
<body>
  <p class="digits">Orders</p>
  <p class="cjk">Summary Report</p>
  <p class="mixed">Orders <span class="num">42</span></p>
</body>
</html>`)
	outDir := filepath.Join(t.TempDir(), "ur-shots")
	out, errs, code := run("inspect", htmlMiss, "--width", "390", "--height", "300", "--out", outDir, "--json")
	if code != 0 {
		t.Fatalf("ordinary html unicode-range miss: code=%d want 0; errs=%s\nout=%s", code, errs, out)
	}
	var resMiss InspectResult
	if err := json.Unmarshal([]byte(out), &resMiss); err != nil {
		t.Fatal(err)
	}
	if resMiss.ErrorCount != 0 {
		t.Fatalf("ordinary html unicode-range miss should have 0 errors, got %+v", resMiss.Targets[0].Findings)
	}

	// 2. Ordinary HTML: visible text intersects unicode-range and font fails to load -> error, exit 2.
	htmlHit := writeFile(t, dir, "ur-hit.html", `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<style>
@font-face {
  font-family: "DigitsOnly";
  src: url("file:///definitely-missing-digits-907.woff2") format("woff2");
  unicode-range: U+0030-0039;
}
body { margin: 0; padding: 16px; font-family: "DigitsOnly", sans-serif; font-size: 16px; }
</style>
</head>
<body><p>Orders 42</p></body>
</html>`)
	out, errs, code = run("inspect", htmlHit, "--width", "390", "--height", "300", "--out", outDir, "--json")
	if code != 2 {
		t.Fatalf("ordinary html unicode-range hit: code=%d want 2; errs=%s\nout=%s", code, errs, out)
	}
	var resHit InspectResult
	if err := json.Unmarshal([]byte(out), &resHit); err != nil {
		t.Fatal(err)
	}
	hasFontErr := func(findings []InspectFinding) bool {
		for _, f := range findings {
			if f.Rule == RuleFontFallback && f.Severity == SeverityError {
				return true
			}
		}
		return false
	}
	if !hasFontErr(resHit.Targets[0].Findings) {
		t.Fatalf("ordinary html unicode-range hit expected font-fallback error, got %+v", resHit.Targets[0].Findings)
	}

	// 3. Canvas: both <head> and Shadow DOM @font-face with unicode-range (including wildcard syntax).
	canvasDir := filepath.Join(t.TempDir(), "canvas")
	if _, errs, code := run("init", canvasDir); code != 0 {
		t.Fatal(errs)
	}
	canvasHTML := `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<style>
@font-face {
  font-family: "HeadDigits";
  src: url("file:///definitely-missing-head-digits-907.woff2") format("woff2");
  unicode-range: U+0030-0039;
}
@font-face {
  font-family: "HeadCJK";
  src: url("file:///definitely-missing-head-cjk-907.woff2") format("woff2");
  unicode-range: U+4E00-9FFF;
}
</style>
<script src="canvas.js"></script>
</head>
<body>
<template id="head-miss" data-name="head miss" data-page="p" data-device="mobile" data-state="head-miss" data-w="390" data-h="200">
  <style>:host{display:block;height:100%;background:#fff} p{font-family:"HeadDigits",sans-serif;margin:16px} .c{font-family:"HeadCJK",sans-serif}</style>
  <p>Orders</p>
  <p class="c">Orders</p>
</template>
<template id="head-hit" data-name="head hit" data-page="p" data-device="mobile" data-state="head-hit" data-w="390" data-h="200">
  <style>:host{display:block;height:100%;background:#fff} p{font-family:"HeadCJK",sans-serif;margin:16px}</style>
  <p>订单</p>
</template>
<template id="shadow-miss" data-name="shadow miss" data-page="p" data-device="mobile" data-state="shadow-miss" data-w="390" data-h="200">
  <style>
    :host{display:block;height:100%;background:#fff}
    @font-face {
      font-family: "ShadowDigits";
      src: url("file:///definitely-missing-shadow-digits-907.woff2") format("woff2");
      unicode-range: U+0030-0039;
    }
    @font-face {
      font-family: "ShadowWild";
      src: url("file:///definitely-missing-shadow-wild-907.woff2") format("woff2");
      unicode-range: U+4E??;
    }
    p{font-family:"ShadowDigits",sans-serif;margin:16px}
    .w{font-family:"ShadowWild",sans-serif}
  </style>
  <p>Orders</p>
  <p class="w">Hello</p>
</template>
<template id="shadow-hit" data-name="shadow hit" data-page="p" data-device="mobile" data-state="shadow-hit" data-w="390" data-h="200">
  <style>
    :host{display:block;height:100%;background:#fff}
    @font-face {
      font-family: "ShadowDigits";
      src: url("file:///definitely-missing-shadow-digits-907.woff2") format("woff2");
      unicode-range: U+0030-0039;
    }
    p{font-family:"ShadowDigits",sans-serif;margin:16px}
  </style>
  <p>Total 7</p>
</template>
<template id="shadow-wild-hit" data-name="shadow wild hit" data-page="p" data-device="mobile" data-state="shadow-wild-hit" data-w="390" data-h="200">
  <style>
    :host{display:block;height:100%;background:#fff}
    @font-face {
      font-family: "ShadowWild";
      src: url("file:///definitely-missing-shadow-wild-907.woff2") format("woff2");
      unicode-range: U+4E??;
    }
    p{font-family:"ShadowWild",sans-serif;margin:16px}
  </style>
  <p>&#x4E00;</p>
</template>
</body>
</html>`
	canvasFile := writeFile(t, canvasDir, "v1.html", canvasHTML)

	for _, blk := range []string{"head-miss", "shadow-miss"} {
		out, errs, code := run("inspect", canvasFile, "--block", blk, "--out", outDir, "--json")
		if code != 0 {
			t.Errorf("block %s: code=%d want 0; errs=%s\nout=%s", blk, code, errs, out)
		}
	}

	for _, blk := range []string{"head-hit", "shadow-hit", "shadow-wild-hit"} {
		out, errs, code := run("inspect", canvasFile, "--block", blk, "--out", outDir, "--json")
		if code != 2 {
			t.Errorf("block %s: code=%d want 2; errs=%s\nout=%s", blk, code, errs, out)
			continue
		}
		var res InspectResult
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Errorf("block %s invalid json: %v", blk, err)
			continue
		}
		if len(res.Targets) != 1 || !hasFontErr(res.Targets[0].Findings) {
			t.Errorf("block %s expected font-fallback error, got %+v", blk, res.Targets)
		}
	}
}
