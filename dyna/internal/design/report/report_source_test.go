package report

// The `source` of the researcher's file: the report reads it the way `dyna research submit --light` does, and shows
// under each step's pictures the page the artifact was taken from.

import (
	"regexp"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/research"
)

// ogResearch is fixtureResearch with its pictures taken from real product pages (`source: og-image`): every step has
// its page.
func ogResearch() J {
	r := fixtureResearch()
	delete(r, "mobbin")
	r["source"] = "og-image"
	for i, it := range r["items"].(L) {
		for _, st := range it.(J)["path"].(L) {
			st.(J)["url"] = "https://acme.example/pricing" + itoa(i)
		}
	}
	return r
}

func TestUnderEachStepOfANonMobbinSourceTheReportSaysWhichPageItWasTakenFrom(t *testing.T) {
	r := build(t, over{research: ogResearch()})
	first := article(r.HTML, entryOf(r.Entries, byOpinion(1)).N)
	match(t, first, `取自 <a href="https://acme\.example/pricing0"[^>]*>https://acme\.example/pricing0</a>`)
	second := article(r.HTML, entryOf(r.Entries, byOpinion(2)).N)
	match(t, second, `取自 <a href="https://acme\.example/pricing1"`)
	if count(r.HTML, `取自 <a`) != 2 {
		t.Fatalf("one line per step, got %d", count(r.HTML, `取自 <a`))
	}
}

func TestAStepWithoutAPageAddressHasNoTakenFromLine(t *testing.T) {
	r := build(t, over{})
	if count(r.HTML, `取自`) != 0 {
		t.Fatal("the fixture's steps have no url")
	}
}

func TestTheAddressIsEscapedAndOnlyAWebAddressBecomesALink(t *testing.T) {
	r := ogResearch()
	r["items"].(L)[0].(J)["path"].(L)[0].(J)["url"] = `javascript:alert("x")`
	r["items"].(L)[1].(J)["path"].(L)[0].(J)["url"] = `https://acme.example/a?x=1&y="2"`
	out := build(t, over{research: r})
	if count(out.HTML, `href="javascript`) != 0 || count(out.HTML, `alert\("x"\)`) != 0 {
		t.Fatal("a non-web address became a link or went in unescaped")
	}
	match(t, out.HTML, `href="https://acme\.example/a\?x=1&amp;y=&quot;2&quot;"`)
}

func TestACoverageGapIsRefusedForEverySourceButUnavailable(t *testing.T) {
	r := ogResearch()
	r["uncovered"] = L{}
	refused(t, over{research: r}, `opinion 4 has neither a research item nor an entry in research.uncovered`)
}

func TestSourceMobbinAndSourceUnavailableReadLikeTheOldMobbinField(t *testing.T) {
	r := fixtureResearch()
	delete(r, "mobbin")
	r["source"] = "mobbin"
	if got, want := build(t, over{research: r}).HTML, build(t, over{}).HTML; got != want {
		t.Fatal("source: mobbin and mobbin: connected make different pages")
	}
	down := J{"mode": "light", "source": "unavailable", "message": NoReferenceMessage, "reason": "search_screens 返回要先登录", "items": L{}}
	opinions := regexp.MustCompile(`<section data-section="opinions">[\s\S]*?</section>`).FindString(build(t, over{research: down}).HTML)
	if count(opinions, NoReferenceMessage) != 4 {
		t.Fatal(opinions)
	}
}

func TestSourceAndMobbinTogetherOrASourceOfNoKindAreRefused(t *testing.T) {
	both := fixtureResearch()
	both["source"] = "og-image"
	refused(t, over{research: both}, `source 和 mobbin 不能同时写`)
	none := fixtureResearch()
	delete(none, "mobbin")
	refused(t, over{research: none}, `缺 source`)
	bad := ogResearch()
	bad["source"] = "OG Image"
	refused(t, over{research: bad}, `source 要写`)
}

func TestTheReportAndTheReturnCheckAgreeOnWhichSourceIsWhich(t *testing.T) {
	for _, src := range []J{{"source": "og-image"}, {"source": "mobbin"}, {"source": "unavailable"}, {"mobbin": "connected"}, {"mobbin": "unavailable"}, {"mobbin": "og-image"}, {"source": "og-image", "mobbin": "connected"}, {}} {
		top, _ := asMap(parsed(t, src))
		_, _, err := research.LightSource(top)
		in := ogResearch()
		delete(in, "source")
		for k, v := range src {
			in[k] = v
		}
		if src["source"] == "unavailable" || src["mobbin"] == "unavailable" {
			in = J{"mode": "light", "message": NoReferenceMessage, "reason": "x", "items": L{}}
			for k, v := range src {
				in[k] = v
			}
		}
		_, buildErr := buildWith(t, over{research: in})
		if (err != nil) != (buildErr != nil) {
			t.Errorf("%v: check says %v, report says %v", src, err, buildErr)
		}
	}
}
