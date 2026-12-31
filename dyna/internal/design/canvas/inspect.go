package canvas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/page"
	cdpruntime "github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/lint"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/ui"
)

const (
	// DefaultInspectWidth is the default viewport width for ordinary single-file HTML inspection.
	DefaultInspectWidth = 1440
	// DefaultInspectHeight is the default viewport height for ordinary HTML and blocks without data-h.
	DefaultInspectHeight = 900
	defaultBlockWidth    = 640
	inspectReadyTimeout  = 20 * time.Second
)

const (
	// SeverityError marks blocking defects that cause inspect to exit 2.
	SeverityError = "error"
	// SeverityAdvisory marks non-blocking findings returned alongside screenshots.
	SeverityAdvisory = "advisory"
)

const (
	RuleHorizontalOverflow = "horizontal-overflow"
	RuleBrokenImage        = "broken-image"
	RuleFontFallback       = "font-fallback"
	RuleTextClipped        = "text-clipped"
	RuleElementOverlap     = "element-overlap"
)

// InspectOptions configures one `dyna design canvas inspect` run.
type InspectOptions struct {
	File   string
	Blocks []string
	Out    string
	Width  int
	Height int
	Env    func(string) string
}

// InspectFinding is one runtime geometry or resource diagnostic found on a rendered target.
type InspectFinding struct {
	Block    string `json:"block,omitempty"`
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Selector string `json:"selector,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// InspectTarget is the rendered screenshot path and diagnostics for one canvas block or HTML file.
type InspectTarget struct {
	Block      string           `json:"block,omitempty"`
	Name       string           `json:"name,omitempty"`
	Width      int              `json:"width"`
	Height     int              `json:"height"`
	Screenshot string           `json:"screenshot"`
	Findings   []InspectFinding `json:"findings"`
}

// InspectResult is the structured output of `dyna design canvas inspect`.
type InspectResult struct {
	File          string          `json:"file"`
	Mode          string          `json:"mode"`
	OutDir        string          `json:"outDir"`
	TempDir       bool            `json:"tempDir"`
	Targets       []InspectTarget `json:"targets"`
	ErrorCount    int             `json:"errorCount"`
	AdvisoryCount int             `json:"advisoryCount"`
}

type inspectPlan struct {
	Mode    string
	AbsFile string
	Items   []inspectPlanItem
}

type inspectPlanItem struct {
	Block    string
	Name     string
	Width    int
	Height   int
	URL      string
	FileName string
}

func parseBlockDim(raw string, fallback int) int {
	v := strings.TrimSpace(raw)
	if v == "" {
		return fallback
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
		return fallback
	}
	rounded := int(math.Round(n))
	if rounded <= 0 {
		return fallback
	}
	return rounded
}

func fileStem(file string) string {
	base := filepath.Base(file)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" || stem == "." || stem == ".." {
		return "page"
	}
	return stem
}

func sanitizeShotName(id string) string {
	r := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "..", "_")
	name := r.Replace(strings.TrimSpace(id))
	if name == "" || name == "." {
		return "block"
	}
	return name
}

func fileURL(absPath, soloID string) string {
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(absPath)}
	if soloID != "" {
		u.RawQuery = url.Values{"solo": {soloID}}.Encode()
	}
	return u.String()
}

func planInspect(opts InspectOptions, html, absFile string) (inspectPlan, error) {
	if opts.Width <= 0 {
		return inspectPlan{}, fmt.Errorf("--width 必须为正整数（当前 %d）", opts.Width)
	}
	if opts.Height <= 0 {
		return inspectPlan{}, fmt.Errorf("--height 必须为正整数（当前 %d）", opts.Height)
	}

	if !lint.IsNewCanvas(html) {
		if len(opts.Blocks) > 0 {
			return inspectPlan{}, fmt.Errorf("%s 不是新画布（未加载 %s），不能使用 --block", opts.File, Script)
		}
		return inspectPlan{
			Mode:    "html",
			AbsFile: absFile,
			Items: []inspectPlanItem{{
				Width:    opts.Width,
				Height:   opts.Height,
				URL:      fileURL(absFile, ""),
				FileName: fileStem(absFile) + ".png",
			}},
		}, nil
	}

	all := lint.TemplateBlockSpans(html)
	if len(all) == 0 {
		return inspectPlan{}, fmt.Errorf("%s 中没有可检查的 <template> 块", opts.File)
	}

	var chosen []lint.BlockSpan
	if len(opts.Blocks) > 0 {
		seen := map[string]bool{}
		for _, id := range opts.Blocks {
			if id == "" {
				return inspectPlan{}, fmt.Errorf("--block 不能为空")
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			sp, err := findUniqueBlock(html, id)
			if err != nil {
				return inspectPlan{}, err
			}
			chosen = append(chosen, sp)
		}
	} else {
		var design []lint.BlockSpan
		for _, sp := range all {
			if _, ok := sp.Attrs["data-state"]; ok {
				design = append(design, sp)
			}
		}
		if len(design) > 0 {
			chosen = design
		} else {
			chosen = all
		}
	}

	items := make([]inspectPlanItem, 0, len(chosen))
	for _, sp := range chosen {
		if sp.ID == "" {
			return inspectPlan{}, fmt.Errorf("%s 存在缺少 id 的 <template> 块，无法通过 ?solo= 渲染", opts.File)
		}
		items = append(items, inspectPlanItem{
			Block:    sp.ID,
			Name:     sp.Attrs["data-name"],
			Width:    parseBlockDim(sp.Attrs["data-w"], defaultBlockWidth),
			Height:   parseBlockDim(sp.Attrs["data-h"], DefaultInspectHeight),
			URL:      fileURL(absFile, sp.ID),
			FileName: sanitizeShotName(sp.ID) + ".png",
		})
	}
	return inspectPlan{
		Mode:    "canvas",
		AbsFile: absFile,
		Items:   items,
	}, nil
}

func finalizeInspectResult(res *InspectResult) {
	res.ErrorCount = 0
	res.AdvisoryCount = 0
	if res.Targets == nil {
		res.Targets = []InspectTarget{}
	}
	for i := range res.Targets {
		if res.Targets[i].Findings == nil {
			res.Targets[i].Findings = []InspectFinding{}
		}
		for j := range res.Targets[i].Findings {
			if res.Targets[i].Findings[j].Block == "" && res.Targets[i].Block != "" {
				res.Targets[i].Findings[j].Block = res.Targets[i].Block
			}
			switch res.Targets[i].Findings[j].Severity {
			case SeverityError:
				res.ErrorCount++
			default:
				res.AdvisoryCount++
			}
		}
	}
}

func inspectExitCode(res InspectResult) int {
	if res.ErrorCount > 0 {
		return 2
	}
	return 0
}

func ensureOutDir(out string) (dir string, isTemp bool, err error) {
	if out != "" {
		if err := os.MkdirAll(out, 0o755); err != nil {
			return "", false, err
		}
		abs, err := filepath.Abs(out)
		if err != nil {
			return out, false, nil
		}
		return abs, false, nil
	}
	dir, err = os.MkdirTemp("", "dyna-canvas-inspect-*")
	if err != nil {
		return "", false, err
	}
	return dir, true, nil
}

// Inspect renders a new canvas (per block via ?solo=<id>) or an ordinary single-file HTML prototype in headless
// Chrome, writes 1:1 PNG screenshots, and evaluates the five geometry/resource diagnostic rules. It wraps
// ui.ErrNoBrowser when no Chrome/Chromium is available or fails to launch.
func Inspect(ctx context.Context, opts InspectOptions) (InspectResult, error) {
	if opts.File == "" {
		return InspectResult{}, fmt.Errorf("缺少 HTML 文件路径")
	}
	if opts.Width == 0 {
		opts.Width = DefaultInspectWidth
	}
	if opts.Height == 0 {
		opts.Height = DefaultInspectHeight
	}
	absFile, err := filepath.Abs(opts.File)
	if err != nil {
		return InspectResult{}, err
	}
	info, err := os.Stat(absFile)
	if err != nil {
		return InspectResult{}, err
	}
	if info.IsDir() {
		return InspectResult{}, fmt.Errorf("%s 是目录，请传入 HTML 文件", opts.File)
	}
	raw, err := os.ReadFile(absFile)
	if err != nil {
		return InspectResult{}, err
	}
	plan, err := planInspect(opts, string(raw), absFile)
	if err != nil {
		return InspectResult{}, err
	}

	env := opts.Env
	if env == nil {
		env = os.Getenv
	}
	chromePath, err := ui.FindChrome(env)
	if err != nil {
		return InspectResult{}, fmt.Errorf("%w: %v", ui.ErrNoBrowser, err)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	// Keep a normal OS window size (tiny windows like 300x120 can stall headless CaptureScreenshot)
	// and apply per-target dimensions via SetDeviceMetricsOverride.
	browserCtx, cancelBrowser := ui.NewChromeContext(
		ctx,
		chromePath,
		chromedp.Flag("hide-scrollbars", true),
		chromedp.WindowSize(DefaultInspectWidth, DefaultInspectHeight),
	)
	defer cancelBrowser()
	if err := chromedp.Run(browserCtx); err != nil {
		return InspectResult{}, fmt.Errorf("%w: %v", ui.ErrNoBrowser, err)
	}

	outDir, isTemp, err := ensureOutDir(opts.Out)
	if err != nil {
		return InspectResult{}, err
	}

	res := InspectResult{
		File:    opts.File,
		Mode:    plan.Mode,
		OutDir:  outDir,
		TempDir: isTemp,
		Targets: make([]InspectTarget, 0, len(plan.Items)),
	}

	for _, item := range plan.Items {
		target, err := inspectOneTarget(browserCtx, plan.Mode, item, outDir)
		if err != nil {
			return InspectResult{}, err
		}
		res.Targets = append(res.Targets, target)
	}
	finalizeInspectResult(&res)
	return res, nil
}

func inspectOneTarget(browserCtx context.Context, mode string, item inspectPlanItem, outDir string) (InspectTarget, error) {
	// Fresh tab per target prevents Poll from matching the previous block's DOM and isolates document.fonts state.
	tabCtx, cancelTab := chromedp.NewContext(browserCtx)
	defer cancelTab()
	ctx, cancel := context.WithTimeout(tabCtx, inspectReadyTimeout+15*time.Second)
	defer cancel()

	var readyExpr string
	if mode == "canvas" {
		readyExpr = `Boolean((document.querySelector('.tc-preview') && document.querySelector('.tc-preview').shadowRoot) || (document.body && document.body.innerText.includes('No item with that id.')))`
	} else {
		readyExpr = `document.readyState === 'complete' && Boolean(document.body)`
	}

	var missingItem bool
	var rawFindings string
	var pngBuf []byte

	step := "init"
	err := chromedp.Run(ctx,
		chromedp.ActionFunc(func(c context.Context) error { step = "viewport"; return nil }),
		emulation.SetDeviceMetricsOverride(int64(item.Width), int64(item.Height), 1, false),
		chromedp.ActionFunc(func(c context.Context) error { step = "navigate"; return nil }),
		chromedp.Navigate(item.URL),
		chromedp.ActionFunc(func(c context.Context) error { step = "wait-ready"; return nil }),
		chromedp.Poll(readyExpr, nil, chromedp.WithPollingTimeout(inspectReadyTimeout)),
		chromedp.ActionFunc(func(c context.Context) error {
			if mode != "canvas" {
				return nil
			}
			return chromedp.Evaluate(`Boolean(!document.querySelector('.tc-preview') && document.body && document.body.innerText.includes('No item with that id.'))`, &missingItem).Do(c)
		}),
		chromedp.ActionFunc(func(c context.Context) error {
			if missingItem {
				return fmt.Errorf("画布未能挂载块 id=%q（canvas.js 仅识别带 data-name 的 <template> 块）", item.Block)
			}
			step = "wait-settle"
			return nil
		}),
		chromedp.Evaluate(waitSettledJS(int(inspectReadyTimeout/time.Millisecond)), nil, func(p *cdpruntime.EvaluateParams) *cdpruntime.EvaluateParams {
			return p.WithAwaitPromise(true)
		}),
		chromedp.ActionFunc(func(c context.Context) error { step = "evaluate"; return nil }),
		chromedp.Evaluate(inspectScript(mode), &rawFindings),
		chromedp.ActionFunc(func(c context.Context) error {
			step = "screenshot"
			var err error
			pngBuf, err = page.CaptureScreenshot().
				WithFormat(page.CaptureScreenshotFormatPng).
				WithClip(&page.Viewport{
					X:      0,
					Y:      0,
					Width:  float64(item.Width),
					Height: float64(item.Height),
					Scale:  1,
				}).Do(c)
			return err
		}),
	)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return InspectTarget{}, fmt.Errorf("渲染超时（%s，步骤 %s）：%s", inspectReadyTimeout, step, item.URL)
		}
		return InspectTarget{}, err
	}

	var findings []InspectFinding
	if err := json.Unmarshal([]byte(rawFindings), &findings); err != nil {
		return InspectTarget{}, fmt.Errorf("解析诊断结果失败: %w", err)
	}
	if findings == nil {
		findings = []InspectFinding{}
	}
	for i := range findings {
		findings[i].Block = item.Block
	}

	shotPath := filepath.Join(outDir, item.FileName)
	if err := os.WriteFile(shotPath, pngBuf, 0o644); err != nil {
		return InspectTarget{}, err
	}
	return InspectTarget{
		Block:      item.Block,
		Name:       item.Name,
		Width:      item.Width,
		Height:     item.Height,
		Screenshot: shotPath,
		Findings:   findings,
	}, nil
}

func waitSettledJS(timeoutMs int) string {
	return fmt.Sprintf(`(async () => {
  const settle = async () => {
    try { if (document.fonts && document.fonts.ready) await document.fonts.ready; } catch {}
    const imgs = [];
    const walk = (root) => {
      if (!root) return;
      for (const img of root.querySelectorAll('img')) imgs.push(img);
      for (const el of root.querySelectorAll('*')) if (el.shadowRoot) walk(el.shadowRoot);
    };
    walk(document);
    await Promise.all(imgs.map((img) => img.complete ? null : new Promise((resolve) => {
      img.addEventListener('load', resolve, { once: true });
      img.addEventListener('error', resolve, { once: true });
    })));
    await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
  };
  await Promise.race([
    settle(),
    new Promise((resolve) => setTimeout(resolve, %d)),
  ]);
  return true;
})()`, timeoutMs)
}

func inspectScript(mode string) string {
	isCanvas := "false"
	if mode == "canvas" {
		isCanvas = "true"
	}
	return `(() => {
  const isCanvas = ` + isCanvas + `;
  const findings = [];
  const skipTags = new Set(['SCRIPT', 'STYLE', 'TEMPLATE', 'NOSCRIPT', 'META', 'LINK', 'TITLE', 'HEAD']);
  const interactiveSelector = 'a,button,input,select,textarea,[role="button"],[role="link"],[role="tab"]';
  const clipSkipTags = new Set(['INPUT', 'TEXTAREA', 'SELECT']);

  const host = isCanvas ? document.querySelector('.tc-preview') : null;
  const frame = isCanvas ? document.querySelector('.tc-frame') : null;
  const root = isCanvas ? (host && host.shadowRoot ? host.shadowRoot : document.body) : document.body;
  const isWrapper = (el) => el === document.documentElement || el === document.body || el === frame || el === host;

  const describe = (el) => {
    if (!el || !el.tagName) return '';
    let s = el.tagName.toLowerCase();
    if (el.id) s += '#' + el.id;
    else if (typeof el.className === 'string' && el.className.trim()) {
      s += '.' + el.className.trim().split(/\s+/).slice(0, 2).join('.');
    }
    return s;
  };

  const normFamily = (name) => String(name || '').trim().replace(/^["']+|["']+$/g, '').toLowerCase();

  const walkElements = (node) => {
    const out = [];
    if (!node) return out;
    for (const el of node.querySelectorAll('*')) {
      if (el instanceof HTMLElement && !skipTags.has(el.tagName)) out.push(el);
    }
    return out;
  };

  const isVisibleChain = (el, checkOpacity) => {
    let cur = el;
    while (cur && cur.nodeType === Node.ELEMENT_NODE) {
      const cs = getComputedStyle(cur);
      if (cs.display === 'none' || cs.visibility === 'hidden') return false;
      if (checkOpacity && parseFloat(cs.opacity) === 0) return false;
      cur = cur.parentElement;
    }
    return true;
  };

  const hasDirectText = (el) => {
    for (const n of el.childNodes) {
      if (n.nodeType === Node.TEXT_NODE && n.nodeValue && n.nodeValue.trim().length > 0) return true;
    }
    return false;
  };

  const directText = (el) => {
    let s = '';
    for (const n of el.childNodes) {
      if (n.nodeType === Node.TEXT_NODE && n.nodeValue) s += n.nodeValue;
    }
    return s;
  };

  const parseUnicodeRanges = (raw) => {
    const s = String(raw || '').trim();
    if (!s) return [[0, 0x10FFFF]];
    const ranges = [];
    for (const part of s.split(',')) {
      const tok = part.trim();
      if (!tok) continue;
      const m = /^u\+([0-9a-f?]{1,6})(?:-([0-9a-f]{1,6}))?$/i.exec(tok);
      if (!m) continue;
      const a = m[1];
      const b = m[2];
      let start;
      let end;
      if (a.includes('?')) {
        if (b || !/^[0-9a-f]*\?+$/i.test(a)) continue;
        start = parseInt(a.replace(/\?/g, '0'), 16);
        end = parseInt(a.replace(/\?/g, 'f'), 16);
      } else if (b) {
        start = parseInt(a, 16);
        end = parseInt(b, 16);
      } else {
        start = parseInt(a, 16);
        end = start;
      }
      if (start <= end && start <= 0x10FFFF) {
        ranges.push([start, Math.min(end, 0x10FFFF)]);
      }
    }
    return ranges.length > 0 ? ranges : [[0, 0x10FFFF]];
  };

  const inRanges = (cp, ranges) => {
    for (const [lo, hi] of ranges) {
      if (cp >= lo && cp <= hi) return true;
    }
    return false;
  };

  const hasVisibleText = (el) => {
    if (hasDirectText(el)) return true;
    const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    let node;
    while ((node = walker.nextNode())) {
      if (!node.nodeValue || !node.nodeValue.trim()) continue;
      const parent = node.parentElement;
      if (parent && !skipTags.has(parent.tagName) && isVisibleChain(parent, false)) return true;
    }
    return false;
  };

  const elements = walkElements(root);

  if (isCanvas && frame) {
    // canvas.js sets overflow:hidden on .tc-frame, so check its scrollWidth against clientWidth directly.
    if (frame.scrollWidth > frame.clientWidth + 1) {
      findings.push({
        rule: 'horizontal-overflow',
        severity: 'error',
        selector: '.tc-frame',
        message: '块根容器横向溢出 ' + Math.round(frame.scrollWidth - frame.clientWidth) + 'px',
        detail: 'scrollWidth=' + Math.round(frame.scrollWidth) + ' clientWidth=' + Math.round(frame.clientWidth),
      });
    }
  } else {
    const docEl = document.documentElement;
    const vpW = window.innerWidth || docEl.clientWidth;
    const rootSW = Math.max(docEl.scrollWidth, document.body ? document.body.scrollWidth : 0);
    if (rootSW > vpW + 1) {
      findings.push({
        rule: 'horizontal-overflow',
        severity: 'error',
        selector: 'document',
        message: '根视口横向溢出 ' + Math.round(rootSW - vpW) + 'px',
        detail: 'scrollWidth=' + Math.round(rootSW) + ' viewportWidth=' + Math.round(vpW),
      });
    }
  }
  for (const el of elements) {
    if (isWrapper(el)) continue;
    if (!isVisibleChain(el, false)) continue;
    const cs = getComputedStyle(el);
    if (cs.overflowX === 'auto' || cs.overflowX === 'scroll' || cs.overflowX === 'hidden' || cs.overflowX === 'clip') continue;
    if (el.clientWidth <= 0) continue;
    if (el.scrollWidth > el.clientWidth + 1) {
      findings.push({
        rule: 'horizontal-overflow',
        severity: 'error',
        selector: describe(el),
        message: '元素横向溢出 ' + Math.round(el.scrollWidth - el.clientWidth) + 'px',
        detail: 'scrollWidth=' + Math.round(el.scrollWidth) + ' clientWidth=' + Math.round(el.clientWidth),
      });
    }
  }

  for (const el of elements) {
    if (el.tagName !== 'IMG') continue;
    if (!isVisibleChain(el, true)) continue;
    if (el.complete && el.naturalWidth === 0) {
      const src = el.currentSrc || el.getAttribute('src') || '';
      findings.push({
        rule: 'broken-image',
        severity: 'error',
        selector: describe(el),
        message: '图片加载失败或为空图',
        detail: src ? 'src=' + src.slice(0, 120) : 'missing src',
      });
    }
  }

  const declaredFaces = new Map();
  const addRangeEntry = (map, fam, rawRange) => {
    if (!fam) return;
    let list = map.get(fam);
    if (!list) {
      list = [];
      map.set(fam, list);
    }
    list.push(parseUnicodeRanges(rawRange));
  };
  const collectFontFaces = (sheets) => {
    if (!sheets) return;
    const walkRules = (rules) => {
      if (!rules) return;
      for (const r of rules) {
        if (r.type === 5 && r.style) {
          addRangeEntry(
            declaredFaces,
            normFamily(r.style.getPropertyValue('font-family')),
            r.style.getPropertyValue('unicode-range'),
          );
        } else if (r.cssRules) {
          walkRules(r.cssRules);
        }
      }
    };
    for (const sheet of sheets) {
      let rules;
      try { rules = sheet.cssRules; } catch { continue; }
      walkRules(rules);
    }
  };
  collectFontFaces(document.styleSheets);
  if (isCanvas && root && root.styleSheets) collectFontFaces(root.styleSheets);

  const remoteFontLinks = [...document.querySelectorAll('link[rel~="stylesheet"][href]')].filter((l) => {
    const href = l.getAttribute('href') || '';
    return /^(?:https?:)?\/\//i.test(href) && /(?:fonts\.googleapis\.com|fonts\.gstatic\.com|fonts\.bunny\.net|use\.typekit\.net|\/fonts?\b)/i.test(href);
  });

  const fontSet = document.fonts ? [...document.fonts] : [];
  if (fontSet.length > 0 || declaredFaces.size > 0 || remoteFontLinks.length > 0) {
    const loadedRanges = new Map();
    const reportedFonts = new Set();
    for (const f of fontSet) {
      const fam = normFamily(f.family);
      if (f.status === 'loaded') addRangeEntry(loadedRanges, fam, f.unicodeRange);
    }
    for (const f of fontSet) {
      const fam = normFamily(f.family);
      if ((f.status === 'error' || f.status === 'loading') && !reportedFonts.has(fam)) {
        reportedFonts.add(fam);
        findings.push({
          rule: 'font-fallback',
          severity: 'error',
          selector: 'document.fonts',
          message: '自定义字体未成功加载: ' + f.family,
          detail: 'status=' + f.status,
        });
      }
    }
    // Check declared @font-face rules against each visible element's code points: Shadow DOM @font-face may be
    // absent from document.fonts, while browsers legitimately keep unmatched unicode-range subsets unloaded.
    if (declaredFaces.size > 0) {
      for (const el of elements) {
        if (!hasDirectText(el) || !isVisibleChain(el, false)) continue;
        const cs = getComputedStyle(el);
        const primary = normFamily((cs.fontFamily || '').split(',')[0]);
        if (!primary || !declaredFaces.has(primary) || reportedFonts.has(primary)) continue;
        const faceRanges = declaredFaces.get(primary);
        const loaded = loadedRanges.get(primary) || [];
        let hitCp = -1;
        for (const ch of directText(el)) {
          if (/\s/.test(ch)) continue;
          const cp = ch.codePointAt(0);
          if (loaded.some((rs) => inRanges(cp, rs))) continue;
          if (faceRanges.some((rs) => inRanges(cp, rs))) {
            hitCp = cp;
            break;
          }
        }
        if (hitCp >= 0) {
          reportedFonts.add(primary);
          findings.push({
            rule: 'font-fallback',
            severity: 'error',
            selector: describe(el),
            message: '元素使用的自定义字体未加载并发生回退: ' + primary,
            detail: 'font-family=' + cs.fontFamily + ' char=U+' + hitCp.toString(16).toUpperCase().padStart(4, '0'),
          });
        }
      }
    }
    for (const l of remoteFontLinks) {
      if (!l.sheet && loadedRanges.size === 0 && !reportedFonts.has(l.href)) {
        reportedFonts.add(l.href);
        findings.push({
          rule: 'font-fallback',
          severity: 'error',
          selector: 'link',
          message: '远程字体样式表加载失败',
          detail: 'href=' + (l.getAttribute('href') || '').slice(0, 120),
        });
      }
    }
  }

  for (const el of elements) {
    if (isWrapper(el) || clipSkipTags.has(el.tagName)) continue;
    if (!isVisibleChain(el, false)) continue;
    if (el.clientWidth <= 0 || el.clientHeight <= 0) continue;
    const cs = getComputedStyle(el);
    const clipX = cs.overflowX === 'hidden' || cs.overflowX === 'clip';
    const clipY = cs.overflowY === 'hidden' || cs.overflowY === 'clip';
    if (!clipX && !clipY) continue;
    if (cs.textOverflow === 'ellipsis') continue;
    const clamp = (cs.webkitLineClamp || cs.getPropertyValue('-webkit-line-clamp') || '').trim();
    if (clamp !== '' && clamp !== 'none' && clamp !== '0') continue;
    const overX = clipX && el.scrollWidth > el.clientWidth + 1;
    const overY = clipY && el.scrollHeight > el.clientHeight + 1;
    if (!overX && !overY) continue;
    if (!hasVisibleText(el)) continue;
    findings.push({
      rule: 'text-clipped',
      severity: 'advisory',
      selector: describe(el),
      message: '文本在无 ellipsis/line-clamp 的容器内被裁切',
      detail: 'scroll=' + Math.round(el.scrollWidth) + 'x' + Math.round(el.scrollHeight) + ' client=' + Math.round(el.clientWidth) + 'x' + Math.round(el.clientHeight),
    });
  }

  const isExcludedSelfOrGlobal = (el) => {
    let cur = el;
    while (cur && cur.nodeType === Node.ELEMENT_NODE) {
      if (cur.hasAttribute('data-allow-overlap')) return true;
      const cs = getComputedStyle(cur);
      if (cs.display === 'none' || cs.visibility === 'hidden' || parseFloat(cs.opacity) === 0 || cs.pointerEvents === 'none') return true;
      cur = cur.parentElement;
    }
    return false;
  };
  const findLCA = (a, b) => {
    const ancestors = new Set();
    let cur = a;
    while (cur) { ancestors.add(cur); cur = cur.parentElement; }
    cur = b;
    while (cur) {
      if (ancestors.has(cur)) return cur;
      cur = cur.parentElement;
    }
    return null;
  };
  const hasPositionedBetween = (el, stop) => {
    let cur = el;
    while (cur && cur !== stop && cur.nodeType === Node.ELEMENT_NODE) {
      const pos = getComputedStyle(cur).position;
      if (pos === 'absolute' || pos === 'fixed') return true;
      cur = cur.parentElement;
    }
    return false;
  };

  const candidates = [];
  for (const el of elements) {
    if (isWrapper(el)) continue;
    const isText = hasDirectText(el);
    const isInteractive = el.matches(interactiveSelector);
    if (!isText && !isInteractive) continue;
    const pos = getComputedStyle(el).position;
    if (pos === 'absolute' || pos === 'fixed') continue;
    if (isExcludedSelfOrGlobal(el)) continue;
    const rect = el.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) continue;
    candidates.push({ el, rect, isText, isInteractive });
  }

  let overlapCount = 0;
  for (let i = 0; i < candidates.length && overlapCount < 50; i++) {
    const a = candidates[i];
    for (let j = i + 1; j < candidates.length && overlapCount < 50; j++) {
      const b = candidates[j];
      if (!a.isText && !b.isText) continue;
      if (a.el.contains(b.el) || b.el.contains(a.el)) continue;
      const ix = Math.min(a.rect.right, b.rect.right) - Math.max(a.rect.left, b.rect.left);
      const iy = Math.min(a.rect.bottom, b.rect.bottom) - Math.max(a.rect.top, b.rect.top);
      if (ix <= 2 || iy <= 2) continue;
      const lca = findLCA(a.el, b.el);
      if (hasPositionedBetween(a.el, lca) || hasPositionedBetween(b.el, lca)) continue;
      overlapCount++;
      findings.push({
        rule: 'element-overlap',
        severity: 'advisory',
        selector: describe(a.el) + ' <> ' + describe(b.el),
        message: '可见元素包围盒重叠 ' + Math.round(ix) + 'x' + Math.round(iy) + 'px',
        detail: 'overlap=' + Math.round(ix) + 'x' + Math.round(iy),
      });
    }
  }

  return JSON.stringify(findings);
})()`
}

func renderInspectText(res InspectResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "design canvas inspect: %s (mode=%s, targets=%d, errors=%d, advisories=%d)\n",
		res.File, res.Mode, len(res.Targets), res.ErrorCount, res.AdvisoryCount)
	fmt.Fprintf(&b, "screenshots: %s\n", res.OutDir)
	for _, tgt := range res.Targets {
		label := tgt.Block
		if label == "" {
			label = fileStem(res.File)
		}
		if len(tgt.Findings) == 0 {
			fmt.Fprintf(&b, "- %s (%d×%d) -> %s (ok)\n", label, tgt.Width, tgt.Height, tgt.Screenshot)
			continue
		}
		fmt.Fprintf(&b, "- %s (%d×%d) -> %s\n", label, tgt.Width, tgt.Height, tgt.Screenshot)
		for _, f := range tgt.Findings {
			line := fmt.Sprintf("  [%s] %s: %s", f.Severity, f.Rule, f.Message)
			if f.Selector != "" {
				line += fmt.Sprintf(" (%s)", f.Selector)
			}
			if f.Detail != "" {
				line += fmt.Sprintf(" [%s]", f.Detail)
			}
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.String()
}
