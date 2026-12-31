package lint

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/jsx"
)

// A new canvas is a page that loads the canvas script (canvas.js) and draws every design as one <template> block.
// The canvas shows each block in a frame of its own width, but the browser window stays the browser's: a block that
// asks the window for its size (a media query, a viewport unit, a fixed position, a script reading the window)
// silently shows another device's layout. So for a new canvas the lint checks, block by block, those window reads,
// the block labels, and the existing rules; an old canvas (no canvas.js) is linted exactly as before.

// inTag is the rest of an opening tag up to its ">": a ">" inside a quoted attribute value (a block named
// "Login > form") is part of the value, not the tag's end.
const inTag = `(?:[^>"']|"[^"]*"|'[^']*')*`

var (
	reAttr         = jsx.Re(`([\w:-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`, "")
	reScriptBody   = jsx.Re(`<script\b`+inTag+`>([\s\S]*?)</script>`, "i")
	reSetup        = jsx.Re(`^(?:(?:window|globalThis)\s*\.\s*)?taste\s*\.\s*setup\s*\(\s*(?:"([^"]*)"|'([^']*)'|`+"`([^`$]*)`"+`)`, "")
	reLinkTag      = jsx.Re(`<link\b`+inTag+`>`, "i")
	reStylesheet   = jsx.Re(`\brel\s*=\s*["']?stylesheet\b`, "i")
	reHref         = jsx.Re(`\bhref\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`, "i")
	reRemote       = jsx.Re(`^(?:[a-z][a-z0-9+.-]*:|//)`, "i")
	reMediaRule    = jsx.Re(`@media\b([^{;]*)`, "i")
	reMediaAttr    = jsx.Re(`\bmedia\s*=\s*(?:"([^"]*)"|'([^']*)')`, "i")
	reMatchMedia   = jsx.Re(`\bmatchMedia\s*\(\s*(?:"([^"]*)"|'([^']*)'|`+"`([^`]*)`"+`)?`, "")
	reQueryGroup   = jsx.Re(`\(([^()]*)\)`, "")
	reQueryValue   = jsx.Re(`[\d.]+[a-z%]*`, "i")
	reQueryWord    = jsx.Re(`[a-z][a-z-]*`, "i")
	reViewportUnit = jsx.Re(`(?:\b\d+(?:\.\d+)?|\.\d+)[sld]?v(?:w|h|i|b|min|max)\b`, "i")
	reFixed        = jsx.Re(`position\s*[:=]\s*["']?fixed\b`, "i")
	reURL          = jsx.Re(`url\(\s*(?:"[^"]*"|'[^']*'|[^)]*)\)`, "i")
	reWindowSize   = jsx.Re(`\b(?:inner|outer)(?:Width|Height)\b|\bvisualViewport\b|\bscreen\.(?:avail)?(?:[Ww]idth|[Hh]eight)\b|\b(?:documentElement|body)\.client(?:Width|Height)\b`, "")
)

var devices = map[string]bool{"desktop": true, "tablet": true, "mobile": true}

const fixWindow = "Blocks render inside the canvas, where the window is the browser's, not the block's: this reads the window and silently shows another device's layout."

// canvasRules are the new canvas's own rules: id → severity and why (what is wrong, then how to fix it).
var canvasRules = map[string]struct{ severity, why string }{
	"canvas-media-query":        {"P0", fixWindow + " Draw one block per device at its own data-w instead of a media query (prefers-reduced-motion is fine)."},
	"canvas-viewport-unit":      {"P0", fixWindow + " Use px or % of the block instead of vw/vh and their variants; a full-screen block is height: 100% with data-h set."},
	"canvas-fixed-position":     {"P0", fixWindow + " A bar fixed to the window bottom is position: absolute at the block's bottom, with data-h the viewport height."},
	"canvas-window-size-script": {"P0", fixWindow + " Read the block's own size (its element, ResizeObserver), not the window's."},
	"canvas-color-scheme":       {"P0", "Blocks render inside the canvas, where prefers-color-scheme is the browser's light/dark, so a dark block shows light. Draw dark as its own block (same data-state, its own id) with the dark colours written out."},
	"canvas-block-unlabeled":    {"P0", "A design block carries all three of data-page, data-device and data-state (a block with none of them, like a palette, is not a design). Add the missing ones."},
	"canvas-device-invalid":     {"P0", "data-device is one of desktop, tablet, mobile."},
	"canvas-id-duplicate":       {"P0", "Every block has its own id: the same state on two devices is two blocks, same data-state, different id."},
	"canvas-width-missing":      {"P0", "A design block says its viewport width in data-w (a number, e.g. data-w=\"390\")."},
	"canvas-name-missing":       {"P0", "A design block has data-name: the line people see and copy on the canvas, naming page, device with width, and state."},
}

// IsNewCanvas reports whether the page loads canvas.js (ignoring HTML comments).
func IsNewCanvas(html string) bool { return isNewCanvas(html) }

// isNewCanvas is whether the page loads canvas.js.
func isNewCanvas(html string) bool {
	for i := 0; i < len(html); {
		if html[i] != '<' {
			i++
			continue
		}
		if strings.HasPrefix(html[i:], "<!--") {
			if end := strings.Index(html[i+4:], "-->"); end >= 0 {
				i += 4 + end + 3
				continue
			}
			break
		}
		if i+1 < len(html) && html[i+1] == '/' {
			if i+2 < len(html) && isASCIILetter(html[i+2]) {
				if tagEnd, ok := scanOpenTagEnd(html, i+2); ok {
					i = tagEnd + 1
					continue
				}
				break
			}
			i++
			continue
		}
		if i+1 < len(html) && isASCIILetter(html[i+1]) {
			tagName, nameEnd, tagEnd, ok := parseOpenTag(html, i)
			if !ok {
				break
			}
			if strings.EqualFold(tagName, "script") {
				if src, quoted, endsAtClose, hasSrc := findTagAttr(html[nameEnd:tagEnd], "src"); hasSrc {
					if !quoted && endsAtClose && strings.HasSuffix(src, "/") {
						src = src[:len(src)-1]
					}
					if isCanvasScriptSrc(src) {
						return true
					}
				}
			}
			if isRawTextTag(tagName) {
				_, closeEnd, _ := findRawTextClose(html, tagEnd+1, tagName)
				i = closeEnd
				continue
			}
			i = tagEnd + 1
			continue
		}
		i++
	}
	return false
}

// BlankComments returns html with every HTML comment replaced by spaces (preserving newlines) so byte offsets and line
// numbers remain aligned with html.
func BlankComments(html string) string { return blankComments(html) }

// LineOf returns the 1-based line number of byteIdx in html.
func LineOf(html string, byteIdx int) int { return lineOf(html, byteIdx) }

// BlockSpan describes one <template> block's byte ranges and parsed attributes in a canvas HTML file.
type BlockSpan struct {
	Start      int
	End        int
	OpenStart  int
	OpenEnd    int
	InnerStart int
	InnerEnd   int
	ID         string
	Attrs      map[string]string
}

// TemplateBlockSpans returns every <template> block outside HTML comments with exact byte offsets and lowercased
// attribute keys.
func TemplateBlockSpans(html string) []BlockSpan {
	var out []BlockSpan
	for _, ix := range templateSpans(html) {
		attrs := map[string]string{}
		for _, a := range reAttr.FindAllStringSubmatch(html[ix[2]:ix[3]], -1) {
			attrs[strings.ToLower(a[1])] = a[2] + a[3] + a[4]
		}
		out = append(out, BlockSpan{
			Start:      ix[0],
			End:        ix[1],
			OpenStart:  ix[2],
			OpenEnd:    ix[3],
			InnerStart: ix[4],
			InnerEnd:   ix[5],
			ID:         attrs["id"],
			Attrs:      attrs,
		})
	}
	return out
}

// SetupSpan describes one taste.setup('<id>', ...) call outside <template> blocks and HTML comments.
type SetupSpan struct {
	ID    string
	Start int
	End   int
}

// PageSetupSpans returns the byte ranges of all inline taste.setup('<id>', ...) calls outside <template> blocks and
// HTML comments (scripts with src= are skipped).
func PageSetupSpans(html string) []SetupSpan {
	var out []SetupSpan
	for _, sp := range inlineScriptSpans(html) {
		for _, c := range setupCalls(html[sp.bodyStart:sp.bodyEnd]) {
			out = append(out, SetupSpan{ID: c.id, Start: sp.bodyStart + c.start, End: sp.bodyStart + c.end})
		}
	}
	return out
}

type scriptSpan struct {
	bodyStart int
	bodyEnd   int
}

func inlineScriptSpans(html string) []scriptSpan {
	bare := []byte(blankComments(html))
	for _, ix := range templateSpans(html) {
		for i := ix[0]; i < ix[1]; i++ {
			if bare[i] != '\n' {
				bare[i] = ' '
			}
		}
	}
	s := string(bare)
	var out []scriptSpan
	for i := 0; i < len(s); {
		if s[i] != '<' {
			i++
			continue
		}
		if i+1 < len(s) && s[i+1] == '/' {
			if i+2 < len(s) && isASCIILetter(s[i+2]) {
				if tagEnd, ok := scanOpenTagEnd(s, i+2); ok {
					i = tagEnd + 1
					continue
				}
				break
			}
			i++
			continue
		}
		if i+1 < len(s) && isASCIILetter(s[i+1]) {
			tagName, nameEnd, tagEnd, ok := parseOpenTag(s, i)
			if !ok {
				break
			}
			if isRawTextTag(tagName) {
				closeStart, closeEnd, found := findRawTextClose(s, tagEnd+1, tagName)
				if strings.EqualFold(tagName, "script") && found {
					if _, _, _, hasSrc := findTagAttr(html[nameEnd:tagEnd], "src"); !hasSrc {
						out = append(out, scriptSpan{bodyStart: tagEnd + 1, bodyEnd: closeStart})
					}
				}
				i = closeEnd
				continue
			}
			i = tagEnd + 1
			continue
		}
		i++
	}
	return out
}

type block struct {
	label string            // id, or "#n" when the block has none
	attrs map[string]string // attribute → value; present even when empty
	inner string
	start int // byte offset of inner in the page
}

// blankComments is html with every HTML comment turned into spaces (newlines kept), so offsets and lines still match
// html: a "<template>" or "canvas.js" written in a comment is prose, not markup.
func blankComments(html string) string {
	return reComment.ReplaceAllStringFunc(html, func(c string) string {
		b := []byte(c)
		for i := range b {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
		return string(b)
	})
}

// templateSpans is where each top-level <template> block sits in html, skipping HTML comments, raw text element
// bodies, and quoted attribute values, and matching nested <template> tags by depth.
func templateSpans(html string) [][]int {
	var out [][]int
	depth := 0
	var start, openStart, openEnd, innerStart int
	for i := 0; i < len(html); {
		if html[i] != '<' {
			i++
			continue
		}
		if strings.HasPrefix(html[i:], "<!--") {
			if end := strings.Index(html[i+4:], "-->"); end >= 0 {
				i += 4 + end + 3
				continue
			}
			break
		}
		if i+1 < len(html) && html[i+1] == '/' {
			if end, ok := matchCloseTagEnd(html, i, "template"); ok {
				if depth > 0 {
					depth--
					if depth == 0 {
						out = append(out, []int{start, end, openStart, openEnd, innerStart, i})
					}
				}
				i = end
				continue
			}
			if i+2 < len(html) && isASCIILetter(html[i+2]) {
				if tagEnd, ok := scanOpenTagEnd(html, i+2); ok {
					i = tagEnd + 1
					continue
				}
				break
			}
			i++
			continue
		}
		if i+1 < len(html) && isASCIILetter(html[i+1]) {
			tagName, nameEnd, tagEnd, ok := parseOpenTag(html, i)
			if !ok {
				break
			}
			if isRawTextTag(tagName) {
				_, closeEnd, _ := findRawTextClose(html, tagEnd+1, tagName)
				i = closeEnd
				continue
			}
			if strings.EqualFold(tagName, "template") {
				if depth == 0 {
					start, openStart, openEnd, innerStart = i, nameEnd, tagEnd, tagEnd+1
				}
				depth++
			}
			i = tagEnd + 1
			continue
		}
		i++
	}
	return out
}

func isRawTextTag(name string) bool {
	switch strings.ToLower(name) {
	case "script", "style", "textarea", "title", "xmp", "noembed", "noframes", "iframe":
		return true
	}
	return false
}

func parseOpenTag(html string, i int) (name string, nameEnd int, tagEnd int, ok bool) {
	nameStart := i + 1
	nameEnd = nameStart
	for nameEnd < len(html) && !isTagNameDelim(html[nameEnd]) {
		nameEnd++
	}
	tagEnd, ok = scanOpenTagEnd(html, nameEnd)
	if !ok {
		return "", 0, 0, false
	}
	return html[nameStart:nameEnd], nameEnd, tagEnd, true
}

func findTagAttr(rawAttrs, target string) (val string, quoted bool, endsAtClose bool, ok bool) {
	for i := 0; i < len(rawAttrs); {
		for i < len(rawAttrs) && (isHTMLSpace(rawAttrs[i]) || rawAttrs[i] == '/') {
			i++
		}
		if i >= len(rawAttrs) {
			break
		}
		nameStart := i
		for i < len(rawAttrs) && !isHTMLSpace(rawAttrs[i]) && rawAttrs[i] != '=' && rawAttrs[i] != '/' {
			i++
		}
		name := rawAttrs[nameStart:i]
		for i < len(rawAttrs) && isHTMLSpace(rawAttrs[i]) {
			i++
		}
		hasVal := false
		q := false
		v := ""
		if i < len(rawAttrs) && rawAttrs[i] == '=' {
			hasVal = true
			i++
			for i < len(rawAttrs) && isHTMLSpace(rawAttrs[i]) {
				i++
			}
			if i < len(rawAttrs) && (rawAttrs[i] == '"' || rawAttrs[i] == '\'') {
				quote := rawAttrs[i]
				q = true
				i++
				vStart := i
				for i < len(rawAttrs) && rawAttrs[i] != quote {
					i++
				}
				v = rawAttrs[vStart:i]
				if i < len(rawAttrs) {
					i++
				}
			} else {
				vStart := i
				for i < len(rawAttrs) && !isHTMLSpace(rawAttrs[i]) {
					i++
				}
				v = rawAttrs[vStart:i]
			}
		}
		if strings.EqualFold(name, target) {
			return v, q, hasVal && i == len(rawAttrs), hasVal
		}
	}
	return "", false, false, false
}

func isCanvasScriptSrc(src string) bool {
	if i := strings.IndexAny(src, "?#"); i >= 0 {
		src = src[:i]
	}
	base := src
	if i := strings.LastIndexByte(src, '/'); i >= 0 {
		base = src[i+1:]
	}
	return strings.EqualFold(base, "canvas.js")
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isHTMLSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func isTagNameDelim(b byte) bool {
	return isHTMLSpace(b) || b == '/' || b == '>'
}

func scanOpenTagEnd(s string, from int) (int, bool) {
	for i := from; i < len(s); i++ {
		switch s[i] {
		case '"', '\'':
			q := s[i]
			i++
			for i < len(s) && s[i] != q {
				i++
			}
			if i >= len(s) {
				return 0, false
			}
		case '>':
			return i, true
		}
	}
	return 0, false
}

func matchCloseTagEnd(s string, i int, name string) (int, bool) {
	start := i + 2
	end := start + len(name)
	if end > len(s) || !strings.EqualFold(s[start:end], name) {
		return 0, false
	}
	j := end
	for j < len(s) && isHTMLSpace(s[j]) {
		j++
	}
	if j < len(s) && s[j] == '>' {
		return j + 1, true
	}
	return 0, false
}

func findRawTextClose(s string, from int, name string) (int, int, bool) {
	for i := from; i < len(s); i++ {
		if s[i] == '<' && i+1 < len(s) && s[i+1] == '/' {
			if end, ok := matchCloseTagEnd(s, i, name); ok {
				return i, end, true
			}
		}
	}
	return len(s), len(s), false
}

func blocksOf(html string) []block {
	var out []block
	for n, ix := range templateSpans(html) {
		b := block{attrs: map[string]string{}, inner: html[ix[4]:ix[5]], start: ix[4]}
		for _, a := range reAttr.FindAllStringSubmatch(html[ix[2]:ix[3]], -1) {
			b.attrs[strings.ToLower(a[1])] = a[2] + a[3] + a[4]
		}
		b.label = b.attrs["id"]
		if b.label == "" {
			b.label = fmt.Sprintf("#%d", n+1)
		}
		out = append(out, b)
	}
	return out
}

// DesignBlocks is the labels (id, or "#n") of a page's design blocks: the <template> blocks that carry data-state.
// A page with any is a design canvas; a taste card's blocks carry none.
func DesignBlocks(html string) []string {
	var out []string
	for _, b := range blocksOf(html) {
		if _, ok := b.attrs["data-state"]; ok {
			out = append(out, b.label)
		}
	}
	return out
}

// lintNewCanvas: the existing rules on the page outside the blocks and on each block alone, then the canvas rules.
func lintNewCanvas(html, file string) []Finding {
	var outside strings.Builder
	last := 0
	for _, ix := range templateSpans(html) {
		outside.WriteString(html[last:ix[0]])
		last = ix[1]
	}
	outside.WriteString(html[last:])
	findings := lintText(outside.String(), file)
	attached, pageScript := pageScripts(html)
	seen := map[string]bool{}
	ids := map[string]bool{}
	for _, b := range blocksOf(html) {
		findings = append(findings, labelFindings(b, file, seen)...)
		findings = append(findings, existingRulesOnBlock(b, html, file)...)
		findings = append(findings, windowFindings(b, html, file, attached[b.attrs["id"]])...)
		ids[b.attrs["id"]] = true
	}
	for id, pieces := range attached {
		if !ids[id] { // attached to no block on this page: it is the page's
			pageScript = append(pageScript, pieces...)
		}
	}
	sort.Slice(pageScript, func(i, j int) bool { return pageScript[i].at < pageScript[j].at })
	once := map[string]bool{}
	for _, h := range scriptHits(pageScript, html) {
		if !once[h.id] {
			once[h.id] = true
			findings = append(findings, canvasFinding(file, h.id, block{}, jsx.Head(h.text, 60), h.line))
		}
	}
	return findings
}

// script is a piece of the page's JavaScript and the byte offset it starts at in the page.
type script struct {
	text string
	at   int
}

// pageScripts splits the page's own inline scripts (outside the blocks and comments; a src= script is not read):
// each taste.setup('<block id>', …) call is that block's script, since canvas.js drops the scripts inside a block
// and runs the attached one in its place; the rest is the page's.
func pageScripts(html string) (attached map[string][]script, page []script) {
	attached = map[string][]script{}
	for _, sp := range inlineScriptSpans(html) {
		body := []byte(html[sp.bodyStart:sp.bodyEnd])
		for _, c := range setupCalls(string(body)) {
			attached[c.id] = append(attached[c.id], script{string(body[c.start:c.end]), sp.bodyStart + c.start})
			for i := c.start; i < c.end; i++ {
				if body[i] != '\n' {
					body[i] = ' '
				}
			}
		}
		page = append(page, script{string(body), sp.bodyStart})
	}
	return attached, page
}

type setupCall struct {
	id         string
	start, end int
}

var jsRegexKeywords = map[string]bool{
	"return": true, "case": true, "throw": true, "in": true, "of": true,
	"typeof": true, "void": true, "delete": true, "new": true, "yield": true,
	"await": true, "else": true, "do": true, "export": true, "default": true,
	"extends": true, "instanceof": true,
}

var jsCondKeywords = map[string]bool{
	"if": true, "while": true, "for": true, "with": true,
}

func isJSIdentStart(b byte) bool { return isASCIILetter(b) || b == '_' || b == '$' }
func isJSIdentPart(b byte) bool  { return isJSIdentStart(b) || (b >= '0' && b <= '9') }

func skipJSRegex(js string, i int) int {
	inClass := false
	for j := i + 1; j < len(js); j++ {
		switch js[j] {
		case '\\':
			j++
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '/':
			if !inClass {
				j++
				for j < len(js) && isASCIILetter(js[j]) {
					j++
				}
				return j
			}
		case '\n', '\r':
			return j
		}
	}
	return len(js)
}

type jsScanState struct {
	regexAllowed bool
	pendingCond  bool
	prevDot      bool
	parenIsCond  []bool
}

func (st *jsScanState) step(js string, i int) int {
	if next, ok := skipJSQuoted(js, i); ok {
		if js[i] == '"' || js[i] == '\'' || js[i] == '`' {
			st.regexAllowed = false
			st.pendingCond = false
			st.prevDot = false
		}
		return next
	}
	b := js[i]
	switch {
	case isHTMLSpace(b):
		return i + 1
	case b == '/':
		if st.regexAllowed {
			st.regexAllowed = false
			st.pendingCond = false
			st.prevDot = false
			return skipJSRegex(js, i)
		}
		st.regexAllowed = true
		st.pendingCond = false
		st.prevDot = false
		return i + 1
	case isJSIdentStart(b):
		end := i + 1
		for end < len(js) && isJSIdentPart(js[end]) {
			end++
		}
		word := js[i:end]
		st.pendingCond = !st.prevDot && jsCondKeywords[word]
		st.regexAllowed = !st.prevDot && jsRegexKeywords[word]
		st.prevDot = false
		return end
	case b >= '0' && b <= '9':
		end := i + 1
		for end < len(js) && (isJSIdentPart(js[end]) || js[end] == '.') {
			end++
		}
		st.regexAllowed = false
		st.pendingCond = false
		st.prevDot = false
		return end
	case b == '(':
		st.parenIsCond = append(st.parenIsCond, st.pendingCond)
		st.pendingCond = false
		st.regexAllowed = true
		st.prevDot = false
		return i + 1
	case b == ')':
		isCond := false
		if n := len(st.parenIsCond); n > 0 {
			isCond = st.parenIsCond[n-1]
			st.parenIsCond = st.parenIsCond[:n-1]
		}
		st.regexAllowed = isCond
		st.pendingCond = false
		st.prevDot = false
		return i + 1
	case b == ']':
		st.regexAllowed = false
		st.pendingCond = false
		st.prevDot = false
		return i + 1
	case b == '.':
		if strings.HasPrefix(js[i:], "...") {
			st.regexAllowed = true
			st.pendingCond = false
			st.prevDot = false
			return i + 3
		}
		st.prevDot = true
		st.regexAllowed = false
		st.pendingCond = false
		return i + 1
	case (b == '+' || b == '-') && i+1 < len(js) && js[i+1] == b:
		st.regexAllowed = false
		st.pendingCond = false
		st.prevDot = false
		return i + 2
	default:
		st.regexAllowed = true
		st.pendingCond = false
		st.prevDot = false
		return i + 1
	}
}

// setupCalls finds the taste.setup('<id>', …) calls in a script, from the call to its closing parenthesis, reading
// past strings, comments and regex literals so a parenthesis or a "taste.setup(" written in them does not count.
func setupCalls(js string) []setupCall {
	var out []setupCall
	st := jsScanState{regexAllowed: true}
	for i := 0; i < len(js); {
		if !st.prevDot {
			if m := reSetup.FindStringSubmatchIndex(js[i:]); m != nil && m[0] == 0 {
				openParen := i + strings.IndexByte(js[i:], '(')
				inner := jsScanState{regexAllowed: true}
				depth, j := 0, openParen
				for j < len(js) {
					if js[j] == '(' {
						depth++
						j = inner.step(js, j)
						continue
					}
					if js[j] == ')' {
						depth--
						j = inner.step(js, j)
						if depth == 0 {
							break
						}
						continue
					}
					j = inner.step(js, j)
				}
				id := ""
				for g := 1; g <= 3; g++ {
					if m[2*g] >= 0 {
						id = js[i+m[2*g] : i+m[2*g+1]]
					}
				}
				out = append(out, setupCall{id, i, j})
				i = j
				st = jsScanState{regexAllowed: false}
				continue
			}
		}
		i = st.step(js, i)
	}
	return out
}

// skipJSQuoted: when a string, template literal or comment starts at i, where it ends.
func skipJSQuoted(js string, i int) (int, bool) {
	switch {
	case strings.HasPrefix(js[i:], "//"):
		if n := strings.IndexByte(js[i:], '\n'); n >= 0 {
			return i + n, true
		}
		return len(js), true
	case strings.HasPrefix(js[i:], "/*"):
		if n := strings.Index(js[i+2:], "*/"); n >= 0 {
			return i + 2 + n + 2, true
		}
		return len(js), true
	case js[i] == '"' || js[i] == '\'' || js[i] == '`':
		for j := i + 1; j < len(js); j++ {
			if js[j] == '\\' {
				j++
			} else if js[j] == js[i] {
				return j + 1, true
			}
		}
		return len(js), true
	}
	return i, false
}

// lineHit is a window read in a script, with its line in the page.
type lineHit struct {
	id, text string
	line     int
}

func scriptHits(pieces []script, page string) []lineHit {
	var out []lineHit
	for _, p := range pieces {
		for _, h := range windowReads("", p.text) {
			out = append(out, lineHit{h.id, h.text, lineOf(page, p.at+h.at)})
		}
	}
	return out
}

func canvasFinding(file, id string, b block, detail string, line int) Finding {
	r := canvasRules[id]
	return Finding{File: file, Block: b.label, ID: id, Severity: r.severity, Why: r.why, Detail: detail, Line: line}
}

func labelFindings(b block, file string, seen map[string]bool) []Finding {
	var out []Finding
	if id, ok := b.attrs["id"]; ok && id != "" {
		if seen[id] {
			out = append(out, canvasFinding(file, "canvas-id-duplicate", b, `id="`+id+`" is used by an earlier block`, 0))
		}
		seen[id] = true
	}
	var missing []string
	for _, a := range []string{"data-page", "data-device", "data-state"} {
		if _, ok := b.attrs[a]; !ok {
			missing = append(missing, a)
		}
	}
	if len(missing) == 3 {
		return out // not a design: a palette, a note, a part
	}
	if len(missing) > 0 {
		out = append(out, canvasFinding(file, "canvas-block-unlabeled", b, "missing "+strings.Join(missing, ", "), 0))
	}
	if d, ok := b.attrs["data-device"]; ok && !devices[d] {
		out = append(out, canvasFinding(file, "canvas-device-invalid", b, `data-device="`+d+`"`, 0))
	}
	if w, err := strconv.ParseFloat(b.attrs["data-w"], 64); err != nil || w <= 0 {
		out = append(out, canvasFinding(file, "canvas-width-missing", b, `data-w="`+b.attrs["data-w"]+`"`, 0))
	}
	if strings.TrimSpace(b.attrs["data-name"]) == "" {
		out = append(out, canvasFinding(file, "canvas-name-missing", b, "no data-name", 0))
	}
	return out
}

// existingRulesOnBlock runs every existing rule on one block's own markup: quotas count this block, a label's for=
// is looked up in this block, and each rule is reported at most once per block, its line moved to the page's.
func existingRulesOnBlock(b block, page, file string) []Finding {
	c := ctx{css: cssText(b.inner), text: visibleText(b.inner)}
	base := lineOf(page, b.start) - 1
	var out []Finding
	for _, r := range rules {
		hits := runRule(r, b.inner, c)
		if len(hits) == 0 {
			continue
		}
		h := hits[0]
		detail := h.detail
		if len(hits) > 1 {
			detail += fmt.Sprintf(" (+%d more in this block)", len(hits)-1)
		}
		line := 0
		if h.line != 0 {
			line = base + h.line
		}
		out = append(out, Finding{File: file, Block: b.label, ID: r.id, Severity: r.severity, Why: r.why, Detail: detail, Line: line})
	}
	return out
}

// windowHit is one window read: which rule, what text, and where (an index into src).
type windowHit struct {
	id, text string
	at       int
}

// windowReads finds the window reads in CSS and script text.
func windowReads(css, script string) []windowHit {
	var hits []windowHit
	// a url() is a path or data, not a length: "base64,AB3vh" is not 3vh
	unitSrc := reURL.ReplaceAllStringFunc(css, func(u string) string { return strings.Repeat(" ", len(u)) })
	for _, src := range []string{unitSrc, script} {
		for _, m := range findAll(src, reViewportUnit) {
			hits = append(hits, windowHit{"canvas-viewport-unit", m.text, m.start})
		}
		for _, m := range findAll(src, reFixed) {
			hits = append(hits, windowHit{"canvas-fixed-position", m.text, m.start})
		}
	}
	for _, m := range findAll(css, reMediaRule) {
		if id := queryRule(m.groups[0]); id != "" {
			hits = append(hits, windowHit{id, "@media" + jsx.TrimEnd(m.groups[0]), m.start})
		}
	}
	for _, m := range findAll(script, reMatchMedia) {
		q := strings.Join(m.groups, "")
		id := queryRule(q)
		if q == "" { // a query we cannot read is still a window read
			id = "canvas-window-size-script"
		}
		if id == "canvas-media-query" {
			id = "canvas-window-size-script"
		}
		if id != "" {
			hits = append(hits, windowHit{id, jsx.Head(m.text+q, 60), m.start})
		}
	}
	for _, m := range findAll(script, reWindowSize) {
		hits = append(hits, windowHit{"canvas-window-size-script", m.text, m.start})
	}
	return hits
}

// queryRule says which rule a media query breaks: none when it only asks about reduced motion (or names no
// feature, like `print`), the colour-scheme rule when it asks about light/dark, the media-query rule otherwise.
func queryRule(q string) string {
	id := ""
	for _, f := range queryFeatures(q) {
		switch strings.ToLower(f) {
		case "prefers-reduced-motion":
		case "prefers-color-scheme":
			if id == "" {
				id = "canvas-color-scheme"
			}
		default:
			return "canvas-media-query"
		}
	}
	return id
}

// queryFeatures names the features a media query asks about, one per parenthesised test: the name before the colon
// in `(min-width: 600px)`, and in a range like `(600px >= width)` or `(400px < width < 600px)` the word that is
// not a value, whichever side it is on.
func queryFeatures(q string) []string {
	var out []string
	for _, g := range reQueryGroup.FindAllStringSubmatch(q, -1) {
		test := g[1]
		if i := strings.Index(test, ":"); i >= 0 {
			test = test[:i]
		}
		if w := reQueryWord.FindString(reQueryValue.ReplaceAllString(test, " ")); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// windowFindings checks one block's styles, inline styles, media attributes, scripts (its own and those the page
// attaches to it), and the local stylesheets it links: each rule once per source (the block with its scripts, each
// linked file).
func windowFindings(b block, page, file string, attached []script) []Finding {
	base := lineOf(page, b.start) - 1
	var script []string
	for _, m := range reScriptBody.FindAllStringSubmatch(b.inner, -1) {
		script = append(script, m[1])
	}
	css := cssText(b.inner)
	for _, m := range reMediaAttr.FindAllStringSubmatch(b.inner, -1) {
		css += "\n@media " + m[1] + m[2] + " {}"
	}
	var out []Finding
	once := map[string]bool{}
	for _, h := range windowReads(css, strings.Join(script, "\n")) {
		if once[h.id] {
			continue
		}
		once[h.id] = true
		line := 0
		if i := strings.Index(b.inner, h.text); i >= 0 {
			line = base + lineOf(b.inner, i)
		}
		out = append(out, canvasFinding(file, h.id, b, jsx.Head(h.text, 60), line))
	}
	for _, h := range scriptHits(attached, page) {
		if !once[h.id] {
			once[h.id] = true
			out = append(out, canvasFinding(file, h.id, b, jsx.Head(h.text, 60), h.line))
		}
	}
	for _, tag := range findAll(b.inner, reLinkTag) {
		if !reStylesheet.MatchString(tag.text) {
			continue
		}
		hm := reHref.FindStringSubmatch(tag.text)
		if hm == nil {
			continue
		}
		href := hm[1] + hm[2] + hm[3]
		if href == "" || reRemote.MatchString(href) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), filepath.FromSlash(strings.SplitN(href, "?", 2)[0])))
		if err != nil {
			continue // a stylesheet that is not there reads nothing
		}
		sheet := string(raw)
		linkLine := base + lineOf(b.inner, tag.start)
		perFile := map[string]bool{}
		for _, h := range windowReads(sheet, "") {
			if perFile[h.id] {
				continue
			}
			perFile[h.id] = true
			detail := fmt.Sprintf("%s in %s line %d", jsx.Head(h.text, 60), href, lineOf(sheet, h.at))
			out = append(out, canvasFinding(file, h.id, b, detail, linkLine))
		}
	}
	return out
}
