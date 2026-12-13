package seo

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type pg struct{ title, description, head, body string }

func livePage(o pg) string {
	if o.title == "" {
		o.title = "Weeknight dinners in 20 minutes"
	}
	if o.description == "" {
		o.description = "Twelve dinners you can cook on a weeknight."
	}
	if o.body == "" {
		o.body = "<h1>x</h1>"
	}
	return `<!doctype html><html lang="en"><head><title>` + o.title + `</title><meta name="description" content="` + o.description + `">` + o.head + `</head><body>` + o.body + `</body></html>`
}

// build is a build output: `/` and `/blog/weeknight-dinners/` (the page the PR changed).
func build(t *testing.T, over pg) string {
	t.Helper()
	dist := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dist, "blog", "weeknight-dinners"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte(livePage(pg{title: "Cookbook", description: "Recipes."})), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "blog", "weeknight-dinners", "index.html"), []byte(livePage(over)), 0o644); err != nil {
		t.Fatal(err)
	}
	return dist
}

type livePg struct {
	status  int
	html    string
	headers map[string]string
}

type liveSite struct {
	pages   map[string]livePg
	sitemap any               // []string of paths, or a string served as it is
	files   map[string]string // raw bodies, `{base}` is the server's own address
}

// serve is a local static server standing in for the live site.
func serve(t *testing.T, s liveSite) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "http://" + r.Host
		raw := ""
		have := false
		if r.URL.Path == "/sitemap.xml" {
			have = true
			switch v := s.sitemap.(type) {
			case string:
				raw = strings.ReplaceAll(v, "{base}", base)
			case []string:
				raw = "<urlset>"
				for _, p := range v {
					raw += "<url><loc>" + base + p + "</loc></url>"
				}
				raw += "</urlset>"
			}
		} else if f, ok := s.files[r.URL.Path]; ok {
			have, raw = true, strings.ReplaceAll(f, "{base}", base)
		}
		if have {
			w.Header().Set("content-type", "application/xml")
			fmt.Fprint(w, raw)
			return
		}
		p, ok := s.pages[r.URL.Path]
		if !ok {
			w.WriteHeader(404)
			fmt.Fprint(w, "not found")
			return
		}
		for k, v := range p.headers {
			w.Header().Set(k, v)
		}
		w.Header().Set("content-type", "text/html")
		if p.status != 0 {
			w.WriteHeader(p.status)
		}
		fmt.Fprint(w, p.html)
	}))
	t.Cleanup(srv.Close)
	return srv
}

const livePath = "/blog/weeknight-dinners/"

func entryFor(base string) []LiveEntry {
	k := "weeknight dinner ideas"
	return []LiveEntry{{URL: base + livePath, Keyword: &k}}
}

func itemsOf(p LivePage) map[string]bool {
	return map[string]bool{"status": p.Status.OK, "noindex": p.Noindex.OK, "meta": p.Meta.OK, "sitemap": p.Sitemap.OK}
}

func checkAll(t *testing.T, entries []LiveEntry, dist string) *LiveReport {
	t.Helper()
	r, err := CheckAll(entries, dist, HTTPFetch())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestALivePageThatMatchesTheBuildIsIndexableAndInTheSitemapPassesAllFourItems(t *testing.T) {
	dist := build(t, pg{})
	srv := serve(t, liveSite{pages: map[string]livePg{livePath: {html: livePage(pg{})}}, sitemap: []string{livePath}})
	r := checkAll(t, entryFor(srv.URL), dist)
	if !reflect.DeepEqual(itemsOf(r.Pages[0]), map[string]bool{"status": true, "noindex": true, "meta": true, "sitemap": true}) || r.Verdict() != "pass" || len(r.Failed) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestAPageGivenNoindexInItsMetaRobotsFailsOnlyTheNoindexItem(t *testing.T) {
	dist := build(t, pg{})
	srv := serve(t, liveSite{pages: map[string]livePg{livePath: {html: livePage(pg{head: `<meta content="noindex, follow" name="robots">`})}}, sitemap: []string{livePath}})
	r := checkAll(t, entryFor(srv.URL), dist)
	if !reflect.DeepEqual(itemsOf(r.Pages[0]), map[string]bool{"status": true, "noindex": false, "meta": true, "sitemap": true}) || r.Verdict() != "fail" ||
		len(r.Failed) != 1 || r.Failed[0].Item != "noindex" || r.Failed[0].URL != srv.URL+livePath {
		t.Fatalf("%+v", r)
	}
}

func TestNoindexInTheXRobotsTagHeaderFailsToo(t *testing.T) {
	dist := build(t, pg{})
	for header, ok := range map[string]bool{"noindex": false, "googlebot: noindex": false, "none": false, "max-snippet:50": true} {
		srv := serve(t, liveSite{pages: map[string]livePg{livePath: {html: livePage(pg{}), headers: map[string]string{"x-robots-tag": header}}}, sitemap: []string{livePath}})
		if got := checkAll(t, entryFor(srv.URL), dist).Pages[0].Noindex.OK; got != ok {
			t.Errorf("%s: %v", header, got)
		}
	}
}

func TestALiveTitleOrDescriptionThatDiffersFromTheBuildFailsTheMetaItem(t *testing.T) {
	dist := build(t, pg{})
	srv := serve(t, liveSite{pages: map[string]livePg{livePath: {html: livePage(pg{title: "Old title"})}}, sitemap: []string{livePath}})
	p := checkAll(t, entryFor(srv.URL), dist).Pages[0]
	if !reflect.DeepEqual(itemsOf(p), map[string]bool{"status": true, "noindex": true, "meta": false, "sitemap": true}) || !strings.Contains(p.Meta.Detail, "Old title") || !strings.Contains(p.Meta.Detail, "Weeknight dinners in 20 minutes") {
		t.Fatalf("%+v", p)
	}
	srv = serve(t, liveSite{pages: map[string]livePg{livePath: {html: livePage(pg{description: "Something older."})}}, sitemap: []string{livePath}})
	p = checkAll(t, entryFor(srv.URL), dist).Pages[0]
	if p.Meta.OK || !strings.Contains(p.Meta.Detail, "description") {
		t.Fatalf("%+v", p.Meta)
	}
}

func TestAPageMissingFromTheLiveSitemapFailsTheSitemapItemSoDoesASitemapThatIsNotThere(t *testing.T) {
	dist := build(t, pg{})
	a := serve(t, liveSite{pages: map[string]livePg{livePath: {html: livePage(pg{})}}, sitemap: []string{"/"}})
	p := checkAll(t, entryFor(a.URL), dist).Pages[0]
	if !reflect.DeepEqual(itemsOf(p), map[string]bool{"status": true, "noindex": true, "meta": true, "sitemap": false}) || !strings.Contains(p.Sitemap.Detail, "sitemap.xml") {
		t.Fatalf("%+v", p)
	}
	b := serve(t, liveSite{pages: map[string]livePg{livePath: {html: livePage(pg{})}}, sitemap: "<html>404</html>"})
	if checkAll(t, entryFor(b.URL), dist).Pages[0].Sitemap.OK {
		t.Fatal("a sitemap that lists nothing lists no page")
	}
}

func TestASitemapIndexIsFollowedToItsChildrenATrailingSlashIsNotADifferentPage(t *testing.T) {
	dist := build(t, pg{})
	srv := serve(t, liveSite{
		pages:   map[string]livePg{livePath: {html: livePage(pg{})}},
		sitemap: "<sitemapindex><sitemap><loc>{base}/sitemap-0.xml</loc></sitemap></sitemapindex>",
		files:   map[string]string{"/sitemap-0.xml": "<urlset><url><loc>{base}/blog/weeknight-dinners</loc></url></urlset>"},
	})
	if !checkAll(t, entryFor(srv.URL), dist).Pages[0].Sitemap.OK {
		t.Fatal("the child sitemap lists the page")
	}
}

func TestA404FailsTheStatusItemAndTheItemsThatNeedThePageCountAsFailed(t *testing.T) {
	dist := build(t, pg{})
	srv := serve(t, liveSite{sitemap: []string{livePath}})
	r := checkAll(t, entryFor(srv.URL), dist)
	p := r.Pages[0]
	if p.Status.OK || !strings.Contains(p.Status.Detail, "404") || p.Noindex.OK || p.Meta.OK || r.Verdict() != "fail" {
		t.Fatalf("%+v", p)
	}
	var items []string
	for _, f := range r.Failed {
		items = append(items, f.Item)
	}
	if !reflect.DeepEqual(items, []string{"status", "noindex", "meta"}) {
		t.Fatal(items)
	}
}

func TestASiteThatCannotBeReachedFailsTheStatusItemWithTheReason(t *testing.T) {
	dist := build(t, pg{})
	srv := serve(t, liveSite{})
	base := srv.URL
	srv.Close()
	p := checkAll(t, entryFor(base), dist).Pages[0]
	if p.Status.OK || !strings.Contains(p.Status.Detail, "连不上") || !strings.Contains(p.Status.Detail, "ECONNREFUSED") {
		t.Fatalf("%+v", p.Status)
	}
}

func TestEveryURLIsCheckedOnePassingPageDoesNotHideTheFailingOne(t *testing.T) {
	dist := build(t, pg{})
	srv := serve(t, liveSite{pages: map[string]livePg{livePath: {html: livePage(pg{})}, "/": {html: livePage(pg{title: "Stale", description: "Recipes."})}}, sitemap: []string{livePath, "/"}})
	entries := append(entryFor(srv.URL), LiveEntry{URL: srv.URL + "/"})
	r := checkAll(t, entries, dist)
	if len(r.Pages) != 2 || !r.Pages[0].Meta.OK || r.Pages[1].Meta.OK || len(r.Failed) != 1 || r.Failed[0].URL != srv.URL+"/" || r.Failed[0].Item != "meta" {
		t.Fatalf("%+v", r)
	}
}

func TestAURLWithNoPageInTheBuildIsAnInputError(t *testing.T) {
	dist := build(t, pg{})
	if _, err := DistFile(dist, "https://cookbook.example/blog/nothing-here/"); err == nil || !strings.Contains(err.Error(), "产物") {
		t.Fatal(err)
	}
	for _, u := range []string{"https://cookbook.example/", "https://cookbook.example/blog/weeknight-dinners", "https://cookbook.example/blog/weeknight-dinners/?utm=x#top"} {
		f, err := DistFile(dist, u)
		if err != nil || !strings.HasSuffix(f, "index.html") {
			t.Errorf("%s: %v %v", u, f, err)
		}
	}
}

func TestParseURLsReadsOneURLAndItsKeywordPerLineWhateverBulletOrBracketsTheWriterUsed(t *testing.T) {
	text := `
https://cookbook.example/blog/a/ 目标词：weeknight dinner ideas
- https://cookbook.example/blog/b/ 目标词: easy lunches
* <https://cookbook.example/blog/c/> 目标词：meal prep for two
- [ ] https://cookbook.example/blog/d/
这行不是网址
`
	got := ParseURLs(text)
	want := [][2]string{{"https://cookbook.example/blog/a/", "weeknight dinner ideas"}, {"https://cookbook.example/blog/b/", "easy lunches"}, {"https://cookbook.example/blog/c/", "meal prep for two"}, {"https://cookbook.example/blog/d/", ""}}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for i, w := range want {
		k := ""
		if got[i].Keyword != nil {
			k = *got[i].Keyword
		}
		if got[i].URL != w[0] || k != w[1] || (w[1] == "") != (got[i].Keyword == nil) {
			t.Errorf("%d: %+v", i, got[i])
		}
	}
	if len(ParseURLs("")) != 0 {
		t.Fatal("no text, no URL")
	}
}

func TestFactsReadsTitleDescriptionAndRobotsWhateverTheAttributeOrderAndQuoteStyle(t *testing.T) {
	f := Facts(`<title> A &amp; B </title><meta content='Desc &quot;x&quot;' name='description'><meta content="noindex" name="robots">`)
	if str1(f.Title) != "A & B" || str1(f.Description) != `Desc "x"` || !f.Noindex {
		t.Fatalf("%+v", f)
	}
	e := Facts("<html></html>")
	if e.Title != nil || e.Description != nil || e.Noindex {
		t.Fatalf("%+v", e)
	}
}

func TestForbidsIndexReadsNoindexAndNoneWhereverTheyStandInARobotsValue(t *testing.T) {
	for v, want := range map[string]bool{
		"noindex": true, "noindex, follow": true, "googlebot: noindex": true, "none": true, "NOINDEX": true, "index, none": true,
		"max-snippet:50": false, "noindexed": false, "nonexistent": false, "index,follow": false, "": false, "x-noindex": false,
	} {
		if got := forbidsIndex(v); got != want {
			t.Errorf("%q: %v", v, got)
		}
	}
}

func fakeServed(html func() string) Fetch {
	return func(string) Response { return Response{Status: 200, Body: html()} }
}

func TestWaitLiveNotLiveUntilEveryPageServesTheBuildLiveAsSoonAsTheyAllDo(t *testing.T) {
	dist := build(t, pg{})
	polls, clock := 0, 0.0
	r, err := WaitLive(entryFor("https://cookbook.example"), dist, WaitOpts{
		Fetch: fakeServed(func() string {
			polls++
			if polls > 2 {
				return livePage(pg{})
			}
			return livePage(pg{title: "Old title"})
		}),
		IntervalMs: 60_000, MaxMs: 30 * 60_000, Sleep: func(ms float64) { clock += ms }, Now: func() float64 { return clock },
	})
	if err != nil || !r.Live || r.WaitedMs != 120_000 {
		t.Fatalf("polled at 0, 1 and 2 minutes; the third poll matched: %+v %v", r, err)
	}
}

func TestWaitLiveAfterTheWaitThePagesStillNotServingTheBuildAreListed(t *testing.T) {
	dist := build(t, pg{})
	clock, sleeps := 0.0, 0
	r, err := WaitLive(entryFor("https://cookbook.example"), dist, WaitOpts{
		Fetch:      fakeServed(func() string { return livePage(pg{title: "Old title"}) }),
		IntervalMs: 60_000, MaxMs: 5 * 60_000, Sleep: func(ms float64) { sleeps++; clock += ms }, Now: func() float64 { return clock },
	})
	if err != nil || r.Live || !reflect.DeepEqual(r.Pending, []string{"https://cookbook.example/blog/weeknight-dinners/"}) || r.WaitedMs != 5*60_000 || sleeps != 5 {
		t.Fatalf("once a minute, five minutes: %+v %v %d", r, err, sleeps)
	}
}

func TestWaitLiveATitleThatMatchesWhileTheDescriptionIsStillOldIsNotLiveYet(t *testing.T) {
	dist := build(t, pg{})
	clock := 0.0
	r, err := WaitLive(entryFor("https://cookbook.example"), dist, WaitOpts{
		Fetch:      fakeServed(func() string { return livePage(pg{description: "Something older."}) }),
		IntervalMs: 60_000, MaxMs: 60_000, Sleep: func(ms float64) { clock += ms }, Now: func() float64 { return clock },
	})
	if err != nil || r.Live {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestWaitLiveTitleAndDescriptionMatchingWhileTheBodyIsStillOldIsNotLiveYet(t *testing.T) {
	dist := build(t, pg{body: "<p>Five weeknight dinners.</p>"})
	clock := 0.0
	r, err := WaitLive(entryFor("https://cookbook.example"), dist, WaitOpts{
		Fetch:      fakeServed(func() string { return livePage(pg{body: "<p>Nine weeknight dinners.</p>"}) }),
		IntervalMs: 60_000, MaxMs: 60_000, Sleep: func(ms float64) { clock += ms }, Now: func() float64 { return clock },
	})
	if err != nil || r.Live || len(r.Pending) != 1 || r.Pending[0] != "https://cookbook.example"+livePath {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestWaitLiveGoesLiveAtTheFirstPollThatServesTheNewBody(t *testing.T) {
	dist := build(t, pg{body: "<p>Five weeknight dinners.</p>"})
	polls, clock := 0, 0.0
	r, err := WaitLive(entryFor("https://cookbook.example"), dist, WaitOpts{
		Fetch: fakeServed(func() string {
			polls++
			if polls > 2 {
				return livePage(pg{body: "<p>Five weeknight dinners.</p>"})
			}
			return livePage(pg{body: "<p>Nine weeknight dinners.</p>"})
		}),
		IntervalMs: 60_000, MaxMs: 30 * 60_000, Sleep: func(ms float64) { clock += ms }, Now: func() float64 { return clock },
	})
	if err != nil || !r.Live || r.WaitedMs != 120_000 {
		t.Fatalf("polled at 0, 1 and 2 minutes; the third poll served the new body: %+v %v", r, err)
	}
}

func TestWaitLiveABodyThatDiffersOnlyInScriptsStylesCommentsAttributesAndWhitespaceIsLive(t *testing.T) {
	built := `<main id="a1b2"><h1>Weeknight   dinners</h1>
  <p class="intro-3f9c">Five <a href="/blog/x/" data-build="111">quick</a> ones &amp; more.</p></main>
<script>window.__build = "111";</script><style>.x{color:red}</style><!-- built 111 -->`
	served := `<main id="zz99">
<h1>Weeknight dinners</h1>

<p class="intro-77aa">Five <a href="/blog/x/" data-build="222">quick</a>
ones &amp; more.</p></main>
<script nonce="n7">window.__build = "222"; inject()</script><style>.y{color:blue}</style><noscript>enable js</noscript><!-- edge 222 -->`
	dist := build(t, pg{body: built})
	clock := 0.0
	r, err := WaitLive(entryFor("https://cookbook.example"), dist, WaitOpts{
		Fetch:      fakeServed(func() string { return livePage(pg{body: served}) }),
		IntervalMs: 60_000, MaxMs: 30 * 60_000, Sleep: func(ms float64) { clock += ms }, Now: func() float64 { return clock },
	})
	if err != nil || !r.Live || r.WaitedMs != 0 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestWaitLiveABodyWrittenWithNamedEntitiesOnOneSideAndTheCharactersOnTheOtherIsLive(t *testing.T) {
	built := "<p>© 2026 Cookbook — Five “quick” dinners…</p>"
	served := "<p>&copy; 2026 Cookbook &mdash; Five &ldquo;quick&rdquo; dinners&hellip;</p>"
	dist := build(t, pg{body: built})
	clock := 0.0
	r, err := WaitLive(entryFor("https://cookbook.example"), dist, WaitOpts{
		Fetch:      fakeServed(func() string { return livePage(pg{body: served}) }),
		IntervalMs: 60_000, MaxMs: 30 * 60_000, Sleep: func(ms float64) { clock += ms }, Now: func() float64 { return clock },
	})
	if err != nil || !r.Live || r.WaitedMs != 0 {
		t.Fatalf("the same words, one side spelled with entities: %+v %v", r, err)
	}
}

func TestLiveResultJSONKeepsTheOldKeyOrder(t *testing.T) {
	minutes, limit := 0.0, 30.0
	k := "kw"
	out := dump(LiveResult{Verdict: "fail", WaitedMinutes: &minutes, LimitMinutes: &limit, Pages: []LivePage{{URL: "u", Keyword: &k, Status: pass("200"), Noindex: fail("x"), Meta: pass(""), Sitemap: pass("")}}, Failed: []FailedItem{{"u", "noindex", "x"}}})
	want := "{\n  \"verdict\": \"fail\",\n  \"waitedMinutes\": 0,\n  \"limitMinutes\": 30,\n  \"pages\": [\n    {\n      \"url\": \"u\",\n      \"keyword\": \"kw\",\n      \"status\": {\n        \"ok\": true,\n        \"detail\": \"200\"\n      },\n      \"noindex\": {\n        \"ok\": false,\n        \"detail\": \"x\"\n      },"
	if !strings.HasPrefix(out, want) {
		t.Fatal(out)
	}
	notLive := dump(LiveResult{Verdict: "not-live", WaitedMinutes: &minutes, LimitMinutes: &limit, Pending: []string{"u"}, Pages: []LivePage{}, Failed: []FailedItem{}})
	if notLive != "{\n  \"verdict\": \"not-live\",\n  \"waitedMinutes\": 0,\n  \"limitMinutes\": 30,\n  \"pending\": [\n    \"u\"\n  ],\n  \"pages\": [],\n  \"failed\": []\n}" {
		t.Fatal(notLive)
	}
}

// ---- local changes.jsonl ledger & consecutive rollback check ----

func okItem() *Obj {
	o := NewObj()
	o.Set("ok", true)
	o.Set("detail", "")
	return o
}

func failItem(detail string) *Obj {
	o := NewObj()
	o.Set("ok", false)
	o.Set("detail", detail)
	return o
}

func resultOf(verdict string, keyword0 any) any {
	mk := func(url string, kw any) any {
		o := NewObj()
		o.Set("url", url)
		o.Set("keyword", kw)
		for _, k := range LiveItems {
			if verdict == "fail" && k == "noindex" {
				o.Set(k, failItem("noindex"))
			} else {
				o.Set(k, okItem())
			}
		}
		return o
	}
	r := NewObj()
	r.Set("verdict", verdict)
	r.Set("pages", []any{mk("https://cookbook.example/blog/weeknight-dinners/", keyword0), mk("https://cookbook.example/blog/meal-prep/", "meal prep for two")})
	r.Set("failed", []any{})
	return r
}

func TestBuildAndAppendChangeRecordWritesLocalJSONLAndListsBySinceAndStatus(t *testing.T) {
	recordsDir := filepath.Join(t.TempDir(), "records")

	rec1, err := BuildChangeRecord(resultOf("pass", "weeknight dinner ideas"), "", "2026-10-01", "PR #10", "")
	if err != nil {
		t.Fatal(err)
	}
	if rec1.Status != "pass" || len(rec1.Pages) != 2 {
		t.Fatalf("unexpected rec1: %+v", rec1)
	}
	if _, err := AppendChangeRecord(recordsDir, rec1); err != nil {
		t.Fatal(err)
	}

	rec2, err := BuildChangeRecord(resultOf("pass", nil), "pass", "2026-11-16", "PR #321", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AppendChangeRecord(recordsDir, rec2); err != nil {
		t.Fatal(err)
	}

	rec3, err := BuildChangeRecord(resultOf("fail", "weeknight dinner ideas"), "", "2026-11-18", "PR #325", "noindex detected")
	if err != nil {
		t.Fatal(err)
	}
	if rec3.Status != "rollback" || rec3.Pages[0].Noindex {
		t.Fatalf("unexpected rec3: %+v", rec3)
	}
	if _, err := AppendChangeRecord(recordsDir, rec3); err != nil {
		t.Fatal(err)
	}

	// Default ListChanges returns pass rows only
	rows, err := ListChanges(recordsDir, "2026-11-01", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Date != "2026-11-16" || rows[0].Ref != "PR #321" || rows[0].Keyword != nil || !rows[0].Checks.Noindex {
		t.Fatalf("unexpected pass rows since 2026-11-01: %+v", rows)
	}

	// status=all returns both pass and rollback rows since 2026-11-01
	allRows, err := ListChanges(recordsDir, "2026-11-01", "all")
	if err != nil {
		t.Fatal(err)
	}
	if len(allRows) != 4 || allRows[2].Status != "rollback" || allRows[2].Reason != "noindex detected" || allRows[2].Checks.Noindex {
		t.Fatalf("unexpected all rows: %+v", allRows)
	}
}

func TestBuildChangeRecordValidatesStatusVerdictAndDate(t *testing.T) {
	if _, err := BuildChangeRecord(resultOf("not-live", "x"), "", "2026-11-16", "", ""); err == nil || !strings.Contains(err.Error(), "not-live") {
		t.Fatalf("not-live should be refused: %v", err)
	}
	if _, err := BuildChangeRecord(resultOf("fail", "x"), "pass", "2026-11-16", "", ""); err == nil || !strings.Contains(err.Error(), "全过") {
		t.Fatalf("fail marked as pass should be refused: %v", err)
	}
	if _, err := BuildChangeRecord(resultOf("pass", "x"), "invalid", "2026-11-16", "", ""); err == nil {
		t.Fatal("invalid status should be refused")
	}
	if _, err := BuildChangeRecord(resultOf("pass", "x"), "pass", "16 Nov", "", ""); err == nil || !strings.Contains(err.Error(), "YYYY-MM-DD") {
		t.Fatalf("bad date: %v", err)
	}
}

func TestCheckConsecutiveRollbackTracksLatestStatusPerURLWithoutGH(t *testing.T) {
	recordsDir := filepath.Join(t.TempDir(), "records")
	urlA := "https://cookbook.example/blog/weeknight-dinners/"
	urlB := "https://cookbook.example/blog/meal-prep/"
	urlC := "https://cookbook.example/pricing"

	// Missing file -> false
	res, err := CheckConsecutiveRollback(recordsDir, []string{urlA})
	if err != nil || res.ConsecutiveRollback || res.URLs[0].FromRollback {
		t.Fatalf("empty ledger: %+v %v", res, err)
	}

	// Pass -> false
	p1, _ := BuildChangeRecord(resultOf("pass", "k"), "pass", "2026-11-10", "PR #1", "")
	_, _ = AppendChangeRecord(recordsDir, p1)
	res, err = CheckConsecutiveRollback(recordsDir, []string{urlA})
	if err != nil || res.ConsecutiveRollback || res.URLs[0].LastStatus != "pass" {
		t.Fatalf("after pass: %+v %v", res, err)
	}

	// Rollback -> true for urlA and urlB, false for urlC
	rb, _ := BuildChangeRecord(resultOf("fail", "k"), "rollback", "2026-11-12", "PR #2", "noindex")
	_, _ = AppendChangeRecord(recordsDir, rb)
	res, err = CheckConsecutiveRollback(recordsDir, []string{urlA, urlC})
	if err != nil || !res.ConsecutiveRollback || !res.URLs[0].FromRollback || res.URLs[0].LastRef != "PR #2" || res.URLs[1].FromRollback {
		t.Fatalf("after rollback: %+v %v", res, err)
	}

	// Subsequent pass resets consecutive rollback back to false
	p2, _ := BuildChangeRecord(resultOf("pass", "k"), "pass", "2026-11-14", "PR #3", "")
	_, _ = AppendChangeRecord(recordsDir, p2)
	res, err = CheckConsecutiveRollback(recordsDir, []string{urlA, urlB})
	if err != nil || res.ConsecutiveRollback || res.URLs[0].FromRollback || res.URLs[1].FromRollback {
		t.Fatalf("after subsequent pass: %+v %v", res, err)
	}
}
