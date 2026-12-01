// Package report is `dyna design report`: the one page the human sees during a design session, built from files into a
// directory that can be published as it is (an Artifact with several files), so the link stays the same and each round
// only replaces the files.
//
// The page, top to bottom:
//
//  1. the current design: the latest canvas version, as it is, in a frame (one frame per viewport when the acceptance
//     matrix has several), and below it one line with every version and its score ("v1 6.5 · v2 7 · v3 7.4");
//  2. what this round asks of the human. Phase one (the intent grill): the questions and the candidate references.
//     Phase two (the polishing loop, when it stops): the critic's opinions, its assessment of the human's own
//     reasoning, and what changed since the version the human last saw: only block-level changes above the
//     tolerance `dyna ui measure` already uses, never a pixel-level difference or a block that only moved because
//     another one grew;
//  3. the current intent, rendered from the intent file: the entries, the human's decisions and the forks still open.
//     What the file lists as ruled out is never on the page.
//
// Everything is decided here, on plain data (values parsed from JSON: *frontmatter.Map, []any, float64, string, bool,
// nil) and the files named in the inputs, so it is unit-tested without a browser:
//
//   - intent: the parsed intent file (package intent) and the directory its relative picture paths are read from.
//   - canvasDir: `v<N>.html` for every version and the files the latest loads (stylesheets, pictures, fonts). Only
//     the latest version and what it loads go into the output; the older ones are listed by number and score.
//   - scores: version label → score for the versions before this round; this round's score (the judge's) is the
//     latest version's and wins over an entry for it.
//   - judge: the critic's JSON (`dyna design critic round` shape): { findings, reasoning, score, note }. A finding's
//     number on the page is its place among the numbered entries.
//   - thoughts: [{ id, quote }]: what the human wrote down this round, with their own words (read by ParseThoughts).
//     Every thought the critic assessed (`judge.reasoning[].id`) must have its words here, or the page is refused and
//     the missing ones are listed; thoughts nobody assessed are simply not shown.
//   - diff: `dyna ui measure` in `canvas-diff` mode with `--json`: `changed` lists every anchor that differs between
//     the two versions, each with the two area screenshots.
//   - selfCheck: optional. [{ state, anchor, what, why }]: what the designer changed in its own pre-delivery
//     self-check. An entry on the same `state` + `anchor` as a listed change puts the designer's reason beside it;
//     when the input is given and a listed change has no entry, the page says the designer gave no reason.
//   - dissatisfied: [{ opinion, quote }]: the session's mark that the human, in this design, already said they are
//     not satisfied with the block a `direction` opinion is about, with their own words.
package report

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/intent"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/jsx"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/frontmatter"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/jsnum"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/uicompare"
)

// The recommendations of a direction opinion.
const (
	RecommendKeep   = "保留"
	RecommendReopen = "回意图 grill 重开这一块"
)

// PositionTolerance and PixelThreshold are the tolerances `dyna ui measure` runs on by default; a change under them is
// not one the human can see.
const (
	PositionTolerance = uicompare.DefaultPositionTolerance
	PixelThreshold    = uicompare.DefaultPixelThreshold
)

var kindLabel = map[string]string{"direction": "方向性意见", "pattern": "模式", "craft": "做工"}

var kindOrder = []string{"direction", "pattern", "craft"}

// ---------- JavaScript's view of a JSON value ----------

func asMap(v any) (*frontmatter.Map, bool) { return frontmatter.AsMap(v) }

func asList(v any) ([]any, bool) {
	l, ok := v.([]any)
	return l, ok
}

func isText(v any) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != ""
}

func isInteger(v any) bool {
	f, ok := v.(float64)
	return ok && !math.IsInf(f, 0) && !math.IsNaN(f) && f == math.Trunc(f)
}

// jsString is String(v) for a value read from JSON.
func jsString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return jsnum.Format(x)
	case string:
		return x
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if e != nil {
				parts[i] = jsString(e)
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}

// field is `${m.key}`: "undefined" when the key is not there.
func field(m *frontmatter.Map, key string) string {
	if m == nil || !m.Has(key) {
		return "undefined"
	}
	return jsString(m.Get(key))
}

// get is m.key, nil for a missing key or a non-object.
func get(v any, key string) any {
	m, ok := asMap(v)
	if !ok {
		return nil
	}
	return m.Get(key)
}

// idText is String(v ?? ”).
func idText(v any) string {
	if v == nil {
		return ""
	}
	return jsString(v)
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

func esc(s string) string { return escaper.Replace(s) }

func placeKey(state, anchor any) string { return jsx.Stringify([]any{state, anchor}) }

// ---------- thoughts.md ----------

// Thought is one thought the human wrote down this round.
type Thought struct {
	ID    string `json:"id"`
	Quote string `json:"quote"`
}

var thoughtLine = regexp.MustCompile(`^(\S+) \| (.*)$`)

// ParseThoughts reads `thoughts.md`: one thought per line, `<id> | <the human's words>`; a line that does not start
// with `<id> | ` continues the previous thought (the human wrote more than one line). Blank lines are skipped. The
// error names the line when text comes before the first thought, or an id appears twice.
func ParseThoughts(text string) ([]Thought, error) {
	var thoughts []Thought
	for i, line := range regexp.MustCompile(`\r?\n`).Split(text, -1) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if m := thoughtLine.FindStringSubmatch(line); m != nil {
			for _, t := range thoughts {
				if t.ID == m[1] {
					return nil, fmt.Errorf("thoughts line %d: thought %s appears twice", i+1, m[1])
				}
			}
			thoughts = append(thoughts, Thought{ID: m[1], Quote: strings.TrimSpace(m[2])})
		} else if len(thoughts) > 0 {
			thoughts[len(thoughts)-1].Quote += "\n" + strings.TrimSpace(line)
		} else {
			return nil, fmt.Errorf("thoughts line %d: expected \"<id> | <the human's words>\", got %s", i+1, jsx.Stringify(line))
		}
	}
	if thoughts == nil {
		thoughts = []Thought{}
	}
	return thoughts, nil
}

// formEscape is the application/x-www-form-urlencoded serialization URLSearchParams uses.
func formEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '*', c == '-', c == '.', c == '_':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// ---------- inputs ----------

// Viewport is one size of the acceptance matrix, which gets a frame of its own.
type Viewport struct {
	Name          string
	Width, Height int
}

// Candidate is a reference the intent grill found, for the human to say which points they like.
type Candidate struct {
	Source string // where it comes from: the design library and the page
	What   string // what to look at in it
	Image  string // absolute path of its screenshot; "" = none
	Block  string // the block of the design it is a candidate for; "" = not said
}

// Questions is what phase one asks.
type Questions struct {
	Questions  []string
	Candidates []Candidate
}

// Round is what phase two, when the loop stops, puts before the human.
type Round struct {
	Judge        any
	Thoughts     []Thought // nil = not an array
	Diff         any       // the canvas-diff output; only read with HasDiff
	HasDiff      bool
	Dissatisfied any // nil = none given ([])
	SelfCheck    any // nil = not given
	HasSelfCheck bool
}

// Inputs is everything one page is built from. Exactly one of Questions (phase one) and Round (phase two) is set.
type Inputs struct {
	Title     string
	Intent    intent.Doc
	IntentDir string // relative picture paths of the intent file are read from here
	CanvasDir string
	Scores    map[string]float64
	Viewports []Viewport
	Questions *Questions
	Round     *Round
}

func validateRound(r *Round) []string {
	var errs []string
	add := func(format string, a ...any) { errs = append(errs, fmt.Sprintf(format, a...)) }

	judge, judgeOK := asMap(r.Judge)
	findings, findingsOK := asList(get(r.Judge, "findings"))
	reasoning, reasoningOK := asList(get(r.Judge, "reasoning"))
	if !judgeOK {
		add("judge must be the critic's JSON object")
	} else {
		if !findingsOK {
			add("judge.findings must be an array")
		} else {
			for i, f := range findings {
				at := fmt.Sprintf("judge.findings[%d]", i)
				fm, ok := asMap(f)
				if !ok {
					add("%s must be an object", at)
					continue
				}
				if k, _ := fm.Get("kind").(string); kindLabel[k] == "" {
					add("%s.kind must be one of %s", at, strings.Join(kindOrder, " / "))
				}
				for _, k := range []string{"state", "where", "detail", "why"} {
					if !isText(fm.Get(k)) {
						add("%s.%s must be a non-empty string", at, k)
					}
				}
			}
		}
		if !reasoningOK {
			add("judge.reasoning must be an array")
		} else {
			for i, x := range reasoning {
				rm, ok := asMap(x)
				if !ok || !isText(idText(rm.Get("id"))) || !isText(rm.Get("verdict")) || !isText(rm.Get("why")) {
					add("judge.reasoning[%d] needs id, verdict and why", i)
				}
			}
		}
		score := judge.Get("score")
		if n, _ := score.(float64); !isInteger(score) || n < 1 || n > 10 {
			add("judge.score must be an integer 1–10")
		}
	}

	if r.HasDiff {
		if _, ok := asMap(r.Diff); !ok || get(r.Diff, "mode") != "canvas-diff" {
			add("diff must be the output of dyna ui measure in canvas-diff mode (--json)")
		} else if changed, ok := asList(get(r.Diff, "changed")); !ok {
			add("diff.changed must be an array")
		} else {
			for i, c := range changed {
				if _, ok := asMap(c); !ok {
					add("diff.changed[%d] must be an object", i)
				}
			}
		}
	}

	if r.Thoughts == nil {
		add("thoughts must be an array of { id, quote } (the round's thoughts.md, read with parseThoughts)")
	} else if reasoningOK {
		have := map[string]string{}
		for _, t := range r.Thoughts {
			have[t.ID] = t.Quote
		}
		var missing []string
		for _, x := range reasoning {
			id := jsString(get(x, "id"))
			if m, isMap := asMap(x); !isMap || !m.Has("id") {
				id = "undefined"
			}
			if !isText(have[id]) {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			s := ""
			if len(missing) > 1 {
				s = "s"
			}
			add("thoughts has no words from the human for the thought%s the critic assessed: %s", s, strings.Join(missing, ", "))
		}
	}

	if r.HasSelfCheck {
		list, ok := asList(r.SelfCheck)
		if !ok {
			add("selfCheck must be an array of { state, anchor, what, why }")
		} else {
			seen := map[string]bool{}
			for i, c := range list {
				at := fmt.Sprintf("selfCheck[%d]", i)
				cm, ok := asMap(c)
				if !ok {
					add("%s must be an object", at)
					continue
				}
				for _, k := range []string{"state", "anchor", "what", "why"} {
					if !isText(cm.Get(k)) {
						add("%s.%s must be a non-empty string", at, k)
					}
				}
				id := placeKey(cm.Get("state"), cm.Get("anchor"))
				if seen[id] {
					add("%s: %s · %s is written twice", at, field(cm, "state"), field(cm, "anchor"))
				}
				seen[id] = true
			}
		}
	}

	count := len(findings)
	dis := r.Dissatisfied
	if dis == nil {
		dis = []any{}
	}
	if list, ok := asList(dis); !ok {
		add("dissatisfied must be an array of { opinion, quote }")
	} else {
		seen := map[int]bool{}
		for i, d := range list {
			at := fmt.Sprintf("dissatisfied[%d]", i)
			dm, ok := asMap(d)
			op, _ := get(d, "opinion").(float64)
			if !ok || !isInteger(dm.Get("opinion")) || op < 1 || op > float64(count) {
				add("%s.opinion must be one of the critic's opinion numbers 1–%d", at, count)
				continue
			}
			n := int(op)
			if !isText(dm.Get("quote")) {
				add("%s.quote must be the human's own words, non-empty", at)
			}
			if get(findings[n-1], "kind") != "direction" {
				add("%s: opinion %d is not a direction opinion; the mark only applies to those", at, n)
			}
			if seen[n] {
				add("%s: opinion %d is marked twice", at, n)
			}
			seen[n] = true
		}
	}
	return errs
}

func validateQuestions(q *Questions) []string {
	var errs []string
	if len(q.Questions) == 0 {
		errs = append(errs, "phase one needs at least one question for the human")
	}
	for i, s := range q.Questions {
		if strings.TrimSpace(s) == "" {
			errs = append(errs, fmt.Sprintf("question %d is empty", i+1))
		}
	}
	for i, c := range q.Candidates {
		if strings.TrimSpace(c.Source) == "" || strings.TrimSpace(c.What) == "" {
			errs = append(errs, fmt.Sprintf("candidate %d needs a source and what to look at", i+1))
		}
	}
	return errs
}

// ---------- the report ----------

// Entry is one numbered entry of the page the human answers by number. Which fields are set depends on the section.
type Entry struct {
	N       int    `json:"n"`
	Section string `json:"section"` // questions | candidates | opinions | reasoning

	// opinions
	Opinion   int    `json:"opinion,omitempty"`
	Kind      string `json:"kind,omitempty"`
	State     string `json:"state,omitempty"`
	Recommend string `json:"recommend,omitempty"`

	// reasoning
	ID      string `json:"id,omitempty"`
	Verdict string `json:"verdict,omitempty"`
	Quote   string `json:"quote,omitempty"`
}

// SelfCheckEntry is one place of the designer's self-check.
type SelfCheckEntry struct {
	State, Anchor, What, Why string
}

// File is one file of the output directory: either bytes (the page) or a file to copy.
type File struct {
	Path   string // slash-separated, relative to the output directory
	Data   []byte
	Source string // when Data is nil: the file to copy
}

// Report is the page, the files of the output directory, the short text for the conversation, the numbered entries,
// and the self-check entries that matched no change on the page.
type Report struct {
	Page               string
	Files              []File // the page first
	Summary            string
	Entries            []Entry
	UnmatchedSelfCheck []SelfCheckEntry
}

// builder collects the files a page carries and the problems met on the way, so every problem comes back at once.
type builder struct {
	files  []File
	byPath map[string]string // source → output path
	errs   []string
	n      int
}

func (b *builder) fail(format string, a ...any) { b.errs = append(b.errs, fmt.Sprintf(format, a...)) }

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// carry puts a picture (an absolute path) into the output directory under page-assets/ and returns the address the
// page uses; what names it in an error ("candidate 1 picture") says which input it came from.
func (b *builder) carry(what, src string) string {
	if out, ok := b.byPath[src]; ok {
		return out
	}
	info, err := os.Stat(src)
	if err != nil || info.IsDir() {
		b.fail("%s %s: file does not exist", what, src)
		return ""
	}
	b.n++
	out := fmt.Sprintf("page-assets/%d-%s", b.n, strings.Trim(unsafeName.ReplaceAllString(filepath.Base(src), "-"), "-"))
	b.byPath[src] = out
	b.files = append(b.files, File{Path: out, Source: src})
	return out
}

func scoreText(f float64) string { return jsnum.Format(f) }

// Build builds the page. The error lists every problem with the inputs, one per line.
func Build(in Inputs) (Report, error) {
	b := &builder{byPath: map[string]string{}}
	switch {
	case in.Questions == nil && in.Round == nil, in.Questions != nil && in.Round != nil:
		return Report{}, errors.New("give exactly one of the phase-one questions and the phase-two round")
	case in.Questions != nil:
		b.errs = append(b.errs, validateQuestions(in.Questions)...)
	default:
		b.errs = append(b.errs, validateRound(in.Round)...)
	}

	versions, err := listVersions(in.CanvasDir)
	if err != nil {
		b.fail("%s", err.Error())
		return Report{}, errors.New(strings.Join(b.errs, "\n"))
	}
	latest := versions[len(versions)-1]
	scores := map[string]float64{}
	for label, s := range in.Scores {
		found := false
		for _, v := range versions {
			found = found || v.Label == label
		}
		if !found {
			b.fail("scores names %s, which is not a version in the canvas directory", label)
			continue
		}
		if math.IsNaN(s) || s < 0 || s > 10 {
			b.fail("the score of %s must be between 0 and 10", label)
			continue
		}
		scores[label] = s
	}
	if in.Round != nil {
		if judge, ok := asMap(in.Round.Judge); ok {
			if s, ok := judge.Get("score").(float64); ok {
				scores[latest.Label] = s
			}
		}
	}

	// the latest version and what it loads
	b.files = append(b.files, File{Path: latest.File, Source: filepath.Join(in.CanvasDir, latest.File)})
	loaded, problems := canvasFiles(in.CanvasDir, latest.File)
	b.errs = append(b.errs, problems...)
	for _, rel := range loaded {
		if rel == "index.html" {
			b.fail("%s loads a file named index.html, which is the page's own name", latest.File)
			continue
		}
		b.files = append(b.files, File{Path: rel, Source: filepath.Join(in.CanvasDir, filepath.FromSlash(rel))})
	}

	var entries []Entry
	var unmatched []SelfCheckEntry
	var decide, summary string
	if in.Questions != nil {
		decide, entries, summary = b.phaseOne(in, latest)
	} else {
		decide, entries, unmatched, summary = b.phaseTwo(in, latest)
	}
	intentHTML := b.intentBlock(in)

	if len(b.errs) > 0 {
		return Report{}, errors.New(strings.Join(b.errs, "\n"))
	}

	page := b.head(in.Title) + currentBlock(in.Viewports, versions, latest, scores) + decide + intentHTML + pageTail
	files := append([]File{{Path: "index.html", Data: []byte(page)}}, b.files...)
	return Report{Page: page, Files: files, Summary: summary, Entries: entries, UnmatchedSelfCheck: unmatched}, nil
}

func (b *builder) head(title string) string {
	if strings.TrimSpace(title) == "" {
		title = "设计评审"
	}
	return strings.ReplaceAll(strings.ReplaceAll(pageHead, "{{title}}", esc(title)), "{{h1}}", esc(title))
}

// currentBlock is block one: the latest version in a frame (one per viewport) and the history of versions and scores.
func currentBlock(viewports []Viewport, versions []Version, latest Version, scores map[string]float64) string {
	var frames []string
	if len(viewports) == 0 {
		frames = append(frames, fmt.Sprintf(`<figure class="frame"><div class="frame-scroll"><iframe src="%s" title="%s" style="width:100%%;height:760px"></iframe></div></figure>`, esc(latest.File), esc(latest.Label)))
	}
	for _, v := range viewports {
		frames = append(frames, fmt.Sprintf(`<figure class="frame" data-viewport="%s"><figcaption>%s · %d×%d</figcaption><div class="frame-scroll"><iframe src="%s" title="%s · %s" width="%d" height="%d"></iframe></div></figure>`,
			esc(v.Name), esc(v.Name), v.Width, v.Height, esc(latest.File), esc(latest.Label), esc(v.Name), v.Width, v.Height))
	}
	var items []string
	for _, v := range versions {
		text := v.Label
		if s, ok := scores[v.Label]; ok {
			text += " " + scoreText(s)
		}
		cls := "ver"
		if v == latest {
			cls = "ver latest"
		}
		items = append(items, `<span class="`+cls+`">`+esc(text)+`</span>`)
	}
	return `<section data-section="current"><h2>当前设计 · ` + esc(latest.Label) + `</h2>
` + strings.Join(frames, "\n") + `
<p class="versions" aria-label="版本与分数">` + strings.Join(items, " · ") + `</p>
</section>
`
}

// ---------- phase one ----------

func (b *builder) phaseOne(in Inputs, latest Version) (string, []Entry, string) {
	q := in.Questions
	n := 0
	var entries []Entry
	var qs, cs []string
	for _, text := range q.Questions {
		n++
		entries = append(entries, Entry{N: n, Section: "questions"})
		qs = append(qs, fmt.Sprintf(`<article id="r%d" data-n="%d" data-kind="question"><h4><span class="num">#%d</span> %s</h4></article>`, n, n, n, esc(text)))
	}
	for i, c := range q.Candidates {
		n++
		entries = append(entries, Entry{N: n, Section: "candidates"})
		body := ""
		if c.Block != "" {
			body += `<p class="muted">用在：` + esc(c.Block) + `</p>`
		}
		body += `<p>` + esc(c.What) + `</p>`
		if c.Image != "" {
			if out := b.carry(fmt.Sprintf("candidate %d picture", i+1), c.Image); out != "" {
				body += `<figure><img src="` + esc(out) + `" alt="` + esc(c.Source) + `"><figcaption>` + esc(c.Source) + `</figcaption></figure>`
			}
		}
		cs = append(cs, fmt.Sprintf(`<article id="r%d" data-n="%d" data-kind="candidate"><h4><span class="num">#%d</span> %s</h4>%s</article>`, n, n, n, esc(c.Source), body))
	}
	candidates := `<p class="muted">这一轮没有候选参考。</p>`
	if len(cs) > 0 {
		candidates = `<p class="muted">说说哪几个点喜欢、哪几个不要；没说的不算选中。</p>` + "\n" + strings.Join(cs, "\n")
	}
	decide := `<section data-section="decide"><h2>这一轮要你定的</h2>
<div data-part="questions"><h3>要你回答的问题</h3>
` + strings.Join(qs, "\n") + `
</div><!-- /questions -->
<div data-part="candidates"><h3>候选参考</h3>
` + candidates + `
</div><!-- /candidates -->
</section>
`
	summary := fmt.Sprintf("设计评审页：%s，要你回答 %d 个问题，%d 个候选参考。", latest.Label, len(q.Questions), len(q.Candidates))
	return decide, entries, summary
}

// ---------- phase two ----------

type recommendation struct {
	action string
	quote  *string
}

func recommend(kind string, mark *frontmatter.Map) recommendation {
	if kind == "direction" {
		if mark != nil {
			q := jsString(mark.Get("quote"))
			return recommendation{action: RecommendReopen, quote: &q}
		}
		return recommendation{action: RecommendKeep}
	}
	return recommendation{action: "收下评委的意见"}
}

func (b *builder) phaseTwo(in Inputs, latest Version) (string, []Entry, []SelfCheckEntry, string) {
	r := in.Round
	judge, _ := asMap(r.Judge)
	findings, _ := asList(judge.Get("findings"))
	reasoning, _ := asList(judge.Get("reasoning"))

	marks := map[int]*frontmatter.Map{}
	dis, _ := asList(r.Dissatisfied)
	for _, d := range dis {
		if dm, ok := asMap(d); ok {
			if n, ok := dm.Get("opinion").(float64); ok {
				marks[int(n)] = dm
			}
		}
	}

	n := 0
	var entries []Entry

	// the critic's opinions, one by one
	var opinionCards []string
	for i, f := range findings {
		fm, _ := asMap(f)
		opinion := i + 1
		n++
		number := n
		kind, _ := fm.Get("kind").(string)
		rec := recommend(kind, marks[opinion])
		state := field(fm, "state")
		recLine := `<p class="rec" data-action="` + esc(rec.action) + `"><strong>推荐：` + esc(rec.action) + `。</strong></p>`
		if rec.quote != nil {
			recLine = `<p class="rec" data-action="` + esc(rec.action) + `"><strong>推荐：` + esc(rec.action) + `。</strong>你这次说过：「` + esc(*rec.quote) + `」</p>`
		}
		entries = append(entries, Entry{N: number, Section: "opinions", Opinion: opinion, Kind: kind, State: state, Recommend: rec.action})
		opinionCards = append(opinionCards, fmt.Sprintf(`<article id="r%d" data-n="%d" data-kind="%s">
<h3><span class="num">#%d</span> <span class="tag">%s</span> %s · %s</h3>
<blockquote><p>%s</p><p class="muted">%s</p></blockquote>
%s
<p class="links"><a href="%s" target="_blank" rel="noopener">单独打开 %s 的「%s」</a></p>
</article>`, number, number, esc(kind), number, esc(kindLabel[kind]), esc(state), esc(field(fm, "where")), esc(field(fm, "detail")), esc(field(fm, "why")),
			recLine, esc(latest.File+"?state="+formEscape(state)), esc(latest.Label), esc(state)))
	}
	note := `<p class="muted">评委没有写总评。</p>`
	if frontmatter.Truthy(judge.Get("note")) {
		note = `<p>` + esc(field(judge, "note")) + `</p>`
	}
	opinionsBody := `<p class="muted">评委这一轮没有提意见。</p>`
	if len(opinionCards) > 0 {
		opinionsBody = `<p class="muted">评委是顾问，意见不会自动改画布。每一条都请回应，没回的会话会接着问。</p>` + "\n" + strings.Join(opinionCards, "\n")
	}
	opinions := `<div data-part="opinions"><h3>评委的意见</h3>
<p class="score"><strong>` + field(judge, "score") + `</strong> / 10</p>
` + note + `
` + opinionsBody + `
</div><!-- /opinions -->`

	// the assessment of the human's own reasoning
	saidBy := map[string]string{}
	for _, t := range r.Thoughts {
		saidBy[t.ID] = t.Quote // the last one wins, as a Map built from the list does
	}
	var reasoningCards []string
	for _, x := range reasoning {
		rm, _ := asMap(x)
		n++
		number := n
		id := jsString(rm.Get("id"))
		quote := saidBy[id]
		entries = append(entries, Entry{N: number, Section: "reasoning", ID: id, Verdict: field(rm, "verdict"), Quote: quote})
		reasoningCards = append(reasoningCards, fmt.Sprintf(`<article id="r%d" data-n="%d" data-kind="reasoning">
<h3><span class="num">#%d</span> 你的思路 %s</h3>
<blockquote class="said"><p>你说：「%s」</p></blockquote>
<p>→ 评委：<span class="tag">%s</span>，理由：%s</p>
</article>`, number, number, number, esc(id), strings.ReplaceAll(esc(quote), "\n", "<br>"), esc(field(rm, "verdict")), esc(field(rm, "why"))))
	}
	reasoningBody := `<p class="muted">这一轮没有要评估的思路。</p>`
	if len(reasoningCards) > 0 {
		reasoningBody = strings.Join(reasoningCards, "\n")
	}
	reasoningPart := `<div data-part="reasoning"><h3>评委对你这一轮思路的评估</h3>
` + reasoningBody + `
</div><!-- /reasoning -->`

	changesPart, listedCount, hiddenCount, unmatched := b.changes(r)

	decide := `<section data-section="decide"><h2>这一轮要你定的</h2>
` + opinions + "\n" + reasoningPart + "\n" + changesPart + `
</section>
`
	return decide, entries, unmatched, summaryTwo(latest.Label, field(judge, "score"), entries, r.HasDiff, listedCount, hiddenCount)
}

// Summary is the short text for the conversation: the version and the score and the items that need special
// attention (the direction opinions), and how many changes the page lists.
func summaryTwo(version, score string, entries []Entry, hasDiff bool, listed, hidden int) string {
	lines := []string{fmt.Sprintf("设计评审页：%s，评委打了 %s 分（只是参考）", version, score)}
	var attention []string
	for _, e := range entries {
		if e.Kind == "direction" {
			attention = append(attention, fmt.Sprintf("#%d 方向性意见（%s），推荐%s", e.N, e.State, e.Recommend))
		}
	}
	if len(attention) > 0 {
		lines = append(lines, "要特别注意：")
		for _, a := range attention {
			lines = append(lines, "- "+a)
		}
	} else {
		lines = append(lines, "没有要特别注意的项。")
	}
	if hasDiff {
		line := fmt.Sprintf("变了什么：%d 处块级变化", listed)
		if hidden > 0 {
			line += fmt.Sprintf("（另有 %d 处没列）", hidden)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// ---------- what changed ----------

// translation properties say where a box sits; the others (size, padding, any token) say what the box is.
var translation = map[string]bool{"top": true, "left": true, "right": true, "bottom": true, "x": true, "y": true}

type listedChange struct {
	c    *frontmatter.Map
	kept []*frontmatter.Map // the property changes above the tolerance; empty for a pixel-only or an added/removed one
}

// visibleChanges is the changes of a canvas-diff a human can see: block-level (an anchor is a block), above the
// tolerance, and not only a move that another change of the same state explains.
//
//   - added / removed: always.
//   - changed: a property change counts when it is a token value (no delta) or moved more than PositionTolerance px;
//     with none left, the area's pixel difference has to be over PixelThreshold percent.
//   - a block whose only counted changes are moves (top / left / …) is a ripple, not a change of its own, when the same
//     state has another counted change that is not a bare move: it was pushed by that one.
func visibleChanges(changed []any) (listed []listedChange, hidden int) {
	type cand struct {
		c        *frontmatter.Map
		kept     []*frontmatter.Map
		moveOnly bool
		state    string
	}
	var cands []cand
	for _, raw := range changed {
		c, _ := asMap(raw)
		k := cand{c: c, state: field(c, "state")}
		switch get(c, "kind") {
		case "added", "removed":
		default:
			changes, _ := asList(c.Get("changes"))
			for _, x := range changes {
				xm, ok := asMap(x)
				if !ok {
					continue
				}
				delta, hasDelta := xm.Get("delta").(float64)
				if !hasDelta || math.Abs(delta) > PositionTolerance {
					k.kept = append(k.kept, xm)
				}
			}
			pixel, _ := c.Get("pixelPercent").(float64)
			if len(k.kept) == 0 && !(pixel > PixelThreshold) {
				hidden++
				continue
			}
			k.moveOnly = len(k.kept) > 0
			for _, xm := range k.kept {
				if _, hasDelta := xm.Get("delta").(float64); !hasDelta || !translation[field(xm, "property")] {
					k.moveOnly = false
				}
			}
		}
		cands = append(cands, k)
	}
	pushers := map[string]int{}
	for _, k := range cands {
		if !k.moveOnly {
			pushers[k.state]++
		}
	}
	for _, k := range cands {
		if k.moveOnly && pushers[k.state] > 0 {
			hidden++
			continue
		}
		listed = append(listed, listedChange{c: k.c, kept: k.kept})
	}
	return listed, hidden
}

func (b *builder) changes(r *Round) (part string, listedCount, hiddenCount int, unmatched []SelfCheckEntry) {
	head := `<div data-part="changes"><h3>从你上次看的那版到现在变了什么</h3>
`
	tail := "\n</div><!-- /changes -->"
	if !r.HasDiff {
		return head + `<p class="muted">没有可比的上一版，这一轮不列变化。</p>` + tail, 0, 0, nil
	}
	changed, _ := asList(get(r.Diff, "changed"))
	listed, hidden := visibleChanges(changed)

	var selfList []any
	if r.HasSelfCheck {
		selfList, _ = asList(r.SelfCheck)
	}
	selfChecks := map[string]*frontmatter.Map{}
	for _, c := range selfList {
		cm, _ := asMap(c)
		selfChecks[placeKey(cm.Get("state"), cm.Get("anchor"))] = cm
	}
	used := map[string]bool{}

	var cards []string
	for _, l := range listed {
		c := l.c
		state, anchor := field(c, "state"), field(c, "anchor")
		var what string
		switch get(c, "kind") {
		case "added":
			what = "这一版新增了这个块"
		case "removed":
			what = "这一版没有了这个块"
		default:
			var parts []string
			for _, xm := range l.kept {
				parts = append(parts, field(xm, "property")+"："+field(xm, "before")+" → "+field(xm, "after"))
			}
			if p, ok := c.Get("pixelPercent").(float64); ok && p > PixelThreshold {
				parts = append(parts, fmt.Sprintf("区域像素差 %.2f%%", p))
			}
			what = strings.Join(parts, "；")
		}
		shots := ""
		if s := c.Get("shots"); frontmatter.Truthy(s) {
			before := b.carry("change "+state+" · "+anchor+" before picture", jsString(get(s, "before")))
			after := b.carry("change "+state+" · "+anchor+" after picture", jsString(get(s, "after")))
			shots = `<div class="pair"><figure><img src="` + esc(before) + `" alt="改前"><figcaption>改前</figcaption></figure><figure><img src="` + esc(after) + `" alt="改后"><figcaption>改后</figcaption></figure></div>`
		}
		key := placeKey(c.Get("state"), c.Get("anchor"))
		said := selfChecks[key]
		reason := ""
		if said != nil {
			used[key] = true
			reason = `<p class="selfcheck" data-reason="given"><strong>designer 自检：</strong>` + esc(field(said, "why")) + `<span class="muted">（designer 写的改动：` + esc(field(said, "what")) + `）</span></p>`
		} else if r.HasSelfCheck {
			reason = `<p class="selfcheck none" data-reason="none"><strong>designer 没说明为什么改。</strong></p>`
		}
		cards = append(cards, fmt.Sprintf(`<article data-kind="change"><h4>%s · %s</h4><p>%s</p>
%s
%s
</article>`, esc(state), esc(anchor), esc(what), reason, shots))
	}
	body := `<p class="muted">没有人眼看得出的块级变化。</p>`
	if len(cards) > 0 {
		body = strings.Join(cards, "\n")
	}
	if hidden > 0 {
		body += fmt.Sprintf("\n"+`<p class="muted">另有 %d 处没列（低于容差的改动，或只是被别的块顶开的连带位移）。</p>`, hidden)
	}
	for _, c := range selfList {
		cm, _ := asMap(c)
		if !used[placeKey(cm.Get("state"), cm.Get("anchor"))] {
			unmatched = append(unmatched, SelfCheckEntry{State: field(cm, "state"), Anchor: field(cm, "anchor"), What: field(cm, "what"), Why: field(cm, "why")})
		}
	}
	return head + body + tail, len(listed), hidden, unmatched
}

// ---------- block three: the current intent ----------

func (b *builder) intentBlock(in Inputs) string {
	var arts []string
	for _, e := range in.Intent.Entries {
		var refs []string
		for _, r := range e.References {
			li := `<li><strong>` + esc(r.Source) + `</strong>：` + esc(r.Point)
			if r.Image != "" {
				p := r.Image
				if !filepath.IsAbs(p) {
					p = filepath.Join(in.IntentDir, p)
				}
				if out := b.carry("intent "+e.Block+" reference picture", p); out != "" {
					li += `<figure><img src="` + esc(out) + `" alt="` + esc(r.Source) + `"></figure>`
				}
			}
			refs = append(refs, li+`</li>`)
		}
		refList := ""
		if len(refs) > 0 {
			refList = `<ul class="refs">` + strings.Join(refs, "\n") + `</ul>`
		}
		arts = append(arts, `<article data-block="`+esc(e.Block)+`"><h3>`+esc(e.Block)+`</h3>
<p>`+esc(e.Intent)+`</p>
`+refList+`
<blockquote class="said"><p>你说：「`+strings.ReplaceAll(esc(e.Quote), "\n", "<br>")+`」</p></blockquote>
</article>`)
	}
	list := func(name, title string, items []string) string {
		if len(items) == 0 {
			return ""
		}
		var lis []string
		for _, it := range items {
			lis = append(lis, "<li>"+esc(it)+"</li>")
		}
		return `<div data-part="` + name + `"><h3>` + title + `</h3><ul>` + strings.Join(lis, "") + `</ul></div><!-- /` + name + ` -->` + "\n"
	}
	return `<section data-section="intent"><h2>当前意图</h2>
` + strings.Join(arts, "\n") + `
` + list("decisions", "人的决定", in.Intent.Decisions) + list("forks", "还没定的分叉", in.Intent.Forks) + `</section>
`
}

const pageHead = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{title}}</title>
<style>
:root { --bg:#fff; --fg:#1d1d1f; --muted:#6b6b72; --line:#e2e2e6; --card:#f7f7f9; --accent:#0a5bd8; --warn-bg:#fff1d6; --warn-fg:#7a4a00; }
@media (prefers-color-scheme: dark) { :root:not([data-theme="light"]) { --bg:#141416; --fg:#ececf0; --muted:#9a9aa3; --line:#2c2c31; --card:#1c1c20; --accent:#6aa3ff; --warn-bg:#3a2c0e; --warn-fg:#ffd58a; } }
:root[data-theme="dark"] { --bg:#141416; --fg:#ececf0; --muted:#9a9aa3; --line:#2c2c31; --card:#1c1c20; --accent:#6aa3ff; --warn-bg:#3a2c0e; --warn-fg:#ffd58a; }
body { margin:0; background:var(--bg); color:var(--fg); font:16px/1.6 system-ui, sans-serif; }
main { max-width:1100px; margin:0 auto; padding:24px 16px 64px; }
h1 { font-size:24px; } h2 { font-size:20px; margin-top:40px; border-bottom:1px solid var(--line); padding-bottom:6px; } h3 { font-size:17px; margin:16px 0 8px; } h4 { margin:12px 0 4px; font-size:16px; }
article { background:var(--card); border:1px solid var(--line); border-radius:8px; padding:14px 16px; margin:14px 0; }
.num { color:var(--accent); font-variant-numeric:tabular-nums; } .tag { font-size:13px; border:1px solid var(--line); border-radius:4px; padding:0 6px; }
.muted { color:var(--muted); } blockquote { margin:8px 0; padding-left:12px; border-left:3px solid var(--line); }
.frame { margin:12px 0; } .frame-scroll { overflow:auto; border:1px solid var(--line); border-radius:6px; background:#fff; max-width:100%; } .frame iframe { display:block; border:0; max-width:none; }
.versions { margin:8px 0 0; font-variant-numeric:tabular-nums; } .ver.latest { font-weight:600; }
.pair { display:flex; flex-wrap:wrap; gap:12px; } figure { margin:0; } figure img { max-width:100%; max-height:520px; width:auto; height:auto; border:1px solid var(--line); border-radius:4px; background:#fff; } figcaption { font-size:13px; color:var(--muted); }
.rec, .selfcheck { margin:10px 0 4px; } .selfcheck.none { color:var(--warn-fg); } .score { font-size:32px; margin:8px 0 0; } a { color:var(--accent); } ul.refs { padding-left:20px; }
</style>
</head>
<body>
<main>
<h1>{{h1}}</h1>
<p class="muted">每条要你回的有编号，在对话里按编号回。</p>
`

const pageTail = `
</main>
</body>
</html>
`
