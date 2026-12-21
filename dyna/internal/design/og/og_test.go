package og

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/jsx"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/ui"
)

var assets, _ = filepath.Abs(filepath.Join("..", "..", "..", "..", "design-studio", "skills", "graphic-assets", "assets"))

var pixel, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")

func params(t *testing.T, kv map[string]any) any {
	t.Helper()
	base := map[string]any{"layout": "poster", "title": "How a sourdough starter really works", "brand": "Acme Bakery"}
	for k, v := range kv {
		if v == nil {
			delete(base, k)
		} else {
			base[k] = v
		}
	}
	b, _ := json.Marshal(base)
	v, err := jsx.ParseJSON(b)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func layouts(t *testing.T) []string {
	t.Helper()
	ls, err := Layouts(assets)
	if err != nil {
		t.Fatal(err)
	}
	return ls
}

func render(t *testing.T, kv map[string]any) Card {
	t.Helper()
	c, err := RenderHTML(params(t, kv), t.TempDir(), assets)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTheLayoutsAreTheTemplateFilesNoneOfThemTheSharedParts(t *testing.T) {
	ls := layouts(t)
	if !sort.StringsAreSorted(ls) || len(ls) < 2 || len(ls) > 3 {
		t.Fatal(ls)
	}
	for _, l := range ls {
		if strings.HasPrefix(l, "_") {
			t.Fatal(l)
		}
	}
}

func TestACardNeedsAKnownLayoutATitleAndABrandAndTheErrorsListTheLayouts(t *testing.T) {
	_, errs := Normalize(params(t, map[string]any{"layout": "nope", "brand": "", "title": nil}), layouts(t))
	text := strings.Join(errs, "\n")
	for _, want := range append([]string{"layout", "title", "brand"}, layouts(t)...) {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %s", want, text)
		}
	}
}

func TestEveryLayoutRendersWithoutALeftoverPlaceholderAtTheOGSize(t *testing.T) {
	for _, l := range layouts(t) {
		html := render(t, map[string]any{"layout": l}).HTML
		if strings.Contains(html, "{{") || !strings.Contains(html, "1200px") || !strings.Contains(html, "630px") || !strings.Contains(html, "How a sourdough starter really works") {
			t.Errorf("%s", l)
		}
	}
}

func TestTextIsEscaped(t *testing.T) {
	html := render(t, map[string]any{"title": `<b>5 & 6</b> "quoted"`}).HTML
	if !strings.Contains(html, "&lt;b&gt;5 &amp; 6&lt;/b&gt; &quot;quoted&quot;") || strings.Contains(html, "<b>5") {
		t.Fatal("not escaped")
	}
}

func TestNoColorsGivenNeutralDefaultsAreUsedAndReported(t *testing.T) {
	c := render(t, nil)
	if strings.Join(c.Defaults, ",") != "colors,font,logo" || !strings.Contains(c.HTML, "--accent:"+DefaultColors["accent"]) {
		t.Fatal(c.Defaults)
	}
}

func TestProjectColorsAndFontReplaceTheDefaults(t *testing.T) {
	c := render(t, map[string]any{"colors": map[string]any{"accent": "#c2410c", "accentInk": "#ffffff"}, "font": map[string]any{"family": "Source Serif 4, serif"}})
	if !strings.Contains(c.HTML, "--accent:#c2410c") || !strings.Contains(c.HTML, "--bg:"+DefaultColors["bg"]) || !strings.Contains(c.HTML, "Source Serif 4, serif") ||
		strings.Contains(strings.Join(c.Defaults, ","), "font") || !strings.Contains(strings.Join(c.Defaults, ","), "colors") {
		t.Fatal(c.Defaults)
	}
}

func TestABadColorIsAnErrorNotAStyleInjection(t *testing.T) {
	_, errs := Normalize(params(t, map[string]any{"colors": map[string]any{"accent": "red;}</style><script>x()</script>"}}), layouts(t))
	if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), "accent") {
		t.Fatal(errs)
	}
}

func TestTitleSizeSetsTheRangeAndABadRangeIsAnError(t *testing.T) {
	if !strings.Contains(render(t, map[string]any{"titleSize": map[string]any{"max": 90, "min": 40}}).HTML, `data-fit="90:40"`) {
		t.Fatal("custom range")
	}
	own := render(t, nil).HTML
	if !regexp.MustCompile(`<h1 class="title" data-fit="\d+:\d+">`).MatchString(own) || strings.Contains(own, `data-fit="90:40"`) {
		t.Fatal("own range")
	}
	for _, bad := range []map[string]any{{"max": 30, "min": 40}, {"max": 400, "min": 40}, {"max": "big", "min": 20}, {"max": 80}} {
		_, errs := Normalize(params(t, map[string]any{"titleSize": bad}), layouts(t))
		if !strings.Contains(strings.Join(errs, "\n"), "titleSize") {
			t.Errorf("%v: %v", bad, errs)
		}
	}
}

func TestLanguageIsReadFromTheTitle(t *testing.T) {
	if DetectLang("发酵面团到底是怎么回事") != "zh" || DetectLang("パンの発酵") != "zh" || DetectLang("Sourdough 101") != "en" {
		t.Fatal()
	}
	p, _ := Normalize(params(t, map[string]any{"lang": "fr"}), layouts(t))
	if p.Lang != "fr" {
		t.Fatal(p.Lang)
	}
}

func TestCustomLayoutVisualPlaceholder(t *testing.T) {
	d := t.TempDir()
	customAssets := filepath.Join(d, "assets")
	put(t, customAssets, "_shared.css", "body{width:1200px;height:630px}")
	put(t, customAssets, "_shared.js", "")
	put(t, customAssets, "ribbon.html", `<!doctype html><html lang="{{lang}}"><head><style>{{css}}</style></head><body><h1>{{title}}</h1><div class="panel">{{visual}}</div><script>{{js}}</script></body></html>`)
	put(t, customAssets, "plain.html", `<!doctype html><html lang="{{lang}}"><head><style>{{css}}</style></head><body><h1>{{title}}</h1><script>{{js}}</script></body></html>`)
	put(t, d, "subject.png", pixel)

	cases := []struct {
		name string
		kv   map[string]any
		want string
	}{
		{"image", map[string]any{"layout": "ribbon", "title": "Ribbon Card", "brand": "Acme", "image": "subject.png"}, `<div class="visual"><img src="data:image/png;base64,`},
		{"stat", map[string]any{"layout": "ribbon", "title": "Ribbon Card", "brand": "Acme", "stat": map[string]any{"value": "42%", "label": "faster"}}, `<div class="visual stat">`},
		{"default rings", map[string]any{"layout": "ribbon", "title": "Ribbon Card", "brand": "Acme"}, `<div class="visual rings"><svg`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outHTML := filepath.Join(d, tc.name+".html")
			r := run(Deps{}, "html", put(t, d, tc.name+".json", tc.kv), outHTML, "--assets", customAssets)
			if r.code != 0 {
				t.Fatalf("expected exit 0, got %+v", r)
			}
			raw, err := os.ReadFile(outHTML)
			if err != nil {
				t.Fatal(err)
			}
			html := string(raw)
			if !strings.Contains(html, tc.want) {
				t.Fatalf("expected %q in rendered HTML, got:\n%s", tc.want, html)
			}
			if strings.Contains(html, "{{visual}}") {
				t.Fatalf("leftover {{visual}} in rendered HTML")
			}
		})
	}

	t.Run("layout without visual placeholder skips visual resolution", func(t *testing.T) {
		outHTML := filepath.Join(d, "plain.html")
		r := run(Deps{}, "html", put(t, d, "plain.json", map[string]any{
			"layout": "plain",
			"title":  "Plain Card",
			"brand":  "Acme",
			"image":  "does-not-exist.png",
		}), outHTML, "--assets", customAssets)
		if r.code != 0 {
			t.Fatalf("expected exit 0 when layout has no {{visual}}, got %+v", r)
		}
	})
}

func TestInlineRelativeAssetsAndSkipSet(t *testing.T) {
	d := t.TempDir()
	customAssets := filepath.Join(d, "assets")
	put(t, customAssets, "_shared.js", "")

	put(t, customAssets, "bg.png", pixel)
	put(t, customAssets, "photo.jpg", []byte("jpg-bytes"))
	put(t, customAssets, "photo.jpeg", []byte("jpeg-bytes"))
	put(t, customAssets, "art.webp", []byte("webp-bytes"))
	put(t, customAssets, "anim.gif", []byte("gif-bytes"))
	put(t, customAssets, "badge.svg", `<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"></svg>`)
	put(t, customAssets, "fonts/body.woff2", []byte("woff2-bytes"))
	put(t, customAssets, "fonts/alt.woff", []byte("woff-bytes"))
	put(t, customAssets, "fonts/serif.ttf", []byte("ttf-bytes"))
	put(t, customAssets, "fonts/display.otf", []byte("otf-bytes"))

	put(t, customAssets, "_shared.css", `
@font-face { src: url("fonts/body.woff2?v=2#subset"), url('fonts/alt.woff'), url(fonts/serif.ttf), url(fonts/display.otf); }
.a { background: url('bg.png?v=1'), url("photo.jpg"), url(photo.jpeg), url(art.webp), url(anim.gif); }
.skip {
  background: url(""), url(#clip), url("data:image/svg+xml;utf8,<svg></svg>"),
              url(http://example.com/a.png), url(HTTPS://example.com/b.png),
              url("//cdn.example.com/c.png"), url("{{cssPlaceholder}}");
}
`)
	put(t, customAssets, "custom.html", `<!doctype html><html lang="{{lang}}"><head><style>
{{css}}
.hero { background: url("bg.png#top"); }
</style></head><body>
<h1>{{title}}</h1>
<div class="inline" style="background-image: url('bg.png')"></div>
<img class="deco" data-src="not-a-real-file.png" src="badge.svg?v=3#icon" alt="badge" width="64">
<img src="">
<img src="data:image/png;base64,AAAA">
<img src="http://example.com/x.png">
<img src="HTTPS://example.com/y.png">
<img src="//cdn.example.com/z.png">
<img src="#anchor">
<img src="{{unknownSlot}}">
<script>{{js}}</script>
</body></html>`)

	c, err := RenderHTML(params(t, map[string]any{
		"layout": "custom",
		"title":  `Text with <img src="missing-in-title.png"> and url("missing-in-title.png")`,
		"brand":  "Acme",
	}), d, customAssets)
	if err != nil {
		t.Fatalf("unexpected RenderHTML error: %v", err)
	}

	b64 := func(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
	wantSnippets := []string{
		`url("data:font/woff2;base64,` + b64([]byte("woff2-bytes")) + `")`,
		`url("data:font/woff;base64,` + b64([]byte("woff-bytes")) + `")`,
		`url("data:font/ttf;base64,` + b64([]byte("ttf-bytes")) + `")`,
		`url("data:font/otf;base64,` + b64([]byte("otf-bytes")) + `")`,
		`url("data:image/png;base64,` + b64(pixel) + `")`,
		`url("data:image/jpeg;base64,` + b64([]byte("jpg-bytes")) + `")`,
		`url("data:image/jpeg;base64,` + b64([]byte("jpeg-bytes")) + `")`,
		`url("data:image/webp;base64,` + b64([]byte("webp-bytes")) + `")`,
		`url("data:image/gif;base64,` + b64([]byte("gif-bytes")) + `")`,
		`data:image/png;base64,` + b64(pixel),
		`<img class="deco" data-src="not-a-real-file.png" src="data:image/svg+xml;base64,` + b64([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"></svg>`)) + `" alt="badge" width="64">`,
		`url("")`,
		`url(#clip)`,
		`url("data:image/svg+xml;utf8,<svg></svg>")`,
		`url(http://example.com/a.png)`,
		`url(HTTPS://example.com/b.png)`,
		`url("//cdn.example.com/c.png")`,
		`url("{{cssPlaceholder}}")`,
		`<img src="">`,
		`<img src="data:image/png;base64,AAAA">`,
		`<img src="http://example.com/x.png">`,
		`<img src="HTTPS://example.com/y.png">`,
		`<img src="//cdn.example.com/z.png">`,
		`<img src="#anchor">`,
		`<img src="{{unknownSlot}}">`,
	}
	for _, want := range wantSnippets {
		if !strings.Contains(c.HTML, want) {
			t.Errorf("missing expected snippet:\n  %s\nin HTML:\n%s", want, c.HTML)
		}
	}
	if strings.Contains(c.HTML, `style="background-image: url("data:`) {
		t.Errorf("inline style attribute was broken by unescaped double quotes:\n%s", c.HTML)
	}
}

func TestMissingOrUnsupportedTemplateAssetExits2WithoutWritingOutput(t *testing.T) {
	cases := []struct {
		name     string
		css      string
		tpl      string
		setup    func(t *testing.T, assetsDir string)
		wantRef  string
		wantFile string
	}{
		{
			name:     "missing asset in _shared.css",
			css:      `body { background: url("missing-bg.png"); }`,
			tpl:      `<!doctype html><html><head><style>{{css}}</style></head><body>{{title}}</body></html>`,
			wantRef:  "missing-bg.png",
			wantFile: "missing-bg.png",
		},
		{
			name:     "missing asset in img src",
			css:      `body {}`,
			tpl:      `<!doctype html><html><head><style>{{css}}</style></head><body><img src="sub/missing-badge.svg"></body></html>`,
			wantRef:  "sub/missing-badge.svg",
			wantFile: filepath.Join("sub", "missing-badge.svg"),
		},
		{
			name: "unreadable directory as asset",
			css:  `body {}`,
			tpl:  `<!doctype html><html><head><style>{{css}}</style></head><body><img src="dir-asset.png"></body></html>`,
			setup: func(t *testing.T, assetsDir string) {
				if err := os.MkdirAll(filepath.Join(assetsDir, "dir-asset.png"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
			wantRef:  "dir-asset.png",
			wantFile: "dir-asset.png",
		},
		{
			name: "unsupported extension",
			css:  `body { background: url("bad.bmp"); }`,
			tpl:  `<!doctype html><html><head><style>{{css}}</style></head><body>{{title}}</body></html>`,
			setup: func(t *testing.T, assetsDir string) {
				put(t, assetsDir, "bad.bmp", []byte("bmp"))
			},
			wantRef:  "bad.bmp",
			wantFile: "bad.bmp",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := t.TempDir()
			customAssets := filepath.Join(d, "assets")
			put(t, customAssets, "_shared.css", tc.css)
			put(t, customAssets, "_shared.js", "")
			put(t, customAssets, "broken.html", tc.tpl)
			if tc.setup != nil {
				tc.setup(t, customAssets)
			}
			paramsFile := put(t, d, "params.json", map[string]any{
				"layout": "broken",
				"title":  "Broken Card",
				"brand":  "Acme",
			})
			wantResolved := filepath.Join(customAssets, tc.wantFile)

			outHTML := filepath.Join(d, "out.html")
			rHTML := run(Deps{}, "html", paramsFile, outHTML, "--assets", customAssets)
			if rHTML.code != 2 || !strings.Contains(rHTML.stderr, tc.wantRef) || !strings.Contains(rHTML.stderr, wantResolved) {
				t.Fatalf("html: expected exit 2 with %q and %q, got %+v", tc.wantRef, wantResolved, rHTML)
			}
			if _, err := os.Stat(outHTML); !os.IsNotExist(err) {
				t.Fatalf("html: output file should not exist on error, stat err=%v", err)
			}

			outPNG := filepath.Join(d, "out.png")
			sideHTML := filepath.Join(d, "side.html")
			shootCalled := false
			rRender := run(Deps{Shoot: func(context.Context, string, bool) (Verdict, []byte, error) {
				shootCalled = true
				return Verdict{Fit: "ok"}, pixel, nil
			}}, "render", paramsFile, outPNG, "--html", sideHTML, "--assets", customAssets)
			if rRender.code != 2 || !strings.Contains(rRender.stderr, tc.wantRef) || !strings.Contains(rRender.stderr, wantResolved) {
				t.Fatalf("render: expected exit 2 with %q and %q, got %+v", tc.wantRef, wantResolved, rRender)
			}
			if shootCalled {
				t.Fatal("render: browser should not be invoked when template asset fails")
			}
			for _, f := range []string{outPNG, sideHTML} {
				if _, err := os.Stat(f); !os.IsNotExist(err) {
					t.Fatalf("render: %s should not exist on error, stat err=%v", f, err)
				}
			}
		})
	}
}

// ---- the commands ----

type result struct {
	code           int
	stdout, stderr string
}

func runCmd(makeCmd func(Deps) *cobra.Command, d Deps, args ...string) result {
	var out, errb bytes.Buffer
	d.Stdout = &out
	d.Stderr = &errb
	if d.Env == nil {
		d.Env = func(string) string { return "" }
	}
	c := makeCmd(d)
	c.SetArgs(args)
	c.SetOut(&out)
	c.SetErr(&errb)
	r := result{}
	if err := c.Execute(); err != nil {
		var ex *nexterr.Exit
		if errors.As(err, &ex) {
			r.code = ex.Code
			errb.WriteString(ex.Msg)
		} else {
			r.code = 1
			errb.WriteString(err.Error())
		}
	}
	r.stdout = out.String()
	r.stderr = errb.String()
	return r
}

func run(d Deps, args ...string) result {
	return runCmd(Command, d, args...)
}

func put(t *testing.T, dir, name string, v any) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	var b []byte
	switch x := v.(type) {
	case []byte:
		b = x
	case string:
		b = []byte(x)
	default:
		b, _ = json.Marshal(x)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

var base = map[string]any{"layout": "poster", "title": "How a sourdough starter really works", "brand": "Acme Bakery"}

func TestTheHTMLCommandWritesTheCardInliningALogoAndSaysWhatFellBack(t *testing.T) {
	d := t.TempDir()
	put(t, d, "logo.png", pixel)
	p := map[string]any{"logo": "logo.png"}
	for k, v := range base {
		p[k] = v
	}
	r := run(Deps{}, "html", put(t, d, "params.json", p), filepath.Join(d, "out.html"), "--assets", assets)
	if r.code != 0 {
		t.Fatal(r)
	}
	var out struct {
		HTML     string
		Layout   string
		Defaults []string
	}
	if err := json.Unmarshal([]byte(r.stdout), &out); err != nil || out.Layout != "poster" || strings.Join(out.Defaults, ",") != "colors,font" {
		t.Fatal(err, r.stdout)
	}
	if !strings.HasPrefix(r.stdout, `{"html":`) {
		t.Fatalf("the keys keep their order: %s", r.stdout)
	}
	html, _ := os.ReadFile(filepath.Join(d, "out.html"))
	if !regexp.MustCompile(`src="data:image/png;base64,`).Match(html) {
		t.Fatal("logo not inlined")
	}
}

func TestABadParamsFileIsExit2ListingTheProblemsAndAMissingOneExit1(t *testing.T) {
	d := t.TempDir()
	bad := run(Deps{}, "html", put(t, d, "params.json", map[string]any{"layout": "poster"}), filepath.Join(d, "out.html"), "--assets", assets)
	if bad.code != 2 || !strings.Contains(bad.stderr, "title") || !strings.HasPrefix(bad.stderr, "dyna design og: ") {
		t.Fatal(bad)
	}
	if r := run(Deps{}, "html", filepath.Join(d, "none.json"), filepath.Join(d, "out.html"), "--assets", assets); r.code != 1 {
		t.Fatal(r)
	}
	broken := run(Deps{}, "html", put(t, d, "broken.json", "{ nope"), filepath.Join(d, "out.html"), "--assets", assets)
	if broken.code != 1 || !strings.Contains(broken.stderr, "不是合法 JSON") {
		t.Fatal(broken)
	}
	missingLogo := map[string]any{"logo": "nope.png"}
	for k, v := range base {
		missingLogo[k] = v
	}
	if r := run(Deps{}, "html", put(t, d, "logo.json", missingLogo), filepath.Join(d, "out.html"), "--assets", assets); r.code != 2 || !strings.Contains(r.stderr, "图片不存在") {
		t.Fatal(r)
	}
}

func TestUsageAndHelpPointToDesignOGAndVisualPlaceholder(t *testing.T) {
	missingArgs := run(Deps{}, "html")
	if missingArgs.code != 1 || !strings.Contains(missingArgs.stderr, "dyna design og") {
		t.Fatalf("expected usage referencing dyna design og, got %+v", missingArgs)
	}
	help := run(Deps{}, "render", "--help")
	if help.code != 0 || !strings.Contains(help.stdout, "dyna design og layouts") || !strings.Contains(help.stdout, "{{visual}}") || strings.Contains(help.stdout, "split 版式") {
		t.Fatalf("unexpected help text: %+v", help)
	}
}

func makeAssetsDir(t *testing.T, root string, sub []string, layoutNames ...string) string {
	t.Helper()
	dir := filepath.Join(append([]string{root}, sub...)...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range layoutNames {
		put(t, dir, name+".html", "<html></html>")
	}
	return dir
}

func TestAssetsResolutionPrecedence(t *testing.T) {
	studioRoot := t.TempDir()
	seoRoot := t.TempDir()
	ideaRoot := t.TempDir()

	makeAssetsDir(t, ideaRoot, []string{"skills", "og", "assets"}, "idea-og")
	makeAssetsDir(t, ideaRoot, []string{"skills", "graphic-assets", "assets"}, "idea-ga")
	makeAssetsDir(t, seoRoot, []string{"skills", "og", "assets"}, "seo-og")
	makeAssetsDir(t, studioRoot, []string{"skills", "og", "assets"}, "studio-og")
	makeAssetsDir(t, studioRoot, []string{"skills", "graphic-assets", "assets"}, "studio-ga")

	envMap := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}

	r := run(Deps{Env: envMap(map[string]string{
		EnvDesignStudioPluginRoot: studioRoot,
		EnvSeoExpertPluginRoot:    seoRoot,
		EnvPluginRoot:             ideaRoot,
	})}, "layouts")
	if r.code != 0 || strings.TrimSpace(r.stdout) != "studio-ga" {
		t.Fatalf("expected studio graphic-assets first, got %+v", r)
	}

	if err := os.RemoveAll(filepath.Join(studioRoot, "skills", "graphic-assets")); err != nil {
		t.Fatal(err)
	}
	r = run(Deps{Env: envMap(map[string]string{
		EnvDesignStudioPluginRoot: studioRoot,
		EnvSeoExpertPluginRoot:    seoRoot,
		EnvPluginRoot:             ideaRoot,
	})}, "layouts")
	if r.code != 0 || strings.TrimSpace(r.stdout) != "studio-og" {
		t.Fatalf("expected studio og second, got %+v", r)
	}

	if err := os.RemoveAll(filepath.Join(studioRoot, "skills", "og")); err != nil {
		t.Fatal(err)
	}
	r = run(Deps{Env: envMap(map[string]string{
		EnvDesignStudioPluginRoot: studioRoot,
		EnvSeoExpertPluginRoot:    seoRoot,
		EnvPluginRoot:             ideaRoot,
	})}, "layouts")
	if r.code != 0 || strings.TrimSpace(r.stdout) != "seo-og" {
		t.Fatalf("expected seo-expert og third, got %+v", r)
	}

	if err := os.RemoveAll(filepath.Join(seoRoot, "skills", "og")); err != nil {
		t.Fatal(err)
	}
	r = run(Deps{Env: envMap(map[string]string{
		EnvDesignStudioPluginRoot: studioRoot,
		EnvSeoExpertPluginRoot:    seoRoot,
		EnvPluginRoot:             ideaRoot,
	})}, "layouts")
	if r.code != 0 || strings.TrimSpace(r.stdout) != "idea-ga" {
		t.Fatalf("expected default root graphic-assets fourth, got %+v", r)
	}

	if err := os.RemoveAll(filepath.Join(ideaRoot, "skills", "graphic-assets")); err != nil {
		t.Fatal(err)
	}
	r = run(Deps{Env: envMap(map[string]string{
		EnvDesignStudioPluginRoot: studioRoot,
		EnvSeoExpertPluginRoot:    seoRoot,
		EnvPluginRoot:             ideaRoot,
	})}, "layouts")
	if r.code != 0 || strings.TrimSpace(r.stdout) != "idea-og" {
		t.Fatalf("expected default root og fifth, got %+v", r)
	}

	if err := os.RemoveAll(filepath.Join(ideaRoot, "skills", "og")); err != nil {
		t.Fatal(err)
	}
	none := run(Deps{Env: envMap(map[string]string{
		EnvDesignStudioPluginRoot: studioRoot,
		EnvSeoExpertPluginRoot:    seoRoot,
		EnvPluginRoot:             ideaRoot,
	})}, "layouts")
	for _, want := range []string{EnvDesignStudioPluginRoot, EnvSeoExpertPluginRoot, EnvPluginRoot, "--assets"} {
		if none.code != 1 || !strings.Contains(none.stderr, want) {
			t.Fatalf("expected exit 1 mentioning %s, got %+v", want, none)
		}
	}
}

func TestLayoutsPrintsTheNamesAndTheAssetsComeFromThePluginRootOrTheFlag(t *testing.T) {
	r := run(Deps{}, "layouts", "--assets", assets)
	if r.code != 0 || strings.TrimSpace(r.stdout) != strings.Join(layouts(t), "\n") {
		t.Fatal(r)
	}
	root := filepath.Join(assets, "..", "..", "..")
	fromRoot := run(Deps{Env: func(k string) string {
		if k == EnvPluginRoot {
			return root
		}
		return ""
	}}, "layouts")
	if fromRoot.code != 0 || fromRoot.stdout != r.stdout {
		t.Fatal(fromRoot)
	}
	none := run(Deps{}, "layouts")
	for _, want := range []string{EnvDesignStudioPluginRoot, EnvSeoExpertPluginRoot, EnvPluginRoot, "--assets"} {
		if none.code != 1 || !strings.Contains(none.stderr, want) {
			t.Fatalf("expected exit 1 mentioning %s, got %+v", want, none)
		}
	}
}

func TestDeprecatedCommandDelegatesAndWarnsOnlyOnStderr(t *testing.T) {
	d := t.TempDir()
	paramsPath := put(t, d, "params.json", base)
	pngFile := put(t, d, "card.png", pixel)
	fakeShoot := func(context.Context, string, bool) (Verdict, []byte, error) {
		return Verdict{Fit: "ok", Sizes: json.RawMessage(`{"title":72}`)}, pixel, nil
	}

	cases := []struct {
		name string
		deps Deps
		args []string
	}{
		{"layouts", Deps{}, []string{"layouts", "--assets", assets}},
		{"html", Deps{}, []string{"html", paramsPath, filepath.Join(d, "out.html"), "--assets", assets}},
		{"render", Deps{Shoot: fakeShoot}, []string{"render", paramsPath, filepath.Join(d, "rendered.png"), "--assets", assets}},
		{"md5", Deps{}, []string{"md5", pngFile}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := runCmd(Command, tc.deps, tc.args...)
			got := runCmd(DeprecatedCommand, tc.deps, tc.args...)
			if got.code != want.code || got.stdout != want.stdout {
				t.Fatalf("mismatch:\nwant: %+v\ngot:  %+v", want, got)
			}
			if !strings.Contains(got.stderr, "dyna design og") {
				t.Fatalf("expected deprecation warning pointing to dyna design og on stderr, got %q", got.stderr)
			}
			if strings.Contains(got.stdout, "已弃用") {
				t.Fatalf("deprecation notice leaked to stdout: %q", got.stdout)
			}
		})
	}
}

func TestMd5PrintsTheDigestAndWithURLSaysWhetherTheServerHandsBackTheSameBytes(t *testing.T) {
	d := t.TempDir()
	file := put(t, d, "a.png", "first render")
	sum := md5.Sum([]byte("first render"))
	want := hex.EncodeToString(sum[:])
	r := run(Deps{}, "md5", file)
	if r.code != 0 || r.stdout != `{"file":"`+file+`","md5":"`+want+`"}`+"\n" {
		t.Fatal(r)
	}
	var mu sync.Mutex
	body := "first render"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Write([]byte(body))
	}))
	defer srv.Close()
	same := run(Deps{}, "md5", file, "--url", srv.URL+"/a.png")
	var out struct{ Served string }
	if same.code != 0 || json.Unmarshal([]byte(same.stdout), &out) != nil || out.Served != want {
		t.Fatal(same)
	}
	mu.Lock()
	body = "stale render"
	mu.Unlock()
	if stale := run(Deps{}, "md5", file, "--url", srv.URL+"/a.png"); stale.code != 3 || !strings.Contains(stale.stderr, "不一致") {
		t.Fatal(stale)
	}
	if r := run(Deps{}, "md5", filepath.Join(d, "nope.png")); r.code != 1 {
		t.Fatal(r)
	}
}

func TestRenderWithoutABrowserWritesTheHTMLAndExits1(t *testing.T) {
	d := t.TempDir()
	noBrowser := Deps{Shoot: func(context.Context, string, bool) (Verdict, []byte, error) {
		return Verdict{}, nil, ui.ErrNoBrowser
	}}
	r := run(noBrowser, "render", put(t, d, "params.json", base), filepath.Join(d, "card.png"), "--assets", assets)
	if r.code != 1 || !strings.Contains(r.stderr, filepath.Join(d, "card.html")) || !strings.Contains(r.stderr, "data-fit") {
		t.Fatal(r)
	}
	if _, err := os.Stat(filepath.Join(d, "card.html")); err != nil {
		t.Fatal(err)
	}
}

func TestRenderThatDoesNotFitWritesThePNGAndExits4(t *testing.T) {
	d := t.TempDir()
	overflow := Deps{Shoot: func(context.Context, string, bool) (Verdict, []byte, error) {
		return Verdict{Fit: "overflow", Overflow: "title", Sizes: json.RawMessage(`{"title":44}`)}, pixel, nil
	}}
	png := filepath.Join(d, "card.png")
	r := run(overflow, "render", put(t, d, "params.json", base), png, "--assets", assets)
	if r.code != 4 || !strings.Contains(r.stderr, "放不下：title") || !strings.Contains(r.stdout, `"fit":"overflow"`) || !strings.HasPrefix(r.stdout, `{"png":`) {
		t.Fatal(r)
	}
	if b, _ := os.ReadFile(png); !bytes.Equal(b, pixel) {
		t.Fatal("the PNG is written so it can be looked at")
	}
}

// ---- in a real browser ----

func chromeOrSkip(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("starts a browser")
	}
	if _, err := ui.FindChrome(os.Getenv); err != nil {
		t.Skip("no Chrome or Chromium on this machine: ", err)
	}
}

func shoot(t *testing.T, html string, png bool) (Verdict, []byte) {
	t.Helper()
	v, b, err := Deps{}.shoot(context.Background(), html, png)
	if err != nil {
		t.Fatal(err)
	}
	return v, b
}

var titles = map[string]string{
	"short en":      "Sourdough 101",
	"long en":       "Why your sourdough starter stops rising after the first week, and the five fixes that actually work for home bakers",
	"short zh":      "发酵面团入门",
	"long zh":       "为什么酵种在第一周之后就不再发起来，以及真正对家庭烘焙者有效的五种补救办法",
	"one long word": "Supercalifragilisticexpialidocious-fermentation-microbiology",
}

func TestInABrowserEveryLayoutFitsLongAndShortTitlesInEnglishAndChinese(t *testing.T) {
	chromeOrSkip(t)
	for _, l := range layouts(t) {
		for name, title := range titles {
			zh := regexp.MustCompile(`[\x{4e00}-\x{9fff}]`).MatchString(title)
			kicker, sub := "Baking science", "Why the first week matters, and what to feed it."
			if zh {
				kicker, sub = "烘焙科学", "第一周为什么重要，以及该喂它什么。"
			}
			v, png := shoot(t, render(t, map[string]any{"layout": l, "title": title, "kicker": kicker, "sub": sub, "site": "acmebakery.example"}).HTML, true)
			if v.Fit != "ok" {
				t.Errorf("%s / %s overflows: %s (%s)", l, name, v.Overflow, v.Sizes)
			}
			if img, err := ui.DecodePNG(png, name); err != nil || img.Width != Width || img.Height != Height {
				t.Errorf("%s / %s: %v %dx%d", l, name, err, img.Width, img.Height)
			}
		}
	}
}

func TestInABrowserSplitWithAStatPanelOrASubjectImageFits(t *testing.T) {
	chromeOrSkip(t)
	d := t.TempDir()
	put(t, d, "subject.png", pixel)
	base := map[string]any{"layout": "split", "title": titles["long en"], "sub": "Why the first week matters, and what to feed it."}
	with := func(kv map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range base {
			out[k] = v
		}
		for k, v := range kv {
			out[k] = v
		}
		return out
	}
	for _, kv := range []map[string]any{
		{"stat": map[string]any{"value": "87%", "label": "of starters recover within three feeds"}},
		{"stat": map[string]any{"value": "1,284,000", "label": "starters fed"}},
	} {
		if v, _ := shoot(t, render(t, with(kv)).HTML, false); v.Fit != "ok" {
			t.Errorf("%v: %s", kv, v.Overflow)
		}
	}
	c, err := RenderHTML(params(t, with(map[string]any{"image": "subject.png"})), d, assets)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := shoot(t, c.HTML, false); v.Fit != "ok" {
		t.Error("image:", v.Overflow)
	}
}

func TestInABrowserATitleNoSizeCanHoldOrALongKickerIsReportedNotClipped(t *testing.T) {
	chromeOrSkip(t)
	for _, l := range layouts(t) {
		v, _ := shoot(t, render(t, map[string]any{"layout": l, "title": strings.Repeat("word ", 120), "brand": "Acme"}).HTML, false)
		if v.Fit != "overflow" || !strings.Contains(v.Overflow, "title") {
			t.Errorf("%s: %+v", l, v)
		}
	}
	v, _ := shoot(t, render(t, map[string]any{"title": "Short", "brand": "Acme", "kicker": "a kicker that goes on and on and on and on and on and on and on and on and on"}).HTML, false)
	if v.Fit != "overflow" || !strings.Contains(v.Overflow, "kicker") {
		t.Fatal(v)
	}
}

func TestInABrowserTheSameParamsRenderToTheSameBytesAndTheCommandWritesThePNG(t *testing.T) {
	chromeOrSkip(t)
	html := render(t, map[string]any{"layout": "block", "title": titles["long en"]}).HTML
	_, a := shoot(t, html, true)
	_, b := shoot(t, html, true)
	if !bytes.Equal(a, b) {
		t.Fatal("two renders of the same card differ")
	}
	d := t.TempDir()
	png := filepath.Join(d, "card.png")
	r := run(Deps{Env: os.Getenv}, "render", put(t, d, "params.json", base), png, "--assets", assets, "--html", filepath.Join(d, "card.html"))
	var out struct {
		PNG, MD5, Fit string
	}
	if r.code != 0 || json.Unmarshal([]byte(r.stdout), &out) != nil || out.Fit != "ok" || out.PNG != png {
		t.Fatal(r)
	}
	b2, _ := os.ReadFile(png)
	sum := md5.Sum(b2)
	if out.MD5 != hex.EncodeToString(sum[:]) {
		t.Fatal("md5 is of the written file")
	}
	if _, err := os.Stat(filepath.Join(d, "card.html")); err != nil {
		t.Fatal(err)
	}
}

func TestInABrowserCustomLayoutWithVisualAndRelativeBackgroundRenders1200x630(t *testing.T) {
	chromeOrSkip(t)
	d := t.TempDir()
	customAssets := filepath.Join(d, "assets")
	sharedJS, err := os.ReadFile(filepath.Join(assets, "_shared.js"))
	if err != nil {
		t.Fatal(err)
	}
	sharedCSS, err := os.ReadFile(filepath.Join(assets, "_shared.css"))
	if err != nil {
		t.Fatal(err)
	}
	put(t, customAssets, "_shared.js", sharedJS)
	put(t, customAssets, "_shared.css", string(sharedCSS)+"\nbody{background-image:url(\"bg.png\");background-size:cover}\n")
	put(t, customAssets, "bg.png", pixel)
	put(t, customAssets, "badge.svg", `<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"><rect width="32" height="32" fill="#2b3440"/></svg>`)
	put(t, customAssets, "ribbon.html", `<!doctype html>
<html lang="{{lang}}">
<head>
<meta charset="utf-8">
<style>
:root { {{vars}} }
{{css}}
.wrap{position:absolute;inset:48px;display:flex;gap:40px;align-items:center}
.copy{flex:1;min-width:0;display:flex;flex-direction:column;gap:20px}
.tbox{height:240px}
.title{width:100%}
.badge{width:32px;height:32px}
.panel{width:360px;height:420px;border-radius:24px;overflow:hidden;position:relative;background-image:url("bg.png")}
.visual{position:absolute;inset:0}
.visual img{width:100%;height:100%;object-fit:cover;display:block}
</style>
</head>
<body>
<div class="wrap">
  <div class="copy">
    <img class="badge" src="badge.svg" alt="">
    <div class="tbox"><h1 class="title" data-fit="{{titleFit}}">{{title}}</h1></div>
  </div>
  <div class="panel">{{visual}}</div>
</div>
<script>{{js}}</script>
</body>
</html>`)
	put(t, d, "subject.png", pixel)
	paramsPath := put(t, d, "params.json", map[string]any{
		"layout": "ribbon",
		"title":  "Custom ribbon layout with inline assets",
		"brand":  "Acme",
		"image":  "subject.png",
	})
	pngPath := filepath.Join(d, "ribbon.png")
	htmlPath := filepath.Join(d, "ribbon.html")

	r := run(Deps{Env: os.Getenv}, "render", paramsPath, pngPath, "--html", htmlPath, "--assets", customAssets)
	if r.code != 0 {
		t.Fatalf("expected exit 0, got %+v", r)
	}
	var out struct {
		PNG    string `json:"png"`
		Layout string `json:"layout"`
		Fit    string `json:"fit"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &out); err != nil || out.Fit != "ok" || out.Layout != "ribbon" || out.PNG != pngPath {
		t.Fatalf("unexpected render output: %v, %s", err, r.stdout)
	}
	pngBytes, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	img, err := ui.DecodePNG(pngBytes, "ribbon")
	if err != nil || img.Width != Width || img.Height != Height {
		t.Fatalf("expected %dx%d PNG, got %dx%d (err=%v)", Width, Height, img.Width, img.Height, err)
	}
	renderedHTML, err := os.ReadFile(htmlPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(renderedHTML), `url("data:image/png;base64,`) || !strings.Contains(string(renderedHTML), `src="data:image/svg+xml;base64,`) {
		t.Fatalf("expected inlined background and badge assets in rendered HTML")
	}
}
