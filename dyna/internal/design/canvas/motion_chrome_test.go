package canvas

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/ui"
)

// The seek handle a motion canvas exposes is written in design-studio's motion reference, not in dyna; the designer
// copies it from there. This takes that very code block, puts it on a canvas `dyna design canvas init` made, and checks
// what the reference promises: seeking to two times shows two different frames, and a seeked frame stays put. The
// canvas mounts each block in a Shadow DOM, where `document.getAnimations()` sees nothing, so a handle that only asks
// the document seeks nothing and the box keeps moving.

const motionDoc = "../../../../design-studio/skills/uiux-design/references/design/motion.md"

var jsBlock = regexp.MustCompile("(?s)```js\n(.*?)```")

// seekHandle is the first js block under the reference's 「Freezable timeline」 heading.
func seekHandle(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(motionDoc)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	at := strings.Index(text, "## Freezable timeline")
	if at < 0 {
		t.Fatal("motion.md has no 「## Freezable timeline」 section")
	}
	m := jsBlock.FindStringSubmatch(text[at:])
	if m == nil {
		t.Fatal("no js block under 「Freezable timeline」")
	}
	return m[1]
}

const motionBlock = `<template id="slide--desktop" data-name="滑块 · 电脑 640 · 默认"
          data-page="slide" data-device="desktop" data-state="slide" data-w="640" data-h="200">
  <style>
    :host { display: block; height: 100%; background: #fff; }
    .box { width: 40px; height: 40px; background: #111; animation: go 1000ms linear infinite; }
    @keyframes go { from { transform: translateX(0) } to { transform: translateX(400px) } }
  </style>
  <div class="box" data-anchor="box"></div>
</template>
`

// x is the box's horizontal offset inside its block, read through the Shadow DOM.
const boxX = `(() => {
  const box = [...document.querySelectorAll('.tc-preview')].map((h) => h.shadowRoot && h.shadowRoot.querySelector('.box')).find(Boolean)
  return box ? new DOMMatrix(getComputedStyle(box).transform).m41 : -1
})()`

func TestTheSeekHandleInTheMotionReferenceFreezesABlockOnANewCanvas(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a browser")
	}
	path, err := ui.FindChrome(os.Getenv)
	if err != nil {
		t.Skip("no Chrome or Chromium on this machine: ", err)
	}
	dir := filepath.Join(t.TempDir(), "canvas")
	if _, errs, code := run("init", dir); code != 0 {
		t.Fatal(errs)
	}
	page := filepath.Join(dir, "v1.html")
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	script := "<script>\nconst TOTAL_MS = 1000;\n" + seekHandle(t) + "</script>\n"
	html := strings.Replace(string(b), "</body>", motionBlock+script+"</body>", 1)
	if err := os.WriteFile(page, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(path), chromedp.WindowSize(1440, 900))
	alloc, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancel()
	ctx, cancel := chromedp.NewContext(alloc)
	defer cancel()
	ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	var x1, x1later, x2 float64
	var shot1, shot2 []byte
	err = chromedp.Run(ctx,
		chromedp.Navigate("file://"+filepath.ToSlash(page)),
		chromedp.Poll(`document.querySelectorAll('.tc-preview').length === 2 && !!window.__maTimeline`, nil, chromedp.WithPollingTimeout(20*time.Second)),
		chromedp.Evaluate(`window.__maTimeline.seek(250)`, nil),
		chromedp.Sleep(100*time.Millisecond),
		chromedp.Evaluate(boxX, &x1),
		chromedp.CaptureScreenshot(&shot1),
		chromedp.Sleep(400*time.Millisecond),
		chromedp.Evaluate(boxX, &x1later),
		chromedp.Evaluate(`window.__maTimeline.seek(750)`, nil),
		chromedp.Sleep(100*time.Millisecond),
		chromedp.Evaluate(boxX, &x2),
		chromedp.CaptureScreenshot(&shot2),
	)
	if err != nil {
		t.Fatal(err)
	}
	if x1 < 0 {
		t.Fatal("the animated box is not on the canvas")
	}
	if x1 != x1later {
		t.Errorf("seek(250) did not hold the frame: the box moved from %.1fpx to %.1fpx in 400ms", x1, x1later)
	}
	if x1 != 100 || x2 != 300 {
		t.Errorf("seek(250) / seek(750) put the box at %.1fpx / %.1fpx, want 100 / 300", x1, x2)
	}
	if bytes.Equal(shot1, shot2) {
		t.Error("the frames at 250ms and 750ms are the same picture")
	}
}
