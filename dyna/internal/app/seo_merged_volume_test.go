package app

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// `dyna seo merged-volume` reads the raw answer of OpenSEO's keyword metrics call and reports the words that share one
// merged search volume. The first fixture is the real answer of a scan on 2026-12-03 (US, English); the second is
// the same batch asked again with clickstream data.

const mergedDefault = `{"keywords":[
{"keyword":"toefl score","search_volume":2400,"keyword_difficulty":29,"cpc":0.44,"competition":0.03,"competition_level":"LOW","main_intent":"informational"},
{"keyword":"toefl scoring","search_volume":2400,"keyword_difficulty":29,"cpc":0.44,"competition":0.03,"competition_level":"LOW","main_intent":"informational"},
{"keyword":"toefl score scale","search_volume":590,"keyword_difficulty":17,"cpc":null,"main_intent":"informational"},
{"keyword":"toefl max score","search_volume":320,"keyword_difficulty":12,"cpc":null,"main_intent":"informational"},
{"keyword":"how is toefl scored","search_volume":90,"keyword_difficulty":20,"cpc":null,"main_intent":"informational"},
{"keyword":"toefl grading scale","search_volume":70,"keyword_difficulty":17,"cpc":null,"main_intent":"informational"},
{"keyword":"toefl score conversion","search_volume":30,"keyword_difficulty":50,"cpc":null,"main_intent":"informational"},
{"keyword":"toefl band score","search_volume":20,"keyword_difficulty":null,"cpc":null,"main_intent":"informational"},
{"keyword":"new toefl score scale","search_volume":10,"keyword_difficulty":null,"cpc":null,"main_intent":"informational"}
],"meta":{"credits":9}}`

const mergedClickstream = `{"keywords":[
{"keyword":"toefl score","search_volume":719,"keyword_difficulty":29,"cpc":0.44},
{"keyword":"toefl scoring","search_volume":60,"keyword_difficulty":29,"cpc":0.44},
{"keyword":"toefl score scale","search_volume":53,"keyword_difficulty":17,"cpc":null},
{"keyword":"toefl grader","search_volume":1,"keyword_difficulty":29,"cpc":0.44}
],"meta":{"credits":16}}`

func mergedRun(t *testing.T, body string) (string, string, int) {
	t.Helper()
	return seoRun{}.do("merged-volume", write(t, filepath.Join(t.TempDir(), "metrics.json"), body))
}

type mergedGroup struct {
	SearchVolume      float64  `json:"searchVolume"`
	KeywordDifficulty float64  `json:"keywordDifficulty"`
	Cpc               float64  `json:"cpc"`
	Keywords          []string `json:"keywords"`
}

func mergedGroups(t *testing.T, out string) []mergedGroup {
	t.Helper()
	var got struct {
		Groups []mergedGroup `json:"groups"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not the groups JSON: %v\n%s", err, out)
	}
	if got.Groups == nil {
		t.Fatalf("groups must be an array, never null: %s", out)
	}
	return got.Groups
}

func TestMergedVolumeReportsTheRealDefaultAnswer(t *testing.T) {
	out, errs, code := mergedRun(t, mergedDefault)
	if code != 1 || errs != "" {
		t.Fatal(code, errs, out)
	}
	groups := mergedGroups(t, out)
	if len(groups) != 1 {
		t.Fatalf("want exactly one group, got %+v", groups)
	}
	g := groups[0]
	if g.SearchVolume != 2400 || g.KeywordDifficulty != 29 || g.Cpc != 0.44 || strings.Join(g.Keywords, ",") != "toefl score,toefl scoring" {
		t.Fatalf("%+v", g)
	}
}

func TestMergedVolumeIsQuietOnceClickstreamSplitsThem(t *testing.T) {
	out, errs, code := mergedRun(t, mergedClickstream)
	if code != 0 || errs != "" || len(mergedGroups(t, out)) != 0 {
		t.Fatal(code, errs, out)
	}
}

func TestMergedVolumeIgnoresRowsWithAnEmptyField(t *testing.T) {
	// Two small words with the same volume and difficulty and no cpc are a coincidence, not a merged group.
	out, _, code := mergedRun(t, `{"keywords":[
{"keyword":"a","search_volume":90,"keyword_difficulty":20,"cpc":null},
{"keyword":"b","search_volume":90,"keyword_difficulty":20,"cpc":null},
{"keyword":"c","search_volume":50,"keyword_difficulty":null,"cpc":0.1},
{"keyword":"d","search_volume":50,"keyword_difficulty":null,"cpc":0.1},
{"keyword":"e","search_volume":40,"keyword_difficulty":10},
{"keyword":"f","search_volume":40,"keyword_difficulty":10}]}`)
	if code != 0 || len(mergedGroups(t, out)) != 0 {
		t.Fatal(code, out)
	}
}

func TestMergedVolumeDoesNotReportAZeroVolume(t *testing.T) {
	out, _, code := mergedRun(t, `{"keywords":[
{"keyword":"a","search_volume":0,"keyword_difficulty":20,"cpc":0.1},
{"keyword":"b","search_volume":0,"keyword_difficulty":20,"cpc":0.1}]}`)
	if code != 0 || len(mergedGroups(t, out)) != 0 {
		t.Fatal(code, out)
	}
}

func TestMergedVolumeKeepsGroupsApartAndInOrder(t *testing.T) {
	out, _, code := mergedRun(t, `{"keywords":[
{"keyword":"a","search_volume":100,"keyword_difficulty":10,"cpc":1},
{"keyword":"b","search_volume":100,"keyword_difficulty":10,"cpc":2},
{"keyword":"c","search_volume":300,"keyword_difficulty":10,"cpc":1},
{"keyword":"d","search_volume":300,"keyword_difficulty":10,"cpc":1},
{"keyword":"e","search_volume":300,"keyword_difficulty":10,"cpc":1},
{"keyword":"f","search_volume":100,"keyword_difficulty":10,"cpc":1}]}`)
	groups := mergedGroups(t, out)
	if code != 1 || len(groups) != 2 {
		t.Fatal(code, out)
	}
	// a, f share 100/10/1; c, d, e share 300/10/1; b stands alone. Groups come in the order their first word appears.
	if strings.Join(groups[0].Keywords, ",") != "a,f" || strings.Join(groups[1].Keywords, ",") != "c,d,e" {
		t.Fatalf("%+v", groups)
	}
}

func TestMergedVolumeReadsABareArrayOfRows(t *testing.T) {
	out, _, code := mergedRun(t, `[
{"keyword":"toefl score","search_volume":2400,"keyword_difficulty":29,"cpc":0.44},
{"keyword":"toefl scoring","search_volume":2400,"keyword_difficulty":29,"cpc":0.44}]`)
	groups := mergedGroups(t, out)
	if code != 1 || len(groups) != 1 || strings.Join(groups[0].Keywords, ",") != "toefl score,toefl scoring" {
		t.Fatal(code, out)
	}
}

func TestMergedVolumeTreatsMissingFieldsAsEmpty(t *testing.T) {
	out, _, code := mergedRun(t, `{"keywords":[{"keyword":"a"},{"keyword":"b"},{"search_volume":5,"keyword_difficulty":1,"cpc":1},{"search_volume":5,"keyword_difficulty":1,"cpc":1}]}`)
	if code != 0 || len(mergedGroups(t, out)) != 0 {
		t.Fatal(code, out)
	}
}

func TestMergedVolumeExitsTwoWhenItCannotReadTheInput(t *testing.T) {
	for name, body := range map[string]string{
		"not json":              "toefl score 2400",
		"object without rows":   `{"meta":{}}`,
		"keywords not an array": `{"keywords":"toefl"}`,
		"a bare number":         `5`,
	} {
		out, errs, code := mergedRun(t, body)
		if code != 2 || out != "" || !strings.Contains(errs, "读不懂") {
			t.Errorf("%s: %d stdout=%q stderr=%q", name, code, out, errs)
		}
	}
	if _, errs, code := (seoRun{}).do("merged-volume", filepath.Join(t.TempDir(), "nope.json")); code != 2 || !strings.Contains(errs, "读不") {
		t.Errorf("a missing file exits 2: %d %q", code, errs)
	}
	if _, _, code := (seoRun{}).do("merged-volume"); code != 2 {
		t.Errorf("no file exits 2: %d", code)
	}
}
