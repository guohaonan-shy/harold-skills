package lint

import (
	"strings"
	"testing"
)

// A new canvas is a page that loads the canvas script and draws each design as a <template> block. These tests
// hold the three things design lint does for it: the window-reading styles a block must not use, the block labels,
// and the existing rules run one block at a time.

func newCanvas(blocks ...string) string {
	return "<!doctype html>\n<html><head><script src=\"canvas.js\" defer></script></head><body>\n" +
		strings.Join(blocks, "\n") + "\n</body></html>\n"
}

const loginMobile = `<template id="login--mobile" data-name="Login · mobile 390 · default" data-page="login" data-device="mobile" data-state="login" data-w="390" data-h="844">`

func findingsOf(fs []Finding, id string) []Finding {
	var out []Finding
	for _, f := range fs {
		if f.ID == id {
			out = append(out, f)
		}
	}
	return out
}

// spec test 7: window-reading styles in a block, a block missing data-device → one P0 each, naming the block, exit 2
func TestANewCanvasBlockThatReadsTheWindowOrMissesALabelIsP0WithTheBlockID(t *testing.T) {
	html := newCanvas(
		loginMobile+`<style>@media (max-width: 600px) { .a { padding: 8px } } .hero { height: 100vh } .bar { position: fixed; bottom: 0 }</style><div class="hero">Sign in</div></template>`,
		`<template id="login--desktop" data-name="Login · desktop 1440" data-page="login" data-state="login" data-w="1440"><p>Sign in</p></template>`,
	)
	root := t.TempDir()
	file := put(t, root, "docs/design/tmp/demo/canvas/v1.html", html)
	fs := Lint(html, file)
	for _, id := range []string{"canvas-media-query", "canvas-viewport-unit", "canvas-fixed-position"} {
		got := findingsOf(fs, id)
		if len(got) != 1 || got[0].Severity != "P0" || got[0].Block != "login--mobile" {
			t.Errorf("%s: %+v", id, got)
		}
	}
	if got := findingsOf(fs, "canvas-viewport-unit"); len(got) != 1 || got[0].Detail != "100vh" || got[0].Line != 3 {
		t.Errorf("the finding quotes the whole length and its line: %+v", got)
	}
	unlabeled := findingsOf(fs, "canvas-block-unlabeled")
	if len(unlabeled) != 1 || unlabeled[0].Severity != "P0" || unlabeled[0].Block != "login--desktop" || !strings.Contains(unlabeled[0].Detail, "data-device") {
		t.Errorf("unlabeled: %+v", unlabeled)
	}
	out, _, code := execute("", file)
	if code != 2 || !strings.Contains(out, "[canvas-media-query] block login--mobile:") || !strings.Contains(out, "[canvas-block-unlabeled] block login--desktop:") {
		t.Fatal(code, out)
	}
}

func TestTheSameStylesOnAnOldCanvasAreLintedExactlyAsBefore(t *testing.T) {
	// no canvas.js: the old canvas, where none of these was ever a finding
	html := `<!doctype html><style>@media (max-width: 600px) { .a { padding: 8px } } .hero { height: 100vh } .bar { position: fixed; bottom: 0 } @media (prefers-color-scheme: dark) { .a { color: #eee } }</style><div class="hero">Sign in</div>`
	root := t.TempDir()
	out, _, code := execute("", put(t, root, "docs/design/tmp/demo/canvas/v1.html", html))
	if code != 0 || out != "design-lint: clean ✓\n" {
		t.Fatal(code, out)
	}
}

func TestPrefersReducedMotionIsNotAWindowQuery(t *testing.T) {
	html := newCanvas(loginMobile + `<style>.a{transition: opacity .2s} @media (prefers-reduced-motion: reduce) { .a { transition: none } }</style><script>const still = matchMedia('(prefers-reduced-motion: reduce)').matches</script><p class="a">Sign in</p></template>`)
	if fs := Lint(html, ""); len(fs) != 0 {
		t.Fatalf("%+v", fs)
	}
}

func TestEveryWindowReadingFormIsCaught(t *testing.T) {
	cases := map[string]string{
		"canvas-media-query":        `<style>@media screen and (min-width: 768px) { .a { gap: 4px } }</style>`,
		"canvas-viewport-unit":      `<div style="min-height: 50dvh">x</div>`,
		"canvas-fixed-position":     `<div style="position:fixed">x</div>`,
		"canvas-window-size-script": `<script>const w = window.innerWidth</script>`,
		"canvas-color-scheme":       `<style>@media (prefers-color-scheme: dark) { .a { color: #eee } }</style>`,
	}
	for id, body := range cases {
		fs := Lint(newCanvas(loginMobile+body+`</template>`), "")
		got := findingsOf(fs, id)
		if len(got) != 1 || got[0].Severity != "P0" {
			t.Errorf("%s on %s: %+v", id, body, fs)
		}
	}
	// each viewport unit variant counts
	for _, unit := range []string{"vw", "vh", "svh", "lvh", "dvw", "vmin", "vmax", "svmin", "dvmax"} {
		fs := Lint(newCanvas(loginMobile+`<style>.a{width:10`+unit+`}</style></template>`), "")
		if len(findingsOf(fs, "canvas-viewport-unit")) != 1 {
			t.Errorf("%s not caught: %+v", unit, fs)
		}
	}
	// a url() is not a length, a media type alone does not read the window size
	if fs := Lint(newCanvas(loginMobile+`<style>.a{background:url(data:image/png;base64,AB3vh+)} @media print { .a { color: #222 } }</style></template>`), ""); len(fs) != 0 {
		t.Errorf("%+v", fs)
	}
	// the colour scheme read from a script is the same problem
	fs := Lint(newCanvas(loginMobile+`<script>matchMedia("(prefers-color-scheme: dark)")</script></template>`), "")
	if len(findingsOf(fs, "canvas-color-scheme")) != 1 || len(findingsOf(fs, "canvas-window-size-script")) != 0 {
		t.Errorf("%+v", fs)
	}
}

// canvas.js drops the scripts inside a block and runs the one the page attaches with taste.setup('<block id>', …):
// that script is the block's, so its window read is reported on that block; a page script attached to no block is
// reported on the page
func TestAScriptThePageAttachesToABlockIsCheckedAsThatBlocks(t *testing.T) {
	html := newCanvas(
		loginMobile+`<p>x</p></template>`,
		`<template id="note" data-w="390"><p>y</p></template>`,
		`<script>
  taste.setup('note', (root) => {
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) return
    root.querySelector('p').style.height = '100vh' // "taste.setup('login--mobile'" in a string is not a call
  })
  taste.setup('login--mobile', (root) => { const f = () => root.firstElementChild.style.width = window.innerWidth + 'px'; f(); return () => {} })
  addEventListener('resize', () => console.log(document.documentElement.clientWidth))
</script>`,
		`<script src="https://example.com/vendor.js?w=innerWidth"></script>`,
	)
	fs := Lint(html, "")
	byBlock := map[string][]string{}
	for _, f := range fs {
		byBlock[f.Block] = append(byBlock[f.Block], f.ID)
	}
	if len(fs) != 3 || len(byBlock["note"]) != 1 || byBlock["note"][0] != "canvas-viewport-unit" ||
		len(byBlock["login--mobile"]) != 1 || byBlock["login--mobile"][0] != "canvas-window-size-script" ||
		len(byBlock[""]) != 1 || byBlock[""][0] != "canvas-window-size-script" {
		t.Fatalf("%+v", fs)
	}
	// the block's own script and its attached one reading the window is still one finding on the block
	twice := newCanvas(loginMobile+`<script>innerHeight</script></template>`, `<script>taste.setup('login--mobile', () => innerWidth)</script>`)
	if got := findingsOf(Lint(twice, ""), "canvas-window-size-script"); len(got) != 1 || got[0].Block != "login--mobile" {
		t.Fatalf("%+v", got)
	}
	// an old canvas is linted as before: its scripts get no window rule
	for _, f := range Lint(`<!doctype html><script>taste.setup('a', () => innerWidth)</script><p>x</p>`, "") {
		if strings.HasPrefix(f.ID, "canvas-") {
			t.Errorf("old canvas got a window finding: %+v", f)
		}
	}
}

// HTML lets an inline style be single-quoted or bare; the window read is the same
func TestAnInlineStyleInSingleQuotesOrBareIsCheckedLikeADoubleQuotedOne(t *testing.T) {
	for _, body := range []string{`<main style='height:100vh'>x</main>`, `<main style=height:100vh>x</main>`, `<div style='position: fixed'>x</div>`} {
		fs := Lint(newCanvas(loginMobile+body+`</template>`), "")
		if len(fs) != 1 || fs[0].Severity != "P0" || fs[0].Block != "login--mobile" {
			t.Errorf("%s: %+v", body, fs)
		}
	}
	// a data-* attribute that ends in "style" is not the style attribute
	if fs := Lint(newCanvas(loginMobile+`<div data-style='100vh'>x</div></template>`), ""); len(fs) != 0 {
		t.Errorf("%+v", fs)
	}
	// the window rules stay new-canvas only: an old canvas with the same inline style gets none of them
	for _, f := range Lint(`<!doctype html><main style='height:100vh'>x</main>`, "") {
		if strings.HasPrefix(f.ID, "canvas-") {
			t.Errorf("old canvas got a window finding: %+v", f)
		}
	}
}

// a range query names the width on either side, or between two values
func TestARangeMediaQueryWithTheValueOnTheLeftOrOnBothSidesIsAWindowQuery(t *testing.T) {
	for _, q := range []string{"(600px >= width)", "(400px < width < 600px)", "(30em <= height)", "screen and (width > 600px)"} {
		fs := Lint(newCanvas(loginMobile+`<style>@media `+q+` { .a { gap: 4px } }</style></template>`), "")
		if len(findingsOf(fs, "canvas-media-query")) != 1 {
			t.Errorf("%s: %+v", q, fs)
		}
	}
	// the value after a colon is not a feature: reduced motion stays fine, a dark scheme stays the colour rule
	if fs := Lint(newCanvas(loginMobile+`<style>@media (prefers-reduced-motion: reduce) { .a { transition: none } }</style></template>`), ""); len(fs) != 0 {
		t.Errorf("%+v", fs)
	}
	fs := Lint(newCanvas(loginMobile+`<script>matchMedia('(500px < width)')</script></template>`), "")
	if len(findingsOf(fs, "canvas-window-size-script")) != 1 {
		t.Errorf("%+v", fs)
	}
}

func TestALocalStylesheetABlockLinksIsCheckedAndTheFindingNamesTheFileAndTheBlock(t *testing.T) {
	root := t.TempDir()
	put(t, root, "docs/design/tmp/demo/canvas/assets/blocks.css", ".page {\n  width: 100vw;\n}\n")
	html := newCanvas(loginMobile + `<link rel="stylesheet" href="assets/blocks.css"><link rel="stylesheet" href="https://fonts.example.com/x.css"><p>Sign in</p></template>`)
	file := put(t, root, "docs/design/tmp/demo/canvas/v1.html", html)
	got := findingsOf(Lint(html, file), "canvas-viewport-unit")
	if len(got) != 1 || got[0].Block != "login--mobile" || !strings.Contains(got[0].Detail, "100vw in assets/blocks.css") || !strings.Contains(got[0].Detail, "line 2") {
		t.Fatalf("%+v", got)
	}
}

func TestEachBlockLabelMistakeIsOneFinding(t *testing.T) {
	html := newCanvas(
		loginMobile+`<p>a</p></template>`,
		`<template id="login--mobile" data-name="Login again" data-page="login" data-device="mobile" data-state="login-error" data-w="390"><p>b</p></template>`,
		`<template id="login--watch" data-name="Login · watch" data-page="login" data-device="watch" data-state="login" data-w="200"><p>c</p></template>`,
		`<template id="login--tablet" data-name="Login · tablet" data-page="login" data-device="tablet" data-state="login"><p>d</p></template>`,
		`<template id="login--desktop" data-page="login" data-device="desktop" data-state="login" data-w="1440"><p>e</p></template>`,
	)
	fs := Lint(html, "")
	want := map[string]string{
		"canvas-id-duplicate":    "login--mobile",
		"canvas-device-invalid":  "login--watch",
		"canvas-width-missing":   "login--tablet",
		"canvas-name-missing":    "login--desktop",
		"canvas-block-unlabeled": "",
	}
	for id, block := range want {
		got := findingsOf(fs, id)
		if block == "" {
			if len(got) != 0 {
				t.Errorf("%s: %+v", id, got)
			}
			continue
		}
		if len(got) != 1 || got[0].Block != block || got[0].Severity != "P0" {
			t.Errorf("%s: %+v", id, got)
		}
	}
}

// A ">" inside a quoted attribute value (a block name like "Login > form") is part of the value, not the end of the tag.
func TestAQuotedGreaterThanInATagDoesNotEndIt(t *testing.T) {
	html := newCanvas(
		`<template id="a--m" data-name="登录页 > 登录框 · 手机 390 · 默认" data-page="login" data-state="a" data-w="390"><p>a</p></template>`,
		`<template id="b--w" data-name='Login > form · watch' data-page="login" data-device="watch" data-state="b" data-w="200"><p>b</p></template>`,
		`<template id="c--m" data-name="Login > form · mobile 390" data-page="login" data-device="mobile" data-state="c" data-w="390"><style>.x { height: 100vh }</style><link rel="stylesheet" title="a > b" href="block.css"><script data-note="a > b">innerWidth</script><p>c</p></template>`,
	)
	root := t.TempDir()
	put(t, root, "canvas/block.css", ".y { width: 100vw }")
	file := put(t, root, "canvas/v1.html", html)
	fs := Lint(html, file)
	if got := findingsOf(fs, "canvas-block-unlabeled"); len(got) != 1 || got[0].Block != "a--m" || !strings.Contains(got[0].Detail, "data-device") {
		t.Errorf("unlabeled: %+v", got)
	}
	if got := findingsOf(fs, "canvas-device-invalid"); len(got) != 1 || got[0].Block != "b--w" {
		t.Errorf("device: %+v", got)
	}
	if got := findingsOf(fs, "canvas-viewport-unit"); len(got) != 2 {
		t.Errorf("the block's own style and the stylesheet its link names: %+v", got)
	}
	if got := findingsOf(fs, "canvas-window-size-script"); len(got) != 1 || got[0].Block != "c--m" || got[0].Detail != "innerWidth" {
		t.Errorf("script: %+v", got)
	}
	if !isNewCanvas(`<script data-note="a > b" src="canvas.js"></script>`) {
		t.Error("a canvas script with a quoted > before src is still the canvas script")
	}
}

func TestABlockWithNoneOfTheThreeLabelsIsNotADesignAndIsNotUnlabeled(t *testing.T) {
	html := newCanvas(`<template id="palette" data-name="Palette"><div style="background:#0f766e">Teal</div></template>`, `<template id="notes"><p>Variant notes</p></template>`)
	if fs := Lint(html, ""); len(fs) != 0 {
		t.Fatalf("%+v", fs)
	}
}

// A comment is not markup: markup between such a comment and the first block is still the page's, and a page that
// only names canvas.js in a comment does not load it.
func TestATemplateNamedInAnHTMLCommentIsNotABlock(t *testing.T) {
	fs := Lint(newCanvas(`<!-- one <template> per design -->`, `<style>h1{background-clip:text}</style>`, loginMobile+`<p>x</p></template>`), "")
	if len(findingsOf(fs, "gradient-text")) != 1 {
		t.Errorf("%+v", fs)
	}
	if isNewCanvas(`<!-- <script src="canvas.js"></script> --><p>x</p>`) {
		t.Error("a commented-out canvas script made the page a new canvas")
	}
}

func TestTheEyebrowQuotaIsCountedPerBlockNotAcrossThePage(t *testing.T) {
	block := func(id string) string {
		return `<template id="` + id + `" data-name="` + id + `" data-page="home" data-device="mobile" data-state="` + id + `" data-w="390"><section><span class="uppercase tracking-wide">New</span><h1>Plan the week</h1></section></template>`
	}
	html := newCanvas(block("a"), block("b"), block("c"), block("d"))
	if got := findingsOf(Lint(html, ""), "eyebrow-overuse"); len(got) != 0 {
		t.Fatalf("one eyebrow per block was summed across the page: %+v", got)
	}
}

func TestALabelForAnotherBlocksInputDoesNotCountAndTheFindingIsOnTheBlockMissingIt(t *testing.T) {
	html := newCanvas(
		`<template id="signup" data-name="Signup" data-page="signup" data-device="mobile" data-state="signup" data-w="390"><input id="email" placeholder="you@example.com"></template>`,
		`<template id="signin" data-name="Signin" data-page="signin" data-device="mobile" data-state="signin" data-w="390"><label for="email">Email</label><input id="email" placeholder="you@example.com"></template>`,
	)
	got := findingsOf(Lint(html, ""), "placeholder-only-label")
	if len(got) != 1 || got[0].Block != "signup" {
		t.Fatalf("%+v", got)
	}
}

func TestTheSameRuleInOneBlockIsReportedOnceWithItsLineInTheCanvasFile(t *testing.T) {
	html := newCanvas(loginMobile + "\n<p>🚀 one</p>\n<p>🎉 two</p>\n<p>✨ three</p></template>")
	got := findingsOf(Lint(html, ""), "emoji-icon")
	if len(got) != 1 || got[0].Block != "login--mobile" {
		t.Fatalf("%+v", got)
	}
	got = findingsOf(Lint(newCanvas(loginMobile+"\n\n<button>OK</button></template>"), ""), "weak-cta-label")
	if len(got) != 1 || got[0].Line != 5 {
		t.Fatalf("line should be the button's line in the canvas file (5): %+v", got)
	}
}

func TestTheHookBlocksANewCanvasToo(t *testing.T) {
	root := t.TempDir()
	file := put(t, root, "docs/design/tmp/demo/canvas/v2.html", newCanvas(loginMobile+`<style>.a{height:100vh}</style></template>`))
	_, errs, code := execute(event(file), "--hook")
	if code != 2 || !strings.Contains(errs, "canvas-viewport-unit") || !strings.Contains(errs, "login--mobile") {
		t.Fatal(code, errs)
	}
}

func TestJSONCarriesTheBlockOnlyForANewCanvas(t *testing.T) {
	root := t.TempDir()
	out, _, _ := execute("", "--json", put(t, root, "v1.html", newCanvas(loginMobile+`<style>.a{height:100vh}</style></template>`)))
	if !strings.Contains(out, `"block": "login--mobile"`) {
		t.Fatal(out)
	}
	if out, _, _ := execute("", "--json", put(t, root, "old.html", `<p>🚀</p>`)); strings.Contains(out, `"block"`) {
		t.Fatal(out)
	}
}

func TestDocsDesignLibraryIsNoLongerWatchedByTheHook(t *testing.T) {
	dir := "/x/" + homeProject + "/docs/design/library"
	if IsCanvas(dir + "/v1.html") {
		t.Fatal("docs/design/library/ is retired and must not be watched by the hook")
	}
	root := t.TempDir()
	labeled := `<template id="Button" data-name="Button" data-state="default"><button>Go</button></template>`
	file := put(t, root, homeProject+"/docs/design/library/v1.html", newCanvas(labeled))
	if _, errs, code := execute(event(file), "--hook"); code != 0 || errs != "" {
		t.Fatalf("hook should ignore retired docs/design/library/, got exit %d: %s", code, errs)
	}
}

func TestNestedTemplateBlocksKeepOuterBoundaryForLint(t *testing.T) {
	outer := strings.Join([]string{
		`<template id="list--desktop" data-name="List · desktop 1440 · default" data-page="list" data-device="desktop" data-state="default" data-w="1440">`,
		`  <ul id="rows"></ul>`,
		`  <template id="row-tpl"><li><template><span style="position:fixed">Cell</span></template></li></template>`,
		`  <style>.after-row { height: 100vh; }</style>`,
		`  <footer class="after">After row</footer>`,
		`</template>`,
	}, "\n")
	html := newCanvas(outer)

	spans := TemplateBlockSpans(html)
	if len(spans) != 1 {
		t.Fatalf("want 1 top-level span, got %d: %+v", len(spans), spans)
	}
	if got := html[spans[0].Start:spans[0].End]; got != outer {
		t.Fatalf("outer span truncated:\nwant:\n%s\ngot:\n%s", outer, got)
	}
	fs := Lint(html, "")
	for _, id := range []string{"canvas-fixed-position", "canvas-viewport-unit"} {
		got := findingsOf(fs, id)
		if len(got) != 1 || got[0].Block != "list--desktop" || got[0].Severity != "P0" {
			t.Errorf("%s: want 1 P0 on list--desktop, got %+v", id, got)
		}
	}
	if got := findingsOf(fs, "canvas-viewport-unit"); len(got) == 1 && got[0].Line != 6 {
		t.Errorf("want line 6 for 100vh after inner template, got %+v", got)
	}

	stray := newCanvas(`</template>`, `<template-card><p>not a template</p></template-card>`, loginMobile+`<p>ok</p></template>`)
	if got := TemplateBlockSpans(stray); len(got) != 1 || got[0].ID != "login--mobile" {
		t.Fatalf("stray/custom element confused spans: %+v", got)
	}
	unclosed := newCanvas(`<template id="outer"><template id="inner"><p>x</p></template>`)
	if got := TemplateBlockSpans(unclosed); len(got) != 0 {
		t.Fatalf("unclosed outer should not match inner close: %+v", got)
	}
}

func TestTemplateSpansSkipsScriptBodiesAndQuotedAttributes(t *testing.T) {
	realBlock := `<template id="real--mobile" data-name="Real · mobile 390 · default" data-page="real" data-device="mobile" data-state="default" data-w="390" data-doc="<template id='attr-inner'></template>">` +
		`<div title="</template>">ok</div>` +
		`<script>const s = "</template><template id='script-inner'>";</script>` +
		`<style>.tail { height: 100vh; }</style>` +
		`</template>`
	html := strings.Join([]string{
		`<!doctype html>`,
		`<html><head><script src="canvas.js"></script></head><body>`,
		`<script data-note="a > b">const fake = '<template id="fake-script"><p>x</p></template>';</script>`,
		`<SCRIPT>const fake2 = "<template id=\"fake-upper\"></template>";</SCRIPT>`,
		`<div data-doc='<template id="fake-attr"></template>' title="</template>"><p>1 < 2</p></div>`,
		`<img alt="a > <template id='fake-img'></template>" src="x.png">`,
		realBlock,
		`</body></html>`,
	}, "\n")

	spans := TemplateBlockSpans(html)
	if len(spans) != 1 || spans[0].ID != "real--mobile" {
		t.Fatalf("want only real--mobile, got %+v", spans)
	}
	if got := html[spans[0].Start:spans[0].End]; got != realBlock {
		t.Fatalf("real block span mismatch:\nwant:\n%s\ngot:\n%s", realBlock, got)
	}
	got := findingsOf(Lint(html, ""), "canvas-viewport-unit")
	if len(got) != 1 || got[0].Block != "real--mobile" {
		t.Fatalf("want 1 canvas-viewport-unit on real--mobile after script, got %+v", got)
	}
}

func TestIsNewCanvasMatchesOnlyRealSrcCanvasJS(t *testing.T) {
	positives := []string{
		`<script src="canvas.js"></script>`,
		`<script defer src="./canvas.js?v=2"></script>`,
		`<script src='assets/canvas.js#init'></script>`,
		`<script src="https://example.com/shared/canvas.js"></script>`,
		`<script data-note="a > b" src="canvas.js"></script>`,
		`<script src=canvas.js></script>`,
		`<script src=canvas.js/>`,
		`<script src=dir/canvas.js></script>`,
		`<script src=assets/canvas.js?v=2></script>`,
		`<script src=assets/canvas.js#init></script>`,
		`<script type="module"` + "\n" + `src="a/b/canvas.js"></script>`,
	}
	for _, s := range positives {
		if !IsNewCanvas(s) {
			t.Errorf("expected IsNewCanvas(%q) = true, got false", s)
		}
	}

	negatives := []string{
		`<script data-src="canvas.js"></script>`,
		`<script x-src="canvas.js"></script>`,
		`<script src="other.js" data-src="canvas.js"></script>`,
		`<script data-note="src=canvas.js" src="other.js"></script>`,
		`<script src="other.js" src="canvas.js"></script>`,
		`<script src="signature-canvas.js"></script>`,
		`<script src=signature-canvas.js></script>`,
		`<script src="assets/my-canvas.js"></script>`,
		`<script src="my_canvas.js"></script>`,
		`<script src="canvas.json"></script>`,
		`<script src="canvas.js.map"></script>`,
		`<script src="canvas.js-v2"></script>`,
		`<script src="other.js?ref=/canvas.js"></script>`,
		`<script src=other.js?ref=/canvas.js></script>`,
		`<script src="other.js#a/canvas.js"></script>`,
		`<script src="dir/canvas.js/sub.js"></script>`,
		`<script src=dir/canvas.js/sub.js></script>`,
		`<script src=canvas.js/sub.js></script>`,
		`<script src=canvas.js/ ></script>`,
		`<script src=foo=canvas.js></script>`,
		`<script-custom src="canvas.js"></script-custom>`,
		`<script>const demo = '<script src="canvas.js"><\/script>';</script>`,
		`<textarea><script src="canvas.js"></script></textarea>`,
		`<style>/* <script src="canvas.js"></script> */</style>`,
		`<title><script src="canvas.js"></script></title>`,
		`<div data-x='<script src="canvas.js"></script>'></div>`,
	}
	for _, s := range negatives {
		if IsNewCanvas(s) {
			t.Errorf("expected IsNewCanvas(%q) = false, got true", s)
		}
	}
}

func TestSetupCallsSkipsRegexLiteralParentheses(t *testing.T) {
	blockA := `<template id="a--m" data-name="A" data-page="a" data-device="mobile" data-state="a" data-w="390"><p>a</p></template>`
	blockB := `<template id="b--m" data-name="B" data-page="b" data-device="mobile" data-state="b" data-w="390"><p>b</p></template>`

	cases := []struct {
		name string
		js   string
	}{
		{
			name: "escaped open paren",
			js:   `taste.setup('a--m', (root) => { const re = /\(/; return re; }); taste.setup('b--m', (root) => { root.style.height = '100vh'; });`,
		},
		{
			name: "unescaped close paren",
			js:   `taste.setup('a--m', (root) => { const re = /)/; return re; }); taste.setup('b--m', (root) => { root.style.height = '100vh'; });`,
		},
		{
			name: "slash and parens in char class",
			js:   `taste.setup('a--m', (root) => { const re = /[(/)]/; return re; }); taste.setup('b--m', (root) => { root.style.height = '100vh'; });`,
		},
		{
			name: "regex after return keyword",
			js:   `taste.setup('a--m', (root) => { return /(/g.test(root.textContent); }); taste.setup('b--m', (root) => { root.style.height = '100vh'; });`,
		},
		{
			name: "regex after if condition",
			js:   `taste.setup('a--m', (root) => { if (root) /)/.test(root.textContent); }); taste.setup('b--m', (root) => { root.style.height = '100vh'; });`,
		},
		{
			name: "division not mistaken for regex",
			js:   `taste.setup('a--m', (root) => { const x = w / 2; }); taste.setup('b--m', (root) => { const y = h / 2; root.style.height = '100vh'; });`,
		},
		{
			name: "fake setup inside regex outside call",
			js:   `const r = /taste.setup('fake', (/g; taste.setup('a--m', (root) => { return r; }); taste.setup('b--m', (root) => { root.style.height = '100vh'; });`,
		},
		{
			name: "spread regex with escaped open paren",
			js:   `taste.setup('a--m', (root) => { const arr = [.../\(/]; return arr; }); taste.setup('b--m', (root) => { root.style.height = '100vh'; });`,
		},
		{
			name: "spread regex with whitespace and close paren",
			js:   `taste.setup('a--m', (root) => { fn(... /)/g); }); taste.setup('b--m', (root) => { root.style.height = '100vh'; });`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			html := newCanvas(blockA, blockB, `<script>`+tc.js+`</script>`)
			spans := PageSetupSpans(html)
			if len(spans) != 2 || spans[0].ID != "a--m" || spans[1].ID != "b--m" {
				t.Fatalf("want [a--m, b--m], got %+v", spans)
			}
			if callA := html[spans[0].Start:spans[0].End]; !strings.HasSuffix(callA, "})") {
				t.Fatalf("a--m span truncated inside regex: %q", callA)
			}
			got := findingsOf(Lint(html, ""), "canvas-viewport-unit")
			if len(got) != 1 || got[0].Block != "b--m" {
				t.Fatalf("want canvas-viewport-unit on b--m, got %+v", got)
			}
		})
	}
}

func TestTemplateSpansSkipsRawTextElementBodies(t *testing.T) {
	realBlock := strings.Join([]string{
		`<template id="editor--mobile" data-name="Editor · mobile 390 · default" data-page="editor" data-device="mobile" data-state="default" data-w="390">`,
		`  <textarea placeholder="a > b"></template><template id="fake-in-textarea"></template></textarea>`,
		`  <style>.x::after { content: "</template><template id='fake-in-style'>"; } .tail { height: 100vh; }</style>`,
		`  <title>Example <template id="fake-in-title"></template></title>`,
		`</template>`,
	}, "\n")
	html := strings.Join([]string{
		`<!doctype html>`,
		`<html><head>`,
		`<script src="canvas.js"></script>`,
		`<title>Docs <template id="head-title-fake"></template></title>`,
		`<style>/* <template id="head-style-fake"></template> */</style>`,
		`</head><body>`,
		`<textarea><template id="outside-textarea-fake"></template></textarea>`,
		`<TEXTAREA></template></TEXTAREA>`,
		realBlock,
		`</body></html>`,
	}, "\n")

	spans := TemplateBlockSpans(html)
	if len(spans) != 1 || spans[0].ID != "editor--mobile" {
		t.Fatalf("want only editor--mobile, got %+v", spans)
	}
	if got := html[spans[0].Start:spans[0].End]; got != realBlock {
		t.Fatalf("block span mismatch:\nwant:\n%s\ngot:\n%s", realBlock, got)
	}
	got := findingsOf(Lint(html, ""), "canvas-viewport-unit")
	if len(got) != 1 || got[0].Block != "editor--mobile" {
		t.Fatalf("want 1 canvas-viewport-unit on editor--mobile, got %+v", got)
	}
}

func TestGlobalSetupCallsAndRealSrcFiltering(t *testing.T) {
	blockA := `<template id="a--m" data-name="A" data-page="a" data-device="mobile" data-state="a" data-w="390"><p>a</p></template>`
	blockB := `<template id="b--m" data-name="B" data-page="b" data-device="mobile" data-state="b" data-w="390"><p>b</p></template>`
	blockC := `<template id="c--m" data-name="C" data-page="c" data-device="mobile" data-state="c" data-w="390"><p>c</p></template>`
	blockD := `<template id="d--m" data-name="D" data-page="d" data-device="mobile" data-state="d" data-w="390"><p>d</p></template>`

	html := newCanvas(
		blockA, blockB, blockC, blockD,
		`<script data-src="vendor.js">window.taste.setup('a--m', (root) => { root.style.height = '100vh'; });</script>`,
		`<script data-note="src=vendor.js">globalThis.taste.setup('b--m', (root) => { root.style.height = '100vh'; });</script>`,
		`<script>foo.taste.setup('c--m', () => {}); foo.window.taste.setup('c--m', () => {});</script>`,
		`<script src="vendor.js">taste.setup('c--m', (root) => { root.style.height = '100vh'; });</script>`,
		`<script src="vendor.js" data-src="other.js">window.taste.setup('d--m', (root) => { root.style.height = '100vh'; });</script>`,
		`<textarea><script>taste.setup('c--m', () => {});</script></textarea>`,
	)

	spans := PageSetupSpans(html)
	if len(spans) != 2 || spans[0].ID != "a--m" || spans[1].ID != "b--m" {
		t.Fatalf("want [a--m, b--m], got %+v", spans)
	}
	if !strings.HasPrefix(html[spans[0].Start:spans[0].End], "window.taste.setup('a--m'") {
		t.Fatalf("unexpected a--m span: %q", html[spans[0].Start:spans[0].End])
	}
	if !strings.HasPrefix(html[spans[1].Start:spans[1].End], "globalThis.taste.setup('b--m'") {
		t.Fatalf("unexpected b--m span: %q", html[spans[1].Start:spans[1].End])
	}
	got := findingsOf(Lint(html, ""), "canvas-viewport-unit")
	if len(got) != 2 {
		t.Fatalf("want 2 canvas-viewport-unit findings, got %+v", got)
	}
	blocks := map[string]bool{got[0].Block: true, got[1].Block: true}
	if !blocks["a--m"] || !blocks["b--m"] {
		t.Fatalf("want findings on a--m and b--m, got %+v", got)
	}
	if len(findingsOf(Lint(html, ""), "canvas-window-size-script")) != 0 {
		t.Fatalf("unexpected window-size finding")
	}
}
