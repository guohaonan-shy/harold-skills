package canvas

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/ui"
)

// What a person and `dyna ui measure` see: the canvas init writes, opened from file:// in a real Chrome (skipped
// when the machine has none). The canvas mounts each block in an open Shadow DOM, so what is in a block is read
// through it.

type seen struct {
	Taste    bool     `json:"taste"`    // canvas.js ran
	Viewport bool     `json:"viewport"` // the zoomable canvas is up (not a block alone)
	Names    []string `json:"names"`    // the names over the blocks
	Frames   int      `json:"frames"`
	Width    float64  `json:"width"` // of the first frame
	Title    string   `json:"title"` // the example block's [data-anchor=title], through the Shadow DOM
	Text     string   `json:"text"`  // the body's own text (where "No item with that id." goes)
}

const look = `(() => {
  const frames = [...document.querySelectorAll('.tc-frame')]
  const host = document.querySelector('.tc-preview')
  const title = host && host.shadowRoot && host.shadowRoot.querySelector('[data-anchor=title]')
  return {
    taste: !!window.taste,
    viewport: !!document.querySelector('.tc-viewport'),
    names: [...document.querySelectorAll('.tc-name')].map((n) => n.textContent),
    frames: frames.length,
    width: frames[0] ? frames[0].getBoundingClientRect().width : 0,
    title: title ? title.textContent : '',
    text: document.body.innerText.trim().slice(0, 80),
  }
})()`

func open(t *testing.T, url string) seen {
	t.Helper()
	if testing.Short() {
		t.Skip("starts a browser")
	}
	path, err := ui.FindChrome(os.Getenv)
	if err != nil {
		t.Skip("no Chrome or Chromium on this machine: ", err)
	}
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(path), chromedp.WindowSize(1440, 900))
	alloc, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancel()
	ctx, cancel := chromedp.NewContext(alloc)
	defer cancel()
	ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	var s seen
	// the blocks mount on DOMContentLoaded; poll until a frame or the not-found text is there
	err = chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.Poll(`document.querySelector('.tc-frame') || document.body.innerText.includes('No item')`, nil, chromedp.WithPollingTimeout(20*time.Second)),
		chromedp.Evaluate(look, &s),
	)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newCanvas(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "canvas")
	if _, errs, code := run("init", dir); code != 0 {
		t.Fatal(errs)
	}
	return "file://" + filepath.ToSlash(filepath.Join(dir, "v1.html"))
}

func TestANewCanvasOpensFromFileWithTheExampleBlockOnIt(t *testing.T) {
	s := open(t, newCanvas(t))
	if !s.Taste || !s.Viewport {
		t.Fatalf("canvas.js did not put up the canvas: %+v", s)
	}
	if len(s.Names) != 1 || s.Names[0] != "示例页 · 手机 390 · 默认" || s.Frames != 1 || s.Title != "示例块" {
		t.Fatalf("the example block is not on the canvas: %+v", s)
	}
}

func TestSoloOpensTheExampleBlockAloneAtItsWidth(t *testing.T) {
	url := newCanvas(t)
	s := open(t, url+"?solo="+ExampleID)
	if s.Viewport || len(s.Names) != 0 || s.Frames != 1 || s.Width != 390 || s.Title != "示例块" {
		t.Fatalf("?solo= did not show the block alone at 390: %+v", s)
	}
	if s := open(t, url+"?solo=nope"); s.Frames != 0 || s.Text != "No item with that id." {
		t.Fatalf("an unknown block: %+v", s)
	}
}
