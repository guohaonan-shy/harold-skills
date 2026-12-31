package canvas

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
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
	if _, err := os.Stat(filepath.Join(dir, "proto.png")); err == nil {
		t.Fatal("should not write screenshot when browser missing")
	}
}

type domNodeSpec struct {
	Tag          string            `json:"tag,omitempty"`
	ID           string            `json:"id,omitempty"`
	Class        string            `json:"class,omitempty"`
	Text         string            `json:"text,omitempty"`
	Attrs        map[string]string `json:"attrs,omitempty"`
	Style        map[string]string `json:"style,omitempty"`
	ClientWidth  float64           `json:"clientWidth,omitempty"`
	ClientHeight float64           `json:"clientHeight,omitempty"`
	ScrollWidth  float64           `json:"scrollWidth,omitempty"`
	ScrollHeight float64           `json:"scrollHeight,omitempty"`
	Rect         *domRectSpec      `json:"rect,omitempty"`
	Children     []domNodeSpec     `json:"children,omitempty"`
}

type domRectSpec struct {
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func runInspectScriptCases(t *testing.T, cases map[string][]domNodeSpec) map[string][]InspectFinding {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not on PATH")
	}
	payload, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const cases = JSON.parse(fs.readFileSync(0, 'utf8'));
const Node = { ELEMENT_NODE: 1, TEXT_NODE: 3 };
const NodeFilter = { SHOW_TEXT: 4 };
const styleDefaults = {
  display: 'block',
  visibility: 'visible',
  opacity: '1',
  pointerEvents: 'auto',
  position: 'static',
  overflowX: 'visible',
  overflowY: 'visible',
  textOverflow: 'clip',
  webkitLineClamp: '',
  fontFamily: 'sans-serif',
};
class TextNode {
  constructor(value, parent) {
    this.nodeType = Node.TEXT_NODE;
    this.nodeValue = value;
    this.parentElement = parent;
  }
}
class HTMLElement {
  constructor(spec, parent) {
    this.nodeType = Node.ELEMENT_NODE;
    this.tagName = (spec.tag || 'div').toUpperCase();
    this.id = spec.id || '';
    this.className = spec.class || '';
    this.parentElement = parent || null;
    this.attrs = spec.attrs || {};
    this.style = Object.assign({}, styleDefaults, spec.style || {});
    this.clientWidth = spec.clientWidth || 0;
    this.clientHeight = spec.clientHeight || 0;
    this.scrollWidth = spec.scrollWidth || 0;
    this.scrollHeight = spec.scrollHeight || 0;
    this.rect = spec.rect || { left: 0, top: 0, width: 0, height: 0 };
    this.childNodes = [];
    this.children = [];
    if (spec.text !== undefined) {
      this.childNodes.push(new TextNode(spec.text, this));
    }
    for (const c of (spec.children || [])) {
      const child = new HTMLElement(c, this);
      this.childNodes.push(child);
      this.children.push(child);
    }
  }
  hasAttribute(name) {
    return Object.prototype.hasOwnProperty.call(this.attrs, name);
  }
  getAttribute(name) {
    return this.hasAttribute(name) ? this.attrs[name] : null;
  }
  getBoundingClientRect() {
    const { left, top, width, height } = this.rect;
    return { left, top, width, height, right: left + width, bottom: top + height };
  }
  contains(other) {
    let cur = other;
    while (cur) {
      if (cur === this) return true;
      cur = cur.parentElement;
    }
    return false;
  }
  matches(selector) {
    const tag = this.tagName.toLowerCase();
    return selector.split(',').some((raw) => {
      const s = raw.trim();
      const roleMatch = /^\[role="([^"]+)"\]$/.exec(s);
      if (roleMatch) return this.getAttribute('role') === roleMatch[1];
      return tag === s;
    });
  }
  querySelectorAll(selector) {
    if (selector !== '*') return [];
    const out = [];
    const walk = (el) => {
      for (const ch of el.children) {
        out.push(ch);
        walk(ch);
      }
    };
    walk(this);
    return out;
  }
}
const getComputedStyle = (el) => {
  const s = el.style || styleDefaults;
  return Object.assign({}, s, {
    getPropertyValue(prop) {
      if (Object.prototype.hasOwnProperty.call(s, prop)) return s[prop];
      return '';
    },
  });
};
const evalInspect = () => ` + inspectScript("html") + `;
const results = {};
for (const [name, specs] of Object.entries(cases)) {
  const documentElement = new HTMLElement({ tag: 'html', clientWidth: 1440, clientHeight: 900, scrollWidth: 1440, scrollHeight: 900 });
  const body = new HTMLElement({ tag: 'body', clientWidth: 1440, clientHeight: 900, scrollWidth: 1440, scrollHeight: 900, children: specs }, documentElement);
  documentElement.children.push(body);
  globalThis.Node = Node;
  globalThis.NodeFilter = NodeFilter;
  globalThis.HTMLElement = HTMLElement;
  globalThis.getComputedStyle = getComputedStyle;
  globalThis.window = { innerWidth: 1440 };
  globalThis.document = {
    documentElement,
    body,
    styleSheets: [],
    fonts: [],
    querySelector: () => null,
    querySelectorAll: () => [],
    createTreeWalker(root) {
      const list = [];
      const walk = (el) => {
        for (const n of el.childNodes) {
          if (n.nodeType === Node.TEXT_NODE) list.push(n);
          else if (n.nodeType === Node.ELEMENT_NODE) walk(n);
        }
      };
      walk(root);
      let idx = 0;
      return { nextNode: () => (idx < list.length ? list[idx++] : null) };
    },
  };
  results[name] = JSON.parse(evalInspect());
}
process.stdout.write(JSON.stringify(results));
`
	cmd := exec.Command(node, "-e", script)
	cmd.Stdin = strings.NewReader(string(payload))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node inspect script failed: %v\n%s", err, out)
	}
	var got map[string][]InspectFinding
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("unmarshal node output: %v\n%s", err, out)
	}
	return got
}

func findingsByRule(findings []InspectFinding, rule string) []InspectFinding {
	var out []InspectFinding
	for _, f := range findings {
		if f.Rule == rule {
			out = append(out, f)
		}
	}
	return out
}

func TestInspectTextClippedFilterLogic(t *testing.T) {
	box := func(style map[string]string, cw, ch, sw, sh float64, text string) domNodeSpec {
		return domNodeSpec{
			Tag:          "div",
			ID:           "t",
			Text:         text,
			Style:        style,
			ClientWidth:  cw,
			ClientHeight: ch,
			ScrollWidth:  sw,
			ScrollHeight: sh,
		}
	}
	cases := map[string]struct {
		nodes []domNodeSpec
		want  bool
	}{
		"horizontal delta 1px ignored": {
			nodes: []domNodeSpec{box(map[string]string{"overflowX": "hidden"}, 100, 20, 101, 20, "hi")},
		},
		"horizontal delta 1.5px reported": {
			nodes: []domNodeSpec{box(map[string]string{"overflowX": "hidden"}, 100, 20, 101.5, 20, "hi")},
			want:  true,
		},
		"horizontal delta 2px reported": {
			nodes: []domNodeSpec{box(map[string]string{"overflowX": "hidden"}, 100, 20, 102, 20, "hi")},
			want:  true,
		},
		"vertical delta 1px ignored": {
			nodes: []domNodeSpec{box(map[string]string{"overflowY": "hidden"}, 100, 20, 100, 21, "hi")},
		},
		"vertical delta 2px reported": {
			nodes: []domNodeSpec{box(map[string]string{"overflowY": "hidden"}, 100, 20, 100, 22, "hi")},
			want:  true,
		},
		"overflow clip triggers": {
			nodes: []domNodeSpec{box(map[string]string{"overflowX": "clip"}, 100, 20, 102, 20, "hi")},
			want:  true,
		},
		"overflow auto ignored": {
			nodes: []domNodeSpec{box(map[string]string{"overflowX": "auto"}, 100, 20, 140, 20, "hi")},
		},
		"overflow scroll ignored": {
			nodes: []domNodeSpec{box(map[string]string{"overflowY": "scroll"}, 100, 20, 100, 60, "hi")},
		},
		"overflow visible ignored": {
			nodes: []domNodeSpec{box(map[string]string{"overflowX": "visible"}, 100, 20, 140, 20, "hi")},
		},
		"overflowX hidden ignores vertical-only overflow": {
			nodes: []domNodeSpec{box(map[string]string{"overflowX": "hidden", "overflowY": "visible"}, 100, 20, 100, 40, "hi")},
		},
		"ellipsis exempts": {
			nodes: []domNodeSpec{box(map[string]string{"overflowX": "hidden", "textOverflow": "ellipsis"}, 100, 20, 150, 20, "long")},
		},
		"webkitLineClamp exempts": {
			nodes: []domNodeSpec{box(map[string]string{"overflowY": "hidden", "webkitLineClamp": "2"}, 100, 40, 100, 80, "long")},
		},
		"dash webkit-line-clamp property exempts": {
			nodes: []domNodeSpec{box(map[string]string{"overflowY": "hidden", "-webkit-line-clamp": "3"}, 100, 40, 100, 80, "long")},
		},
		"webkitLineClamp none does not exempt": {
			nodes: []domNodeSpec{box(map[string]string{"overflowY": "hidden", "webkitLineClamp": "none"}, 100, 40, 100, 80, "long")},
			want:  true,
		},
		"webkitLineClamp 0 does not exempt": {
			nodes: []domNodeSpec{box(map[string]string{"overflowY": "hidden", "webkitLineClamp": "0"}, 100, 40, 100, 80, "long")},
			want:  true,
		},
		"display none ignored": {
			nodes: []domNodeSpec{box(map[string]string{"overflowX": "hidden", "display": "none"}, 100, 20, 140, 20, "hi")},
		},
		"visibility hidden ignored": {
			nodes: []domNodeSpec{box(map[string]string{"overflowX": "hidden", "visibility": "hidden"}, 100, 20, 140, 20, "hi")},
		},
		"whitespace only ignored": {
			nodes: []domNodeSpec{box(map[string]string{"overflowX": "hidden"}, 100, 20, 140, 20, "   ")},
		},
		"input tag ignored": {
			nodes: []domNodeSpec{{
				Tag: "input", Text: "long", Style: map[string]string{"overflowX": "hidden"},
				ClientWidth: 100, ClientHeight: 20, ScrollWidth: 140, ScrollHeight: 20,
			}},
		},
		"zero client size ignored": {
			nodes: []domNodeSpec{box(map[string]string{"overflowX": "hidden"}, 0, 20, 140, 20, "hi")},
		},
		"visible descendant text triggers": {
			nodes: []domNodeSpec{{
				Tag: "div", ID: "wrap", Style: map[string]string{"overflowX": "hidden"},
				ClientWidth: 100, ClientHeight: 20, ScrollWidth: 140, ScrollHeight: 20,
				Children: []domNodeSpec{{Tag: "span", Text: "child"}},
			}},
			want: true,
		},
		"hidden descendant text ignored": {
			nodes: []domNodeSpec{{
				Tag: "div", ID: "wrap", Style: map[string]string{"overflowX": "hidden"},
				ClientWidth: 100, ClientHeight: 20, ScrollWidth: 140, ScrollHeight: 20,
				Children: []domNodeSpec{{Tag: "span", Text: "child", Style: map[string]string{"visibility": "hidden"}}},
			}},
		},
	}

	input := make(map[string][]domNodeSpec, len(cases))
	for name, tc := range cases {
		input[name] = tc.nodes
	}
	got := runInspectScriptCases(t, input)
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			hits := findingsByRule(got[name], RuleTextClipped)
			if tc.want {
				if len(hits) != 1 || hits[0].Severity != SeverityAdvisory {
					t.Fatalf("got %+v, want 1 advisory text-clipped finding", hits)
				}
				return
			}
			if len(hits) != 0 {
				t.Fatalf("got %+v, want no text-clipped finding", hits)
			}
		})
	}
}

func TestInspectElementOverlapFilterLogic(t *testing.T) {
	el := func(id, tag, text string, rect domRectSpec, style map[string]string, attrs map[string]string) domNodeSpec {
		return domNodeSpec{
			Tag:   tag,
			ID:    id,
			Text:  text,
			Rect:  &rect,
			Style: style,
			Attrs: attrs,
		}
	}
	base := domRectSpec{Left: 0, Top: 0, Width: 100, Height: 40}
	hitRect := domRectSpec{Left: 97, Top: 37, Width: 100, Height: 40}
	fracRect := domRectSpec{Left: 97.9, Top: 37.9, Width: 100, Height: 40}
	edgeX := domRectSpec{Left: 98, Top: 0, Width: 100, Height: 40}
	edgeY := domRectSpec{Left: 0, Top: 38, Width: 100, Height: 40}

	cases := map[string]struct {
		nodes []domNodeSpec
		want  bool
	}{
		"text and text overlap 3x3 reported": {
			nodes: []domNodeSpec{el("a", "p", "one", base, nil, nil), el("b", "p", "two", hitRect, nil, nil)},
			want:  true,
		},
		"text and text overlap 2.1x2.1 reported": {
			nodes: []domNodeSpec{el("a", "p", "one", base, nil, nil), el("b", "p", "two", fracRect, nil, nil)},
			want:  true,
		},
		"horizontal intersection 2px ignored": {
			nodes: []domNodeSpec{el("a", "p", "one", base, nil, nil), el("b", "p", "two", edgeX, nil, nil)},
		},
		"vertical intersection 2px ignored": {
			nodes: []domNodeSpec{el("a", "p", "one", base, nil, nil), el("b", "p", "two", edgeY, nil, nil)},
		},
		"text and interactive button reported": {
			nodes: []domNodeSpec{el("a", "p", "label", base, nil, nil), el("b", "button", "", hitRect, nil, nil)},
			want:  true,
		},
		"text and role button reported": {
			nodes: []domNodeSpec{el("a", "p", "label", base, nil, nil), el("b", "div", "", hitRect, nil, map[string]string{"role": "button"})},
			want:  true,
		},
		"two interactive controls without direct text ignored": {
			nodes: []domNodeSpec{el("a", "button", "", base, nil, nil), el("b", "a", "", hitRect, nil, nil)},
		},
		"self position absolute ignored": {
			nodes: []domNodeSpec{el("a", "p", "one", base, nil, nil), el("b", "p", "two", hitRect, map[string]string{"position": "absolute"}, nil)},
		},
		"self position fixed ignored": {
			nodes: []domNodeSpec{el("a", "p", "one", base, nil, nil), el("b", "p", "two", hitRect, map[string]string{"position": "fixed"}, nil)},
		},
		"non-common ancestor position absolute ignored": {
			nodes: []domNodeSpec{
				el("a", "p", "one", base, nil, nil),
				{Tag: "div", Style: map[string]string{"position": "absolute"}, Children: []domNodeSpec{el("b", "p", "two", hitRect, nil, nil)}},
			},
		},
		"non-common ancestor position fixed ignored": {
			nodes: []domNodeSpec{
				el("a", "p", "one", base, nil, nil),
				{Tag: "div", Style: map[string]string{"position": "fixed"}, Children: []domNodeSpec{el("b", "p", "two", hitRect, nil, nil)}},
			},
		},
		"common ancestor position absolute still reported": {
			nodes: []domNodeSpec{{
				Tag:      "div",
				Style:    map[string]string{"position": "absolute"},
				Children: []domNodeSpec{el("a", "p", "one", base, nil, nil), el("b", "p", "two", hitRect, nil, nil)},
			}},
			want: true,
		},
		"self opacity 0 ignored": {
			nodes: []domNodeSpec{el("a", "p", "one", base, nil, nil), el("b", "p", "two", hitRect, map[string]string{"opacity": "0"}, nil)},
		},
		"ancestor opacity 0 ignored": {
			nodes: []domNodeSpec{
				el("a", "p", "one", base, nil, nil),
				{Tag: "div", Style: map[string]string{"opacity": "0"}, Children: []domNodeSpec{el("b", "p", "two", hitRect, nil, nil)}},
			},
		},
		"self visibility hidden ignored": {
			nodes: []domNodeSpec{el("a", "p", "one", base, nil, nil), el("b", "p", "two", hitRect, map[string]string{"visibility": "hidden"}, nil)},
		},
		"ancestor visibility hidden ignored": {
			nodes: []domNodeSpec{
				el("a", "p", "one", base, nil, nil),
				{Tag: "div", Style: map[string]string{"visibility": "hidden"}, Children: []domNodeSpec{el("b", "p", "two", hitRect, nil, nil)}},
			},
		},
		"self pointer-events none ignored": {
			nodes: []domNodeSpec{el("a", "p", "one", base, nil, nil), el("b", "p", "two", hitRect, map[string]string{"pointerEvents": "none"}, nil)},
		},
		"ancestor pointer-events none ignored": {
			nodes: []domNodeSpec{
				el("a", "p", "one", base, nil, nil),
				{Tag: "div", Style: map[string]string{"pointerEvents": "none"}, Children: []domNodeSpec{el("b", "p", "two", hitRect, nil, nil)}},
			},
		},
		"self data-allow-overlap ignored": {
			nodes: []domNodeSpec{el("a", "p", "one", base, nil, map[string]string{"data-allow-overlap": ""}), el("b", "p", "two", hitRect, nil, nil)},
		},
		"ancestor data-allow-overlap ignored": {
			nodes: []domNodeSpec{
				{Tag: "div", Attrs: map[string]string{"data-allow-overlap": ""}, Children: []domNodeSpec{el("a", "p", "one", base, nil, nil)}},
				el("b", "p", "two", hitRect, nil, nil),
			},
		},
		"ancestor-descendant text ignored": {
			nodes: []domNodeSpec{{
				Tag: "div", ID: "parent", Text: "outer", Rect: &base,
				Children: []domNodeSpec{el("child", "span", "inner", base, nil, nil)},
			}},
		},
		"ancestor-descendant text and button ignored": {
			nodes: []domNodeSpec{{
				Tag: "div", ID: "parent", Text: "outer", Rect: &base,
				Children: []domNodeSpec{el("child", "button", "", base, nil, nil)},
			}},
		},
		"zero rect ignored": {
			nodes: []domNodeSpec{el("a", "p", "one", base, nil, nil), el("b", "p", "two", domRectSpec{Left: 0, Top: 0, Width: 0, Height: 40}, nil, nil)},
		},
	}

	input := make(map[string][]domNodeSpec, len(cases))
	for name, tc := range cases {
		input[name] = tc.nodes
	}
	got := runInspectScriptCases(t, input)
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			hits := findingsByRule(got[name], RuleElementOverlap)
			if tc.want {
				if len(hits) != 1 || hits[0].Severity != SeverityAdvisory {
					t.Fatalf("got %+v, want 1 advisory element-overlap finding", hits)
				}
				return
			}
			if len(hits) != 0 {
				t.Fatalf("got %+v, want no element-overlap finding", hits)
			}
		})
	}
}
