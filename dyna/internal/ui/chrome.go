package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/page"
	cdpruntime "github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/jsnum"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/uicompare"
)

// The browser boundary: driving Chrome, navigating, measuring the DOM, screenshotting. Everything deterministic
// lives in package uicompare and is unit-tested; a mocked browser would only test the mock, so this file is
// covered by actually running it (chrome_test.go, when a Chrome is on the machine).

// EnvChrome names the Chrome or Chromium to drive, when the one `dyna` would find is not the one to use.
const EnvChrome = "IDEA_LOOP_CHROME"

// navigationTimeout is how long a page may take to load and go quiet, as the old script's browser allowed.
const navigationTimeout = 30 * time.Second

// FindChrome is the browser `ui measure` drives: the one EnvChrome names; else a Chrome or Chromium on the
// machine; else the Chromium Playwright downloaded for the project (the old script ran on that one).
func FindChrome(env func(string) string) (string, error) {
	if p := env(EnvChrome); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("%s 指的浏览器不存在：%s", EnvChrome, p)
		}
		return p, nil
	}
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Google Chrome Canary.app/Contents/MacOS/Google Chrome Canary",
		}
	default:
		for _, n := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome", "headless_shell"} {
			if p, err := exec.LookPath(n); err == nil {
				candidates = append(candidates, p)
			}
		}
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	if p := playwrightChromium(env); p != "" {
		return p, nil
	}
	return "", errors.New("找不到 Chrome 或 Chromium。装一个，或在项目里跑 `npx playwright install chromium`，或用 " + EnvChrome + " 指一个")
}

// playwrightChromium is the newest Chromium in Playwright's browser cache, "" when there is none.
func playwrightChromium(env func(string) string) string {
	var roots []string
	if p := env("PLAYWRIGHT_BROWSERS_PATH"); p != "" && p != "0" {
		roots = append(roots, p)
	}
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, "Library", "Caches", "ms-playwright"), filepath.Join(home, ".cache", "ms-playwright"))
	}
	patterns := []string{
		"chromium-*/chrome-mac*/Chromium.app/Contents/MacOS/Chromium",
		"chromium-*/chrome-linux*/chrome",
		"chromium_headless_shell-*/chrome-headless-shell-*/chrome-headless-shell",
	}
	for _, root := range roots {
		for _, pat := range patterns {
			matches, _ := filepath.Glob(filepath.Join(root, pat))
			sort.Strings(matches)
			for i := len(matches) - 1; i >= 0; i-- { // the highest build number first
				if _, err := os.Stat(matches[i]); err == nil {
					return matches[i]
				}
			}
		}
	}
	return ""
}

// chrome is one browser that matrices walk in, each in a context of its own.
type chrome struct {
	ctx    context.Context
	cancel context.CancelFunc
}

// startTimeout is how long a starting Chrome may take to print the address it is driven through, and then to
// answer on it. chromedp waits 20 and 10 seconds by default, the first without looking at the caller's deadline,
// which a cold Chrome on a busy CI runner has overrun (harold-skills#743).
const startTimeout = 60 * time.Second

// NewChromeContext starts no browser yet: it is the context the headless Chrome at path is started in on the first
// chromedp.Run, with chromedp's default flags, no sandbox when run as root, and the extra options. Coming up is
// bounded by the caller's deadline and startTimeout, not by chromedp's own shorter waits. cancel stops the browser.
func NewChromeContext(ctx context.Context, path string, extra ...chromedp.ExecAllocatorOption) (context.Context, context.CancelFunc) {
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts, chromedp.ExecPath(path), chromedp.WSURLReadTimeout(startTimeout))
	if os.Geteuid() == 0 {
		opts = append(opts, chromedp.NoSandbox) // Chrome refuses to start as root otherwise (a container)
	}
	opts = append(opts, extra...)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, opts...)
	browserCtx, cancelBrowser := chromedp.NewContext(allocCtx, chromedp.WithBrowserOption(chromedp.WithDialTimeout(startTimeout)))
	return browserCtx, func() { cancelBrowser(); cancelAlloc() }
}

// launchChrome starts a headless browser. The browser lives until Close.
func launchChrome(ctx context.Context, path string) (*chrome, error) {
	browserCtx, cancel := NewChromeContext(ctx, path, chromedp.Flag("hide-scrollbars", true))
	if err := chromedp.Run(browserCtx); err != nil { // starts the browser
		cancel()
		return nil, fmt.Errorf("浏览器起不来（%s）：%w", path, err)
	}
	return &chrome{ctx: browserCtx, cancel: cancel}, nil
}

// Close stops the browser and everything it started.
func (c *chrome) Close() { c.cancel() }

// tab is one page of a matrix's context, with the record of which loads have gone quiet.
type tab struct {
	ctx  context.Context
	mu   sync.Mutex
	idle map[cdp.LoaderID]bool
}

// browserExecutor is what sends a command to the browser itself (not to a tab).
func (c *chrome) browserExecutor(ctx context.Context) context.Context {
	return cdp.WithExecutor(ctx, chromedp.FromContext(c.ctx).Browser)
}

// newContext makes a browser context: its own cookies, storage and cache, shared with nothing else. The
// returned func disposes of it, and with it every tab in it.
func (c *chrome) newContext() (cdp.BrowserContextID, func(), error) {
	id, err := target.CreateBrowserContext().Do(c.browserExecutor(c.ctx))
	if err != nil {
		return "", nil, err
	}
	return id, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = target.DisposeBrowserContext(id).Do(c.browserExecutor(ctx))
	}, nil
}

// newTab opens a tab (in a window of its own: a headless Chrome has no window to add a tab to in a browser
// context that has none yet).
func (c *chrome) newTab(in cdp.BrowserContextID) (*tab, context.CancelFunc, error) {
	id, err := target.CreateTarget("about:blank").WithBrowserContextID(in).WithNewWindow(true).Do(c.browserExecutor(c.ctx))
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := chromedp.NewContext(c.ctx, chromedp.WithTargetID(id))
	t := &tab{ctx: ctx, idle: map[cdp.LoaderID]bool{}}
	chromedp.ListenTarget(ctx, func(ev any) {
		if e, ok := ev.(*page.EventLifecycleEvent); ok && e.Name == "networkIdle" {
			t.mu.Lock()
			t.idle[e.LoaderID] = true
			t.mu.Unlock()
		}
	})
	if err := chromedp.Run(ctx, page.Enable(), page.SetLifecycleEventsEnabled(true)); err != nil {
		cancel()
		return nil, nil, err
	}
	return t, cancel, nil
}

// pageRoots is a function, in the page, returning the document and then every open shadow root, one layer at a time
// (a new canvas mounts each block in one; a document's styles and querySelectorAll do not reach into them). A page
// with no Shadow DOM is the document alone.
const pageRoots = `(() => {
  const roots = [document];
  for (let i = 0; i < roots.length; i++) {
    for (const el of roots[i].querySelectorAll('*')) if (el.shadowRoot) roots.push(el.shadowRoot);
  }
  return roots;
})`

// freezeCSS kills motion so a screenshot is a function of the DOM, not of when it was taken. It goes into the
// document and into every open shadow root.
const freezeCSS = `*, *::before, *::after {
  animation: none !important; transition: none !important;
  caret-color: transparent !important; scroll-behavior: auto !important;
}`

// prepare puts the tab in the cell's viewport, DPR, color scheme and reduced-motion preference (a cell without one
// clears it, so it never inherits the previous cell's setting), loads the url until the network has been
// quiet for half a second, freezes motion and waits for the fonts.
func (t *tab) prepare(url string, c Cell, dpr float64) error {
	css, _ := json.Marshal(freezeCSS)
	return chromedp.Run(t.ctx,
		emulation.SetDeviceMetricsOverride(int64(c.Viewport.Width), int64(c.Viewport.Height), dpr, false),
		emulation.SetEmulatedMedia().WithFeatures([]*emulation.MediaFeature{{Name: "prefers-color-scheme", Value: c.scheme()}, {Name: "prefers-reduced-motion", Value: c.reducedMotion()}}),
		chromedp.ActionFunc(func(ctx context.Context) error { return t.load(ctx, url) }),
		chromedp.Evaluate(`(css => { for (const root of `+pageRoots+`()) { const s = document.createElement('style'); s.textContent = css;
			(root === document ? (document.head || document.documentElement) : root).appendChild(s); } })(`+string(css)+`)`, nil),
		chromedp.Evaluate(`document.fonts.ready.then(() => null)`, nil, func(p *cdpruntime.EvaluateParams) *cdpruntime.EvaluateParams { return p.WithAwaitPromise(true) }),
	)
}

// readCanvasInPage says whether the page is a new canvas (canvas.js's interface is there and the page has
// <template data-name> blocks) and lists its design blocks (those with any of data-page / data-device / data-state).
const readCanvasInPage = `(() => {
  const all = [...document.querySelectorAll('template[data-name]')];
  const isNew = !!(window.taste && typeof window.taste.setup === 'function') && all.length > 0;
  const design = all.filter((t) => ['data-page', 'data-device', 'data-state'].some((a) => t.hasAttribute(a)));
  return { new: isNew, blocks: isNew ? design.map((t) => ({ id: t.id, state: t.getAttribute('data-state') || '', w: t.getAttribute('data-w') || '' })) : [] };
})()`

// side is one address of a matrix and the tab it is opened in.
type side struct {
	tab  *tab
	addr string
	what string // how errors name it: 画布, 本地页面, 旧版画布, 新版画布
	page canvasPage
	open string // the url read opened, until the first cell shows it (so that page is not loaded twice)
}

// read finds out, once per matrix, whether the address is a new canvas and which blocks it has: it opens the address
// the way an old canvas is opened for the first cell measured (?state=), so an old canvas or an implementation is
// loaded exactly as many times as before.
func (s *side) read(first Cell, dpr float64) error {
	url, err := withState(s.addr, first.State)
	if err != nil {
		return err
	}
	if err := s.tab.prepare(url, first, dpr); err != nil {
		return fmt.Errorf("%s 的%s：%w", first.Name, s.what, err)
	}
	s.open = url
	return chromedp.Run(s.tab.ctx, chromedp.Evaluate(readCanvasInPage, &s.page))
}

// show puts the cell's page in the tab (a new canvas's block alone) and returns its url.
func (s *side) show(c Cell, dpr float64) (string, error) {
	url, err := s.page.address(s.addr, c)
	if err != nil {
		return "", err
	}
	already := url == s.open
	s.open = ""
	if already {
		return url, nil
	}
	if err := s.tab.prepare(url, c, dpr); err != nil {
		return "", fmt.Errorf("%s 的%s：%w", c.Name, s.what, err)
	}
	return url, nil
}

// readSides reads the matrix's two addresses with its first measured cell; nothing to read when every cell is left
// to a human.
func readSides(m Matrix, sides ...*side) error {
	first, ok := firstWalked(m.Cells)
	if !ok {
		return nil
	}
	if err := first.checkReducedMotion(); err != nil {
		return err
	}
	for _, s := range sides {
		if err := s.read(first, m.dpr()); err != nil {
			return err
		}
	}
	return nil
}

// firstWalked is the first cell measured (not left to a human); false when there is none.
func firstWalked(cells []Cell) (Cell, bool) {
	for _, c := range cells {
		if c.Review != "human" {
			return c, true
		}
	}
	return Cell{}, false
}

// load navigates and waits until Chrome says this load's network has been quiet for 500 ms (the signal
// Playwright's networkidle is).
func (t *tab) load(ctx context.Context, url string) error {
	_, loader, errText, _, err := page.Navigate(url).Do(ctx)
	if err != nil {
		return err
	}
	if errText != "" {
		return fmt.Errorf("打不开 %s：%s", url, errText)
	}
	deadline := time.Now().Add(navigationTimeout)
	for {
		t.mu.Lock()
		quiet := t.idle[loader]
		t.mu.Unlock()
		if quiet {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s 在 %s 内没有停下网络请求", url, navigationTimeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// measureStyles are the properties pulled off every anchored element. The order is the reference's order.
var measureStyles = []string{
	"color", "backgroundColor", "fontFamily", "fontSize", "fontWeight", "lineHeight",
	"letterSpacing", "textTransform", "borderRadius", "borderWidth", "borderColor",
	"boxShadow", "opacity",
	"paddingTop", "paddingRight", "paddingBottom", "paddingLeft",
	// margin and gap are not measured: they are how a layout was written, the box position is the result.
}

// measureInPage runs in the page and returns { <anchor>: { …measurements } }: the document's anchors first, then each
// open shadow root's, layer by layer.
const measureInPage = `(styleProps => {
  const px = (v) => (/^-?[\d.]+px$/.test(v) ? Number.parseFloat(v) : v);
  const out = {};
  for (const el of ` + pageRoots + `().flatMap((root) => [...root.querySelectorAll('[data-anchor]')])) {
    const anchor = el.getAttribute('data-anchor');
    if (out[anchor]) continue; // first wins; duplicate anchors are a canvas bug
    const rect = el.getBoundingClientRect();
    const cs = getComputedStyle(el);
    const m = {
      top: Math.round((rect.top + window.scrollY) * 100) / 100,
      left: Math.round((rect.left + window.scrollX) * 100) / 100,
      width: Math.round(rect.width * 100) / 100,
      height: Math.round(rect.height * 100) / 100,
    };
    for (const p of styleProps) m[p] = px(cs[p]);
    out[anchor] = m;
  }
  return out;
})`

func (t *tab) measure() (uicompare.Measurements, error) {
	m, _, err := t.measureInOrder()
	return m, err
}

// measureInOrder is measure, with the anchors in the order the page has them (a map has no order of its own).
func (t *tab) measureInOrder() (uicompare.Measurements, []string, error) {
	props, _ := json.Marshal(measureStyles)
	var raw struct {
		M     map[string]map[string]any `json:"m"`
		Order []string                  `json:"order"`
	}
	code := "(() => { const m = " + measureInPage + "(" + string(props) + "); return { m, order: Object.keys(m) }; })()"
	if err := chromedp.Run(t.ctx, chromedp.Evaluate(code, &raw)); err != nil {
		return nil, nil, err
	}
	out := uicompare.Measurements{}
	for anchor, box := range raw.M {
		out[anchor] = uicompare.Box(box)
	}
	return out, raw.Order, nil
}

// pageSize is the size of the whole page (CSS px): the limit a region is cut down to.
func (t *tab) pageSize() (Size, error) {
	var s Size
	err := chromedp.Run(t.ctx, chromedp.Evaluate(`({ Width: document.documentElement.scrollWidth, Height: document.documentElement.scrollHeight })`, &s))
	return s, err
}

// pad makes the page at least size big without moving anything on it: one invisible, absolutely positioned box. The
// page's own background fills the added area, so a crop of it is the blank the page really has there.
func (t *tab) pad(size Size) error {
	return chromedp.Run(t.ctx, chromedp.Evaluate(fmt.Sprintf(`(({ width, height }) => {
  const pad = document.createElement('div');
  pad.setAttribute('aria-hidden', 'true');
  pad.style.cssText = 'position:absolute;left:0;top:0;width:' + width + 'px;height:' + height + 'px;visibility:hidden;pointer-events:none';
  document.documentElement.appendChild(pad);
})({ width: %s, height: %s })`, jsnum.Format(size.Width), jsnum.Format(size.Height)), nil))
}

// clip is a screenshot of one region of the page, in page coordinates (so an anchor below the fold is cut like any
// other).
func (t *tab) clip(r Region) ([]byte, error) {
	var buf []byte
	err := chromedp.Run(t.ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		buf, err = page.CaptureScreenshot().WithFormat(page.CaptureScreenshotFormatPng).
			WithClip(&page.Viewport{X: r.X, Y: r.Y, Width: r.Width, Height: r.Height, Scale: 1}).
			WithCaptureBeyondViewport(true).Do(ctx)
		return err
	}))
	return buf, err
}

// regionShots cuts the same region out of both tabs; nil when there is no region (see RegionBox). union: the two
// tabs are two versions of one canvas — the region is cut from the longer page's extent and the shorter page is
// padded to it, so a block the new version added past the old page's end gets two same-size crops (the old one blank).
func regionShots(a, b *tab, rectA, rectB *Rect, union bool) (box *Region, shotA, shotB []byte, err error) {
	sizeA, err := a.pageSize()
	if err != nil {
		return nil, nil, nil, err
	}
	sizeB, err := b.pageSize()
	if err != nil {
		return nil, nil, nil, err
	}
	box = RegionBox(rectA, rectB, sizeA, sizeB, union)
	if box == nil {
		return nil, nil, nil, nil
	}
	if union {
		for _, t := range []*tab{a, b} {
			if err := t.pad(PadSize(*box)); err != nil {
				return nil, nil, nil, err
			}
		}
	}
	if shotA, err = a.clip(*box); err != nil {
		return nil, nil, nil, err
	}
	if shotB, err = b.clip(*box); err != nil {
		return nil, nil, nil, err
	}
	return box, shotA, shotB, nil
}

func (t *tab) screenshot() ([]byte, error) {
	var buf []byte
	err := chromedp.Run(t.ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		buf, err = page.CaptureScreenshot().WithFormat(page.CaptureScreenshotFormatPng).Do(ctx)
		return err
	}))
	return buf, err
}

// Walk goes through every cell of the matrix in a context of its own (nothing stored by one matrix's pages
// reaches another's), with two tabs: the design canvas and the ported local route.
func (c *chrome) Walk(ctx context.Context, m Matrix) (MatrixResult, error) {
	bctx, dispose, err := c.newContext()
	if err != nil {
		return MatrixResult{}, err
	}
	defer dispose()
	canvasTab, cancel1, err := c.newTab(bctx)
	if err != nil {
		return MatrixResult{}, err
	}
	defer cancel1()
	localTab, cancel2, err := c.newTab(bctx)
	if err != nil {
		return MatrixResult{}, err
	}
	defer cancel2()

	// Each address is read once: a new canvas has its cells' blocks found before anything is measured, and a cell
	// whose block cannot be found stops the matrix (all such cells named at once), never a green.
	canvasSide := &side{tab: canvasTab, addr: m.Canvas, what: "画布"}
	localSide := &side{tab: localTab, addr: m.Local, what: "本地页面"}
	if err := readSides(m, canvasSide, localSide); err != nil {
		return MatrixResult{}, err
	}
	var unfound []string
	for _, cell := range m.Cells {
		if cell.Review == "human" {
			continue
		}
		for _, s := range []*side{canvasSide, localSide} {
			if _, err := s.page.address(s.addr, cell); err != nil {
				unfound = append(unfound, err.Error())
			}
		}
	}
	if len(unfound) > 0 {
		return MatrixResult{}, errors.New(strings.Join(unfound, "\n"))
	}

	var findings []uicompare.Finding
	human := []string{}
	for _, cell := range m.Cells {
		if err := ctx.Err(); err != nil {
			return MatrixResult{}, err
		}
		if cell.Review == "human" {
			human = append(human, cell.Name)
			continue
		}
		position, antialias, pixel := m.resolve(cell)
		// One tab after the other, on purpose: loading both at once changed a measured top by 1px on a real
		// port (a layout that depends on load timing), so the verdict would no longer match the serial walk's.
		if err := cell.checkReducedMotion(); err != nil {
			return MatrixResult{}, err
		}
		canvasURL, err := canvasSide.show(cell, m.dpr())
		if err != nil {
			return MatrixResult{}, err
		}
		if _, err := localSide.show(cell, m.dpr()); err != nil {
			return MatrixResult{}, err
		}
		canvasM, err := canvasTab.measure()
		if err != nil {
			return MatrixResult{}, err
		}
		if len(canvasM) == 0 {
			return MatrixResult{}, noAnchors(cell, "画布", canvasURL)
		}
		localM, err := localTab.measure()
		if err != nil {
			return MatrixResult{}, err
		}
		byAnchor := map[string]uicompare.AnchorTolerance{}
		for anchor, t := range cell.ByAnchor {
			byAnchor[anchor] = uicompare.AnchorTolerance{Position: t.Position}
		}
		name := cell.Name
		findings = append(findings, uicompare.CompareMeasurements(canvasM, localM,
			uicompare.Tolerance{Position: &position, ByAnchor: byAnchor}, &name)...)

		// Default: the viewport frame. A cell with `shotAnchor` compares only that anchor's area (the same box cut from
		// both tabs, so the sizes agree).
		var canvasShot, localShot []byte
		if cell.ShotAnchor != "" {
			ra, rb := rectOf(canvasM, cell.ShotAnchor), rectOf(localM, cell.ShotAnchor)
			if ra == nil && rb == nil {
				return MatrixResult{}, fmt.Errorf("cell \"%s\": shotAnchor \"%s\" is on neither page", cell.Name, cell.ShotAnchor)
			}
			box, a, b, err := regionShots(canvasTab, localTab, ra, rb, false)
			if err != nil {
				return MatrixResult{}, err
			}
			if box == nil {
				continue // no area to look at; a missing anchor is already a finding above
			}
			canvasShot, localShot = a, b
		} else {
			if canvasShot, err = canvasTab.screenshot(); err != nil {
				return MatrixResult{}, err
			}
			if localShot, err = localTab.screenshot(); err != nil {
				return MatrixResult{}, err
			}
		}
		canvasImg, err := DecodePNG(canvasShot, cell.Name+" canvas")
		if err != nil {
			return MatrixResult{}, err
		}
		localImg, err := DecodePNG(localShot, cell.Name+" local")
		if err != nil {
			return MatrixResult{}, err
		}
		percent, err := uicompare.ComparePixels(canvasImg, localImg, antialias)
		if err != nil {
			return MatrixResult{}, err
		}
		if pf := uicompare.PixelFinding(percent, &name, pixel); pf != nil {
			findings = append(findings, *pf)
		}
	}
	return MatrixResult{Findings: uicompare.SortFindings(findings), HumanCells: human}, nil
}

// Diff compares two versions of one canvas in a context of its own (two tabs), cell by cell, anchor by anchor: measure
// both, compare, cut the anchor's area out of both and compare the pixels. Anything that differs is a changed anchor
// and gets its two area screenshots written into shotsDir.
func (c *chrome) Diff(ctx context.Context, m Matrix, shotsDir string) (DiffRun, error) {
	bctx, dispose, err := c.newContext()
	if err != nil {
		return DiffRun{}, err
	}
	defer dispose()
	beforeTab, cancel1, err := c.newTab(bctx)
	if err != nil {
		return DiffRun{}, err
	}
	defer cancel1()
	afterTab, cancel2, err := c.newTab(bctx)
	if err != nil {
		return DiffRun{}, err
	}
	defer cancel2()

	// Each version is read once, and every cell's blocks found before anything is measured (as in Walk).
	beforeSide := &side{tab: beforeTab, addr: m.Before, what: "旧版画布"}
	afterSide := &side{tab: afterTab, addr: m.After, what: "新版画布"}
	if err := readSides(m, beforeSide, afterSide); err != nil {
		return DiffRun{}, err
	}
	var unfound []string
	for _, cell := range m.Cells {
		if cell.Review == "human" {
			continue
		}
		if _, _, _, _, err := versionSides(beforeSide.page, afterSide.page, m, cell); err != nil {
			unfound = append(unfound, err.Error())
		}
	}
	if len(unfound) > 0 {
		return DiffRun{}, errors.New(strings.Join(unfound, "\n"))
	}

	run := DiffRun{Changed: []Change{}, HumanCells: []string{}}
	for _, cell := range m.Cells {
		if err := ctx.Err(); err != nil {
			return DiffRun{}, err
		}
		if cell.Review == "human" {
			run.HumanCells = append(run.HumanCells, cell.Name)
			continue
		}
		state := cell.State
		if state == "" {
			state = cell.Name
		}
		if !inStrings(run.States, state) {
			run.States = append(run.States, state)
		}
		position, antialias, pixel := m.resolveDiff(cell)
		_, _, kind, block, err := versionSides(beforeSide.page, afterSide.page, m, cell)
		if err != nil {
			return DiffRun{}, err
		}
		if kind != "" { // the whole block is new or gone: one entry, no area to cut
			run.Changed = append(run.Changed, Change{Cell: cell.Name, State: state, Block: block, Kind: kind, Changes: []AnchorChange{}})
			continue
		}
		// One tab after the other, as in Walk: loading both at once can move a measured box.
		if err := cell.checkReducedMotion(); err != nil {
			return DiffRun{}, err
		}
		beforeURL, err := beforeSide.show(cell, m.dpr())
		if err != nil {
			return DiffRun{}, err
		}
		afterURL, err := afterSide.show(cell, m.dpr())
		if err != nil {
			return DiffRun{}, err
		}
		beforeM, beforeOrder, err := beforeTab.measureInOrder()
		if err != nil {
			return DiffRun{}, err
		}
		afterM, afterOrder, err := afterTab.measureInOrder()
		if err != nil {
			return DiffRun{}, err
		}
		if len(beforeM) == 0 && len(afterM) == 0 {
			return DiffRun{}, noAnchors(cell, "两版画布", beforeURL+" / "+afterURL)
		}
		byAnchor := map[string]uicompare.AnchorTolerance{}
		for anchor, t := range cell.ByAnchor {
			byAnchor[anchor] = uicompare.AnchorTolerance{Position: t.Position}
		}
		diffs := map[string]AnchorDiff{}
		for _, d := range DiffAnchors(beforeM, afterM, beforeOrder, afterOrder, uicompare.Tolerance{Position: &position, ByAnchor: byAnchor}) {
			diffs[d.Anchor] = d
		}
		var anchors []string
		for _, a := range append(orderOf(beforeM, beforeOrder), orderOf(afterM, afterOrder)...) {
			if !inStrings(anchors, a) {
				anchors = append(anchors, a)
			}
		}
		for _, anchor := range anchors {
			box, a, b, err := regionShots(beforeTab, afterTab, rectOf(beforeM, anchor), rectOf(afterM, anchor), true)
			if err != nil {
				return DiffRun{}, err
			}
			var percent *float64
			if box != nil {
				imgA, err := DecodePNG(a, cell.Name+" "+anchor+" before")
				if err != nil {
					return DiffRun{}, err
				}
				imgB, err := DecodePNG(b, cell.Name+" "+anchor+" after")
				if err != nil {
					return DiffRun{}, err
				}
				p, err := uicompare.ComparePixels(imgA, imgB, antialias)
				if err != nil {
					return DiffRun{}, err
				}
				percent = &p
			}
			entry, ok := diffs[anchor]
			if !ok {
				if percent == nil || !(*percent > pixel) {
					continue
				}
				entry = AnchorDiff{Anchor: anchor, Kind: "changed", Changes: []AnchorChange{}}
			}
			item := Change{Cell: cell.Name, State: state, Anchor: entry.Anchor, Kind: entry.Kind, Changes: entry.Changes, PixelPercent: percent}
			if box != nil {
				if err := os.MkdirAll(shotsDir, 0o755); err != nil {
					return DiffRun{}, err
				}
				before := filepath.Join(shotsDir, ShotFileName(cell.Name, anchor, "before"))
				after := filepath.Join(shotsDir, ShotFileName(cell.Name, anchor, "after"))
				if err := os.WriteFile(before, a, 0o644); err != nil {
					return DiffRun{}, err
				}
				if err := os.WriteFile(after, b, 0o644); err != nil {
					return DiffRun{}, err
				}
				item.Shots = &Shots{Before: before, After: after}
			}
			run.Changed = append(run.Changed, item)
		}
	}
	return run, nil
}
