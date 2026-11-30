package research_test

// The `source` of a light return: where the reference pictures come from. `mobbin`, `unavailable`, or the short name of
// another real source (such as `og-image`), which has to say, step by step, the page each artifact was taken from.
// Same helpers as light_test.go.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/research"
)

// ogStep is a step taken from a real product's page.
func ogStep(over J) J {
	return lstep(merge(J{"url": "https://acme.example/pricing"}, over))
}

// ogReturn is a return whose pictures are the og:image of real product pages: two steps, each with its page.
func ogReturn(over J) J {
	path := []any{ogStep(nil), ogStep(J{"saw": "确认弹窗", "did": "点「继续练习」", "then": "回到练习页", "images": []any{"shots/acme-2.jpg"}})}
	return merge(J{"mode": "light", "source": "og-image", "items": []any{item(J{"path": path})}}, over)
}

func withStep(step J) J {
	return ogReturn(J{"items": []any{item(J{"path": []any{step}})}})
}

func TestLightASourceOtherThanMobbinIsValidWhenEveryStepNamesThePageItWasTakenFrom(t *testing.T) {
	r := research.CheckLight(parsed(t, ogReturn(nil)), lightCtx())
	if !r.Valid || len(r.Errors) != 0 || r.Items != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestLightAStepOfANonMobbinSourceWithoutAPageAddressFails(t *testing.T) {
	for _, url := range []any{undefined, "", "  "} {
		expect(t, lightErrors(t, withStep(ogStep(J{"url": url}))), "第 1 步", "取自的网页地址")
	}
}

func TestLightAPageAddressThatIsNotAWebPageFails(t *testing.T) {
	for _, bad := range []string{"acme.example/pricing", "file:///tmp/a.png", "javascript:alert(1)", "https://", "https://acme.example/a b"} {
		expect(t, lightErrors(t, withStep(ogStep(J{"url": bad}))), "第 1 步", bad)
	}
}

func TestLightAMobbinSourceMayLeaveTheAddressOutButIfWrittenItMustBeAWebPage(t *testing.T) {
	mobbin := J{"mode": "light", "source": "mobbin", "items": []any{item(nil)}}
	if e := lightErrors(t, mobbin); len(e) != 0 {
		t.Error(e)
	}
	withURL := merge(mobbin, J{"items": []any{item(J{"path": []any{lstep(J{"url": "https://mobbin.com/screens/x"})}})}})
	if e := lightErrors(t, withURL); len(e) != 0 {
		t.Error(e)
	}
	expect(t, lightErrors(t, merge(mobbin, J{"items": []any{item(J{"path": []any{lstep(J{"url": "nope"})}})}})), "第 1 步", "nope")
}

func TestLightTheOldMobbinFieldIsStillReadAndSourceAndMobbinTogetherFail(t *testing.T) {
	old := J{"mode": "light", "mobbin": "connected", "items": []any{item(nil)}}
	if e := lightErrors(t, old); len(e) != 0 {
		t.Error(e)
	}
	expect(t, lightErrors(t, merge(old, J{"source": "mobbin"})), "source", "mobbin", "同时")
	expect(t, lightErrors(t, merge(old, J{"mobbin": "og-image"})), `"connected" 或 "unavailable"`)
}

func TestLightTheSourceMustBeNamedAndBeMobbinUnavailableOrAShortName(t *testing.T) {
	expect(t, lightErrors(t, ogReturn(J{"source": undefined})), "source")
	for _, bad := range []string{"", "OG Image", "og_image", "-og", "og-", "https://acme.example"} {
		expect(t, lightErrors(t, ogReturn(J{"source": bad})), "source", "短名")
	}
	expect(t, lightErrors(t, ogReturn(J{"source": 3})), "source")
}

func TestLightMobbinNotConnectedWrittenAsSourceIsTheSameValidReturn(t *testing.T) {
	down := J{"mode": "light", "source": "unavailable", "message": research.NoReferenceLine, "reason": "search_screens 返回要先登录", "items": []any{}}
	if r := research.CheckLight(parsed(t, down), lightCtx("1", "2")); !r.Valid {
		t.Fatalf("%+v", r)
	}
	expect(t, lightErrors(t, merge(down, J{"message": "没连上"})), "这一轮没有参考图：Mobbin 没连上")
	expect(t, lightErrors(t, merge(down, J{"items": []any{item(nil)}})), "items")
}

func TestLightANonMobbinSourceChecksEveryOpinionIsCoveredAndTakesNoMessageField(t *testing.T) {
	expect(t, lightErrors(t, ogReturn(nil), lightCtx("1", "2")), "评委意见 2", "没有被覆盖")
	expect(t, lightErrors(t, ogReturn(J{"message": "x"})), "message")
}

func TestSubmitLightChecksAReturnWithANonMobbinSourceAndItsAddresses(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "shots"), 0o755)
	for _, f := range []string{"acme-1", "acme-2"} {
		os.WriteFile(filepath.Join(dir, "shots", f+".jpg"), []byte("x"), 0o644)
	}
	file := filepath.Join(dir, "research-light.json")
	b, _ := json.Marshal(ogReturn(nil))
	os.WriteFile(file, b, 0o644)
	if r := dyna("research", "submit", "--light", file, "--opinions=1"); r.code != 0 || !strings.Contains(r.stdout, "green") {
		t.Fatalf("%+v", r)
	}
	b, _ = json.Marshal(withStep(ogStep(J{"url": undefined})))
	os.WriteFile(file, b, 0o644)
	if r := dyna("research", "submit", "--light", file, "--opinions=1"); r.code != 2 || !strings.Contains(r.stdout, "取自的网页地址") {
		t.Fatalf("%+v", r)
	}
}
