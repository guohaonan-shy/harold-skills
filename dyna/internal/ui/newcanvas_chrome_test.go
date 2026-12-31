package ui

// A new canvas (upstream's canvas.js, one <template> per block) measured in a real Chrome, skipped without one like
// the rest of chrome_test.go: the block for a cell is found by its state and the cell's width and opened alone
// (?solo=), the anchors are read through the block's Shadow DOM, and a cell that cannot be compared is an error.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/upstream"
)

// loginBlock is one design block: the login page at one width, a title and a button. ctaLeft differs per device so a
// cell that opened the wrong block is seen.
func loginBlock(id, device, state string, w, h, titleTop, ctaLeft int, anchors bool) string {
	a := func(name string) string {
		if !anchors {
			return ""
		}
		return ` data-anchor="` + name + `"`
	}
	return fmt.Sprintf(`<template id="%s" data-name="登录页 · %s %d · %s" data-page="login" data-device="%s" data-state="%s" data-w="%d" data-h="%d">
  <style>:host{display:block;height:100%%;background:#fff} main{position:relative;height:100%%}
  h1{position:absolute;top:%dpx;left:24px;margin:0;width:200px;height:34px;font:28px/1.2 sans-serif;color:#111}
  button{position:absolute;top:200px;left:%dpx;width:120px;height:40px;border:0;background:#36c}</style>
  <main><h1%s>Login</h1><button%s></button></main>
</template>`, id, device, w, state, device, state, w, h, titleTop, ctaLeft, a("title"), a("cta"))
}

// swatch is a block that is not a design (none of data-page / data-device / data-state): never compared.
const swatch = `<template id="palette" data-name="色卡" data-w="390"><div style="height:40px;background:#36c"></div></template>`

// loginLocal is the implementation: the same title and button, the button further right on a wide window.
func loginLocal(anchors bool) string {
	a := func(name string) string {
		if !anchors {
			return ""
		}
		return ` data-anchor="` + name + `"`
	}
	return `<!doctype html><meta charset="utf-8"><style>body{margin:0;background:#fff} main{position:relative}
h1{position:absolute;top:100px;left:24px;margin:0;width:200px;height:34px;font:28px/1.2 sans-serif;color:#111}
button{position:absolute;top:200px;left:24px;width:120px;height:40px;border:0;background:#36c}
@media (min-width: 1000px){button{left:96px}}</style><main><h1` + a("title") + `>Login</h1><button` + a("cta") + `></button></main>`
}

// newCanvasVersion writes upstream's canvas.js (with annotate.js) and one version holding these blocks; it returns the
// version's file:// address.
func newCanvasVersion(t *testing.T, dir, version string, blocks ...string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, src := range map[string]string{"canvas.js": "canvas/canvas.js", "annotate.js": "canvas/annotate.js"} {
		dst := filepath.Join(dir, name)
		if _, err := os.Stat(dst); err != nil {
			raw, err := upstream.Read(src)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dst, raw, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	page := `<!doctype html><html><head><meta charset="utf-8"><script src="canvas.js"></script></head><body>` + strings.Join(blocks, "\n") + `</body></html>`
	return "file://" + filepath.ToSlash(write(t, filepath.Join(dir, version), page))
}

func loginMatrix(t *testing.T, canvasURL, localURL string) string {
	t.Helper()
	return write(t, filepath.Join(t.TempDir(), "matrix.json"), `{"canvas":"`+canvasURL+`","local":"`+localURL+`","cells":[
  {"name":"mobile/login","viewport":{"width":390,"height":844},"state":"login"},
  {"name":"desktop/login","viewport":{"width":1440,"height":900},"state":"login"}]}`)
}

func TestEachCellOfANewCanvasOpensTheBlockOfItsStateAndWidth(t *testing.T) {
	chromeOrSkip(t)
	url := newCanvasVersion(t, filepath.Join(t.TempDir(), "canvas"), "v1.html", swatch,
		loginBlock("login--mobile", "mobile", "login", 390, 844, 100, 24, true),
		loginBlock("login--desktop", "desktop", "login", 1440, 900, 100, 96, true))
	local := pages(t, map[string]string{"login.html": loginLocal(true)}) + "/login.html"
	if r := run(Deps{}, "measure", loginMatrix(t, url, local)); r.code != 0 || strings.TrimSpace(r.out) != "ui-measure: green ✓" {
		t.Fatal(r.all())
	}
}

func TestATitleMovedInTheMobileBlockIsADriftInTheMobileCellOnly(t *testing.T) {
	chromeOrSkip(t)
	url := newCanvasVersion(t, filepath.Join(t.TempDir(), "canvas"), "v1.html",
		loginBlock("login--mobile", "mobile", "login", 390, 844, 140, 24, true),
		loginBlock("login--desktop", "desktop", "login", 1440, 900, 100, 96, true))
	local := pages(t, map[string]string{"login.html": loginLocal(true)}) + "/login.html"
	r := run(Deps{}, "measure", loginMatrix(t, url, local), "--json")
	if r.code != 2 {
		t.Fatal(r.all())
	}
	var got struct {
		Findings []struct {
			ID, Cell, Anchor, Property string
		}
	}
	if err := json.Unmarshal([]byte(r.out), &got); err != nil {
		t.Fatal(err, r.out)
	}
	drift := false
	for _, f := range got.Findings {
		if f.Cell != "mobile/login" {
			t.Errorf("the desktop cell stays green: %+v", f)
		}
		if f.ID == "position-drift" && f.Anchor == "title" && f.Property == "top" {
			drift = true
		}
	}
	if !drift {
		t.Fatal(r.out)
	}
}

func TestANewCanvasBlockWithNoAnchorIsAnErrorNamingTheCell(t *testing.T) {
	chromeOrSkip(t)
	url := newCanvasVersion(t, filepath.Join(t.TempDir(), "canvas"), "v1.html",
		loginBlock("login--mobile", "mobile", "login", 390, 844, 100, 24, false),
		loginBlock("login--desktop", "desktop", "login", 1440, 900, 100, 96, false))
	local := pages(t, map[string]string{"login.html": loginLocal(false)}) + "/login.html"
	r := run(Deps{}, "measure", loginMatrix(t, url, local))
	if r.code != 1 {
		t.Fatal(r.all())
	}
	contains(t, r.err, `cell "mobile/login"`, "画布这一侧一个锚点都没有", "?solo=login--mobile")
}

// A canvas side with no anchor at all is nothing compared: on the old canvas too, it is an error naming the cell, not
// a green.
func TestAnOldCanvasWithNoAnchorIsAnErrorNamingTheCell(t *testing.T) {
	plain := `<body style="margin:0"><div style="position:absolute;top:10px;left:10px;width:50px;height:50px;background:#444"></div></body>`
	url := pages(t, map[string]string{"canvas.html": plain, "local.html": plain})
	_, err := sharedChrome(t).Walk(t.Context(), Matrix{Canvas: url + "/canvas.html", Local: url + "/local.html", Cells: []Cell{cell("mobile/light")}})
	if err == nil || !strings.Contains(err.Error(), `"mobile/light"`) || !strings.Contains(err.Error(), "一个锚点都没有") {
		t.Fatal(err)
	}
}

func TestAStateTheNewCanvasDoesNotHaveIsAnErrorListingItsBlocks(t *testing.T) {
	chromeOrSkip(t)
	url := newCanvasVersion(t, filepath.Join(t.TempDir(), "canvas"), "v1.html", swatch,
		loginBlock("login--mobile", "mobile", "login", 390, 844, 100, 24, true),
		loginBlock("login--mobile-dark", "mobile", "login", 390, 844, 100, 24, true))
	local := pages(t, map[string]string{"login.html": loginLocal(true)}) + "/login.html"
	m := write(t, filepath.Join(t.TempDir(), "matrix.json"), `{"canvas":"`+url+`","local":"`+local+`","cells":[
  {"name":"mobile/error","viewport":{"width":390,"height":844},"state":"login-error"},
  {"name":"mobile/login","viewport":{"width":390,"height":844},"state":"login"},
  {"name":"mobile/dark","viewport":{"width":390,"height":844},"state":"login","block":"login--mobile-dark"},
  {"name":"desktop/dark","viewport":{"width":1440,"height":900},"state":"login","block":"login--mobile-dark"}]}`)
	r := run(Deps{}, "measure", m)
	if r.code != 1 {
		t.Fatal(r.all())
	}
	contains(t, r.err,
		`cell "mobile/error": 画布里没有状态 "login-error"、宽 390 的块；画布里有：login--mobile（状态 "login"，宽 390）、login--mobile-dark（状态 "login"，宽 390）`,
		`cell "mobile/login": 状态 "login"、宽 390 的块有 2 块：login--mobile、login--mobile-dark；在这一格写 "block"`,
		`cell "desktop/dark": "block" 指的块 login--mobile-dark 宽 390，这一格的视口宽 1440`)
	if strings.Contains(r.err, "palette") || strings.Contains(r.err, `"mobile/dark"`) {
		t.Fatalf("the swatch is not a block to compare, and a cell naming its block is found: %s", r.err)
	}
}

func TestTwoVersionsOfANewCanvasListAChangedAnchorAndAnAddedBlock(t *testing.T) {
	chromeOrSkip(t)
	dir := filepath.Join(t.TempDir(), "canvas")
	v1 := newCanvasVersion(t, dir, "v1.html", loginBlock("login--mobile", "mobile", "login", 390, 844, 100, 24, true))
	v2 := newCanvasVersion(t, dir, "v2.html", loginBlock("login--mobile", "mobile", "login", 390, 844, 120, 24, true),
		loginBlock("login-error--mobile", "mobile", "login-error", 390, 844, 100, 24, true))
	mdir := t.TempDir()
	m := write(t, filepath.Join(mdir, "matrix.json"), `{"mode":"canvas-diff","before":"`+v1+`","after":"`+v2+`","cells":[
  {"name":"mobile/login","viewport":{"width":390,"height":844},"state":"login"},
  {"name":"mobile/error","viewport":{"width":390,"height":844},"state":"login-error"}]}`)
	r := run(Deps{}, "measure", m, "--json")
	if r.code != 2 {
		t.Fatal(r.all())
	}
	var out struct{ Changed []Change }
	if err := json.Unmarshal([]byte(r.out), &out); err != nil {
		t.Fatal(err, r.out)
	}
	var got []string
	for _, c := range out.Changed {
		got = append(got, c.Cell+" "+c.Kind+" "+c.Block+"/"+c.Anchor)
		if c.Block != "" && c.Shots != nil {
			t.Errorf("a whole block added has no area screenshots: %+v", c)
		}
	}
	if strings.Join(got, ",") != "mobile/login changed /title,mobile/error added login-error--mobile/" {
		t.Fatalf("%v\n%s", got, r.out)
	}
	contains(t, run(Deps{}, "measure", m).out, "mobile/error · 块 login-error--mobile  新版新增的块")

	// neither version has the block: an error, not a change
	none := write(t, filepath.Join(mdir, "none.json"), `{"mode":"canvas-diff","before":"`+v1+`","after":"`+v2+`","cells":[
  {"name":"mobile/empty","viewport":{"width":390,"height":844},"state":"login-empty"}]}`)
	if r := run(Deps{}, "measure", none); r.code != 1 || !strings.Contains(r.err, "两版画布都没有这一格的块") {
		t.Fatal(r.all())
	}
}

func TestAnAnimationInABlockIsStoppedBeforeItIsMeasured(t *testing.T) {
	moving := `<template id="spin--mobile" data-name="动画 · 手机 390 · 默认" data-page="spin" data-device="mobile" data-state="default" data-w="390" data-h="844">
  <style>:host{display:block;height:100%} @keyframes down{from{top:0}to{top:600px}}
  .dot{position:absolute;left:10px;top:50px;width:40px;height:40px;background:#c33;animation:down 2s linear infinite}</style>
  <div class="dot" data-anchor="dot"></div></template>`
	url := newCanvasVersion(t, filepath.Join(t.TempDir(), "canvas"), "v1.html", moving)
	b := sharedChrome(t)
	bctx, dispose, err := b.newContext()
	if err != nil {
		t.Fatal(err)
	}
	defer dispose()
	tb, cancel, err := b.newTab(bctx)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	if err := tb.prepare(url+"?solo=spin--mobile", Cell{Name: "c", Viewport: Viewport{Width: 390, Height: 844}}, 1); err != nil {
		t.Fatal(err)
	}
	first, err := tb.measure()
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	second, err := tb.measure()
	if err != nil {
		t.Fatal(err)
	}
	if first["dot"]["top"] != 50.0 || second["dot"]["top"] != 50.0 {
		t.Fatalf("the dot is held where its style puts it: %v then %v", first["dot"]["top"], second["dot"]["top"])
	}
}
