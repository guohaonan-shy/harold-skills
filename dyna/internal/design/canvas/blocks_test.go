package canvas

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

func longPNGDataURL(byteCount int) (string, []byte) {
	raw := bytes.Repeat([]byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}, (byteCount+7)/8)[:byteCount]
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw), raw
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func threeBlockCanvas(t *testing.T) (html string, dataURL string, rawBytes []byte) {
	t.Helper()
	dataURL, rawBytes = longPNGDataURL(320)
	html = `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<title>Test Canvas</title>
<script src="canvas.js"></script>
</head>
<body>
<!-- Example <template id="comment-only"> should be ignored -->
<template id="home--mobile" data-name="首页 · 手机 390 · 默认" data-page="home" data-device="mobile" data-state="home-default" data-w="390" data-h="844" data-flow-to="detail--mobile:点击卡片">
  <main><h1>Home Screen</h1></main>
</template>
<template id="detail--mobile" data-name="详情 · 手机 390 · 默认" data-page="detail" data-device="mobile" data-state="detail-default" data-w="390" data-h="844">
  <style>.bg { background: url(` + dataURL + `); }</style>
  <main><h1>Detail Screen</h1><img src="` + dataURL + `" alt="preview"></main>
</template>
<template id="empty--desktop" data-name="空态 · 桌面 1440 · 无数据" data-page="list" data-device="desktop" data-state="empty" data-w="1440">
  <main><p>No items yet</p></main>
</template>
<script>
taste.setup('home--mobile', (root) => {
  root.querySelector('h1').dataset.ready = '1';
});
</script>
</body>
</html>
`
	return html, dataURL, rawBytes
}

func TestListOutputsBlockMetadataWithoutHTML(t *testing.T) {
	dir := t.TempDir()
	html, _, _ := threeBlockCanvas(t)
	file := writeFile(t, dir, "v1.html", html)

	out, errs, code := run("list", file, "--json")
	if code != 0 {
		t.Fatalf("code=%d errs=%s out=%s", code, errs, out)
	}
	var got struct {
		File   string `json:"file"`
		Blocks []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			Page         string `json:"page"`
			Device       string `json:"device"`
			State        string `json:"state"`
			W            string `json:"w"`
			H            string `json:"h"`
			FlowTo       string `json:"flowTo"`
			StartLine    int    `json:"startLine"`
			EndLine      int    `json:"endLine"`
			Bytes        int    `json:"bytes"`
			InlineAssets int    `json:"inlineAssets"`
			HasSetup     bool   `json:"hasSetup"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if len(got.Blocks) != 3 {
		t.Fatalf("want 3 blocks, got %d: %+v", len(got.Blocks), got.Blocks)
	}
	b0, b1, b2 := got.Blocks[0], got.Blocks[1], got.Blocks[2]
	if b0.ID != "home--mobile" || b0.Name != "首页 · 手机 390 · 默认" || b0.Page != "home" || b0.Device != "mobile" || b0.State != "home-default" || b0.W != "390" || b0.H != "844" || b0.FlowTo != "detail--mobile:点击卡片" || !b0.HasSetup || b0.InlineAssets != 0 {
		t.Errorf("b0 unexpected: %+v", b0)
	}
	if b0.StartLine <= 0 || b0.EndLine < b0.StartLine || b0.Bytes <= 0 {
		t.Errorf("b0 lines/bytes invalid: %+v", b0)
	}
	if b1.ID != "detail--mobile" || b1.InlineAssets != 2 || b1.HasSetup {
		t.Errorf("b1 unexpected: %+v", b1)
	}
	if b2.ID != "empty--desktop" || b2.H != "" || b2.FlowTo != "" || b2.HasSetup {
		t.Errorf("b2 unexpected: %+v", b2)
	}
	if strings.Contains(out, "Home Screen") || strings.Contains(out, "Detail Screen") || strings.Contains(out, "data:image/png") {
		t.Errorf("list json leaked block html: %s", out)
	}

	textOut, errs, code := run("list", file)
	if code != 0 {
		t.Fatalf("text list code=%d errs=%s", code, errs)
	}
	for _, want := range []string{"home--mobile", "detail--mobile", "empty--desktop", "setup", "detail--mobile:点击卡片"} {
		if !strings.Contains(textOut, want) {
			t.Errorf("text list missing %q:\n%s", want, textOut)
		}
	}
	if strings.Contains(textOut, "Home Screen") || strings.Contains(textOut, "Detail Screen") || strings.Contains(textOut, "<main>") {
		t.Errorf("text list leaked block html:\n%s", textOut)
	}
}

func TestListRejectsOldCanvasAndMissingFile(t *testing.T) {
	dir := t.TempDir()
	old := writeFile(t, dir, "old.html", `<!doctype html><html><body><p>old ?state= canvas</p></body></html>`)
	if _, errs, code := run("list", old); code != 1 || !strings.Contains(errs, "canvas.js") {
		t.Fatalf("want exit 1 mentioning canvas.js, got code=%d errs=%q", code, errs)
	}
	if _, errs, code := run("list", filepath.Join(dir, "nope.html")); code != 1 || errs == "" {
		t.Fatalf("want exit 1 for missing file, got code=%d errs=%q", code, errs)
	}
	if _, errs, code := run("list"); code != 1 || errs == "" {
		t.Fatalf("want exit 1 for missing args, got code=%d errs=%q", code, errs)
	}
}

func expectedHandle(mime string, decoded []byte) string {
	sum := sha256.Sum256(decoded)
	return fmt.Sprintf("asset:%s;sha256=%s;bytes=%d", mime, hex.EncodeToString(sum[:])[:24], len(decoded))
}

func TestReadFoldsLongDataURLsAndSupportsRawHeadAndSetupNote(t *testing.T) {
	dir := t.TempDir()
	html, dataURL, rawBytes := threeBlockCanvas(t)
	shortURL := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`))
	singleLongURL, singleRaw := longPNGDataURL(240) // base64 is 320 chars + prefix > 256
	html = strings.Replace(html, `alt="preview">`, `alt="preview"><img src='`+singleLongURL+`' alt="single"><img src="`+shortURL+`" alt="short">`, 1)
	file := writeFile(t, dir, "v1.html", html)

	wantHandle := expectedHandle("image/png", rawBytes)
	wantSingleHandle := expectedHandle("image/png", singleRaw)

	out, errs, code := run("read", file, "--block", "detail--mobile")
	if code != 0 {
		t.Fatalf("code=%d errs=%s", code, errs)
	}
	if !strings.Contains(out, `<template id="detail--mobile"`) || !strings.Contains(out, `</template>`) {
		t.Fatalf("read missing target template:\n%s", out)
	}
	if strings.Contains(out, "home--mobile") || strings.Contains(out, "empty--desktop") || strings.Contains(out, "Home Screen") {
		t.Fatalf("read leaked other blocks:\n%s", out)
	}
	if strings.Contains(out, dataURL) || strings.Contains(out, singleLongURL) {
		t.Fatalf("long data URLs were not folded:\n%s", out)
	}
	if !strings.Contains(out, "url("+wantHandle+")") || !strings.Contains(out, `src="`+wantHandle+`"`) || !strings.Contains(out, `src='`+wantSingleHandle+`'`) {
		t.Fatalf("missing expected folded handles (%s, %s):\n%s", wantHandle, wantSingleHandle, out)
	}
	if !strings.Contains(out, shortURL) {
		t.Fatalf("short data URL (<=256 chars) should not be folded:\n%s", out)
	}

	rawOut, errs, code := run("read", file, "--block", "detail--mobile", "--raw")
	if code != 0 {
		t.Fatalf("raw code=%d errs=%s", code, errs)
	}
	if !strings.Contains(rawOut, dataURL) || !strings.Contains(rawOut, singleLongURL) {
		t.Fatalf("raw output folded data URLs:\n%s", rawOut)
	}
	if strings.Contains(rawOut, "asset:image/png;") {
		t.Fatalf("raw output unexpectedly contains asset handle:\n%s", rawOut)
	}

	setupOut, errs, code := run("read", file, "--block", "home--mobile", "--with-head")
	if code != 0 {
		t.Fatalf("setup read code=%d errs=%s", code, errs)
	}
	if !strings.Contains(setupOut, "<head>") || !strings.Contains(setupOut, "Test Canvas") {
		t.Errorf("--with-head missing head summary:\n%s", setupOut)
	}
	tplEnd := strings.Index(setupOut, "</template>")
	if tplEnd < 0 {
		t.Fatalf("missing </template>:\n%s", setupOut)
	}
	tplPart := setupOut[:tplEnd+len("</template>")]
	tailPart := setupOut[tplEnd+len("</template>"):]
	if strings.Contains(tplPart, "taste.setup") || strings.Contains(tplPart, "dataset.ready") {
		t.Errorf("external setup script mixed into <template>:\n%s", tplPart)
	}
	if !strings.Contains(tailPart, "taste.setup('home--mobile'") || !strings.Contains(tailPart, "21-23") {
		t.Errorf("missing setup line range note after </template> (want lines 21-23):\n%s", tailPart)
	}

	jsonOut, errs, code := run("read", file, "--block", "home--mobile", "--with-head", "--json")
	if code != 0 {
		t.Fatalf("json read code=%d errs=%s", code, errs)
	}
	var got struct {
		File        string `json:"file"`
		Block       string `json:"block"`
		Head        string `json:"head"`
		HTML        string `json:"html"`
		Raw         bool   `json:"raw"`
		HasSetup    bool   `json:"hasSetup"`
		SetupRanges []struct {
			StartLine int `json:"startLine"`
			EndLine   int `json:"endLine"`
		} `json:"setupRanges"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, jsonOut)
	}
	if got.Block != "home--mobile" || !got.HasSetup || got.Raw || len(got.SetupRanges) != 1 || got.SetupRanges[0].StartLine != 21 || got.SetupRanges[0].EndLine != 23 {
		t.Errorf("unexpected read json: %+v", got)
	}
	if !strings.Contains(got.Head, "Test Canvas") || strings.Contains(got.HTML, "taste.setup") {
		t.Errorf("unexpected head/html in read json: %+v", got)
	}
}

func TestReadRejectsMissingBlockOrFlagOrOldCanvas(t *testing.T) {
	dir := t.TempDir()
	html, _, _ := threeBlockCanvas(t)
	file := writeFile(t, dir, "v1.html", html)
	old := writeFile(t, dir, "old.html", `<!doctype html><html><body><p>old</p></body></html>`)

	if _, errs, code := run("read", file, "--block", "nope"); code != 1 || errs == "" {
		t.Fatalf("missing block: code=%d errs=%q", code, errs)
	}
	if _, errs, code := run("read", file); code != 1 || errs == "" {
		t.Fatalf("missing --block flag: code=%d errs=%q", code, errs)
	}
	if _, errs, code := run("read", old, "--block", "x"); code != 1 || !strings.Contains(errs, "canvas.js") {
		t.Fatalf("old canvas: code=%d errs=%q", code, errs)
	}
}

func runWithInput(stdin string, args ...string) (out, errs string, code int) {
	c := Command()
	var o, e bytes.Buffer
	c.SetIn(strings.NewReader(stdin))
	c.SetArgs(args)
	c.SetOut(&o)
	c.SetErr(&e)
	if err := c.Execute(); err != nil {
		var ex *nexterr.Exit
		if errors.As(err, &ex) {
			return o.String(), ex.Msg, ex.Code
		}
		return o.String(), err.Error(), 1
	}
	return o.String(), e.String(), 0
}

func TestWriteIncrementalFlowRestoresAssetsAndPreservesUntouchedBytes(t *testing.T) {
	dir := t.TempDir()
	html, dataURL, _ := threeBlockCanvas(t)
	v1 := writeFile(t, dir, "v1.html", html)
	v2 := filepath.Join(dir, "v2.html")

	if _, errs, code := run("list", v1, "--json"); code != 0 {
		t.Fatalf("list failed: code=%d errs=%s", code, errs)
	}
	readOut, errs, code := run("read", v1, "--block", "detail--mobile")
	if code != 0 {
		t.Fatalf("read failed: code=%d errs=%s", code, errs)
	}
	if strings.Contains(readOut, dataURL) {
		t.Fatalf("expected folded asset handle in read output")
	}
	edited := strings.Replace(readOut, "Detail Screen", "Updated Detail Screen", 1)
	if _, errs, code := runWithInput(edited, "write", v1, "--block", "detail--mobile", "--from", "-", "--out", v2); code != 0 {
		t.Fatalf("write failed: code=%d errs=%s", code, errs)
	}

	v1After, err := os.ReadFile(v1)
	if err != nil {
		t.Fatal(err)
	}
	if string(v1After) != html {
		t.Fatalf("source v1.html was modified when --out was passed")
	}
	v2Raw, err := os.ReadFile(v2)
	if err != nil {
		t.Fatal(err)
	}
	v2HTML := string(v2Raw)
	if !strings.Contains(v2HTML, "Updated Detail Screen") {
		t.Fatalf("target block was not updated in v2.html:\n%s", v2HTML)
	}
	if strings.Contains(v2HTML, "asset:image/png;") {
		t.Fatalf("folded handle was not restored in v2.html:\n%s", v2HTML)
	}
	if strings.Count(v2HTML, dataURL) != 2 {
		t.Fatalf("expected both data URLs restored verbatim (got %d)", strings.Count(v2HTML, dataURL))
	}
	v1Prefix := html[:strings.Index(html, `<template id="detail--mobile"`)]
	v2Prefix := v2HTML[:strings.Index(v2HTML, `<template id="detail--mobile"`)]
	if v1Prefix != v2Prefix {
		t.Fatalf("bytes before target block changed:\n--- v1 ---\n%q\n--- v2 ---\n%q", v1Prefix, v2Prefix)
	}
	v1Suffix := html[strings.Index(html, `<template id="empty--desktop"`):]
	v2Suffix := v2HTML[strings.Index(v2HTML, `<template id="empty--desktop"`):]
	if v1Suffix != v2Suffix {
		t.Fatalf("bytes after target block changed:\n--- v1 ---\n%q\n--- v2 ---\n%q", v1Suffix, v2Suffix)
	}
}

func TestWriteSupportsAppendDeleteAndInPlaceReplace(t *testing.T) {
	dir := t.TempDir()
	html, _, _ := threeBlockCanvas(t)
	file := writeFile(t, dir, "v1.html", html)

	newBlock := `<template id="settings--mobile" data-name="设置 · 手机 390 · 默认" data-page="settings" data-device="mobile" data-state="settings-default" data-w="390" data-h="844"><main><p>Settings</p></main></template>`
	frag := writeFile(t, dir, "settings.html", newBlock)
	if _, errs, code := run("write", file, "--block", "settings--mobile", "--from", frag, "--append"); code != 0 {
		t.Fatalf("append failed: code=%d errs=%s", code, errs)
	}
	afterAppend, _ := os.ReadFile(file)
	sAppend := string(afterAppend)
	if !strings.Contains(sAppend, newBlock) {
		t.Fatalf("appended block missing:\n%s", sAppend)
	}
	if strings.Index(sAppend, `id="settings--mobile"`) > strings.Index(sAppend, "</body>") {
		t.Fatalf("appended block must sit before </body>")
	}
	if _, errs, code := run("write", file, "--block", "settings--mobile", "--from", frag, "--append"); code != 1 || errs == "" {
		t.Fatalf("duplicate append should exit 1, got code=%d errs=%q", code, errs)
	}

	if _, errs, code := run("write", file, "--block", "settings--mobile", "--delete"); code != 0 {
		t.Fatalf("delete failed: code=%d errs=%s", code, errs)
	}
	afterDel, _ := os.ReadFile(file)
	if strings.Contains(string(afterDel), `id="settings--mobile"`) {
		t.Fatalf("deleted block still present:\n%s", string(afterDel))
	}
	if !strings.Contains(string(afterDel), `id="home--mobile"`) || !strings.Contains(string(afterDel), `id="empty--desktop"`) {
		t.Fatalf("other blocks lost on delete")
	}
	if _, errs, code := run("write", file, "--block", "missing", "--delete"); code != 1 || errs == "" {
		t.Fatalf("delete missing should exit 1, got code=%d errs=%q", code, errs)
	}

	readHome, errs, code := run("read", file, "--block", "home--mobile")
	if code != 0 {
		t.Fatalf("read home failed: %s", errs)
	}
	updatedHome := strings.Replace(readHome, "Home Screen", "Home Screen v2", 1)
	if _, errs, code := runWithInput(updatedHome, "write", file, "--block", "home--mobile", "--from", "-"); code != 0 {
		t.Fatalf("in-place replace failed: code=%d errs=%s", code, errs)
	}
	afterReplace, _ := os.ReadFile(file)
	if !strings.Contains(string(afterReplace), "Home Screen v2") || strings.Count(string(afterReplace), "taste.setup('home--mobile'") != 1 {
		t.Fatalf("unexpected content after in-place replace:\n%s", string(afterReplace))
	}
}

func TestWriteRejectsUnknownHandleAndBadFragments(t *testing.T) {
	dir := t.TempDir()
	html, _, _ := threeBlockCanvas(t)
	file := writeFile(t, dir, "v1.html", html)
	outPath := filepath.Join(dir, "v2.html")

	badHandle := `<template id="empty--desktop" data-name="空态 · 桌面 1440 · 无数据" data-page="list" data-device="desktop" data-state="empty" data-w="1440"><img src="asset:image/png;sha256=000000000000000000000000;bytes=999" alt="bad"></template>`
	if _, errs, code := runWithInput(badHandle, "write", file, "--block", "empty--desktop", "--from", "-", "--out", outPath); code != 1 || !strings.Contains(errs, "asset:image/png") {
		t.Fatalf("unknown handle should exit 1, got code=%d errs=%q", code, errs)
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("output file should not be written when handle is unknown")
	}

	cases := map[string]string{
		"zero templates":    `<div>no template</div>`,
		"two templates":     `<template id="empty--desktop"><p>1</p></template><template id="other"><p>2</p></template>`,
		"missing id":        `<template data-name="x"><p>1</p></template>`,
		"mismatched id":     `<template id="wrong--id"><p>1</p></template>`,
		"commented id only": `<!-- <template id="empty--desktop"></template> -->`,
	}
	for name, frag := range cases {
		t.Run(name, func(t *testing.T) {
			if _, errs, code := runWithInput(frag, "write", file, "--block", "empty--desktop", "--from", "-", "--out", outPath); code != 1 || errs == "" {
				t.Fatalf("%s: want exit 1, got code=%d errs=%q", name, code, errs)
			}
		})
	}
}

func TestWriteRunsStaticLintUnlessNoLint(t *testing.T) {
	dir := t.TempDir()
	html, _, _ := threeBlockCanvas(t)
	file := writeFile(t, dir, "v1.html", html)
	outBad := filepath.Join(dir, "bad.html")
	outSkipped := filepath.Join(dir, "skipped.html")
	outJSON := filepath.Join(dir, "bad-json.html")

	badBlock := `<template id="empty--desktop" data-name="空态 · 桌面 1440 · 无数据" data-page="list" data-device="desktop" data-state="empty" data-w="1440"><style>.wrap{height:100vh}</style><main><p>Bad</p></main></template>`

	out, errs, code := runWithInput(badBlock, "write", file, "--block", "empty--desktop", "--from", "-", "--out", outBad)
	if code != 2 {
		t.Fatalf("want exit 2 for P0 lint finding, got code=%d out=%s errs=%s", code, out, errs)
	}
	if !strings.Contains(out, "canvas-viewport-unit") {
		t.Fatalf("expected lint report mentioning canvas-viewport-unit, got:\n%s", out)
	}
	if _, err := os.Stat(outBad); err != nil {
		t.Fatalf("file should still be written on lint exit 2: %v", err)
	}

	if _, errs, code := runWithInput(badBlock, "write", file, "--block", "empty--desktop", "--from", "-", "--out", outSkipped, "--no-lint"); code != 0 {
		t.Fatalf("--no-lint should exit 0, got code=%d errs=%s", code, errs)
	}

	jsonOut, _, code := runWithInput(badBlock, "write", file, "--block", "empty--desktop", "--from", "-", "--out", outJSON, "--json")
	if code != 2 {
		t.Fatalf("json lint write want exit 2, got code=%d out=%s", code, jsonOut)
	}
	var got struct {
		Action       string `json:"action"`
		LintBlocking bool   `json:"lintBlocking"`
		LintFindings []struct {
			ID string `json:"id"`
		} `json:"lintFindings"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, jsonOut)
	}
	if got.Action != "replace" || !got.LintBlocking || len(got.LintFindings) == 0 {
		t.Fatalf("unexpected write json: %+v", got)
	}
}

func TestNestedTemplateBlocksListReadWriteAndLint(t *testing.T) {
	dir := t.TempDir()
	dataURL, _ := longPNGDataURL(320)
	outer := strings.Join([]string{
		`<template id="list--desktop" data-name="列表 · 桌面 1440 · 默认" data-page="list" data-device="desktop" data-state="default" data-w="1440">`,
		`  <ul class="rows"></ul>`,
		`  <template id="row-tpl"><li><template><span class="cell">Row</span></template></li></template>`,
		`  <footer class="after-row"><img src="` + dataURL + `" alt="tail">After</footer>`,
		`</template>`,
	}, "\n")
	sibling := `<template id="empty--mobile" data-name="空态 · 手机 390 · 无数据" data-page="list" data-device="mobile" data-state="empty" data-w="390"><p>Empty</p></template>`
	html := "<!doctype html>\n<html><head><script src=\"canvas.js\"></script></head><body>\n" + outer + "\n" + sibling + "\n</body></html>\n"
	v1 := writeFile(t, dir, "v1.html", html)

	listOut, errs, code := run("list", v1, "--json")
	if code != 0 {
		t.Fatalf("list code=%d errs=%s", code, errs)
	}
	var gotList struct {
		Blocks []BlockSummary `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(listOut), &gotList); err != nil {
		t.Fatalf("invalid list json: %v\n%s", err, listOut)
	}
	if len(gotList.Blocks) != 2 {
		t.Fatalf("want 2 blocks, got %d: %+v", len(gotList.Blocks), gotList.Blocks)
	}
	b0 := gotList.Blocks[0]
	if b0.ID != "list--desktop" || b0.StartLine != 3 || b0.EndLine != 7 || b0.Bytes != len(outer) || b0.InlineAssets != 1 {
		t.Fatalf("unexpected nested block summary: %+v (want L3-L7, %dB, 1 asset)", b0, len(outer))
	}

	readOut, errs, code := run("read", v1, "--block", "list--desktop")
	if code != 0 {
		t.Fatalf("read code=%d errs=%s", code, errs)
	}
	if !strings.Contains(readOut, `<footer class="after-row">`) || !strings.Contains(readOut, "asset:image/png;") || !strings.Contains(readOut, `<template id="row-tpl">`) {
		t.Fatalf("read truncated nested block:\n%s", readOut)
	}

	v2 := filepath.Join(dir, "v2.html")
	replacement := strings.Replace(readOut, "After", "ReplacedTail", 1)
	replacement = strings.Replace(replacement, `<span class="cell">Row</span>`, `<span class="cell">NewRow</span>`, 1)
	if out, errs, code := runWithInput(replacement, "write", v1, "--block", "list--desktop", "--from", "-", "--out", v2); code != 0 {
		t.Fatalf("replace code=%d out=%s errs=%s", code, out, errs)
	}
	v2Raw, err := os.ReadFile(v2)
	if err != nil {
		t.Fatal(err)
	}
	v2HTML := string(v2Raw)
	if !strings.Contains(v2HTML, "ReplacedTail") || !strings.Contains(v2HTML, "NewRow") {
		t.Fatalf("replacement missing expected content:\n%s", v2HTML)
	}
	if strings.Contains(v2HTML, "After</footer>") || strings.Count(v2HTML, "after-row") != 1 || strings.Count(v2HTML, dataURL) != 1 {
		t.Fatalf("old outer block HTML leaked or asset not restored:\n%s", v2HTML)
	}
	if !strings.Contains(v2HTML, sibling) {
		t.Fatalf("sibling block changed:\n%s", v2HTML)
	}

	vBad := filepath.Join(dir, "vbad.html")
	badFrag := strings.Replace(readOut, "After", `<span style="height:100vh">Bad</span>`, 1)
	out, _, code := runWithInput(badFrag, "write", v1, "--block", "list--desktop", "--from", "-", "--out", vBad)
	if code != 2 || !strings.Contains(out, "canvas-viewport-unit") {
		t.Fatalf("want exit 2 with canvas-viewport-unit after inner template, got code=%d out=%s", code, out)
	}

	vDel := filepath.Join(dir, "vdel.html")
	if out, errs, code := run("write", v1, "--block", "list--desktop", "--delete", "--out", vDel); code != 0 {
		t.Fatalf("delete code=%d out=%s errs=%s", code, out, errs)
	}
	delRaw, _ := os.ReadFile(vDel)
	wantDel := "<!doctype html>\n<html><head><script src=\"canvas.js\"></script></head><body>\n\n" + sibling + "\n</body></html>\n"
	if string(delRaw) != wantDel {
		t.Fatalf("delete leftover mismatch:\nwant: %q\ngot:  %q", wantDel, string(delRaw))
	}

	badFrags := map[string]string{
		"unclosed outer with closed inner": `<template id="list--desktop"><template id="row-tpl"><li>x</li></template>`,
		"trailing unclosed template":       `<template id="list--desktop"><p>ok</p></template><template id="extra">`,
		"leading stray close":              `</template><template id="list--desktop"><p>ok</p></template>`,
		"trailing stray close":             `<template id="list--desktop"><p>ok</p></template></template>`,
	}
	for name, frag := range badFrags {
		t.Run(name, func(t *testing.T) {
			if _, errs, code := runWithInput(frag, "write", v1, "--block", "list--desktop", "--from", "-", "--out", filepath.Join(dir, "never.html")); code != 1 || errs == "" {
				t.Fatalf("%s: want exit 1, got code=%d errs=%q", name, code, errs)
			}
		})
	}
}

func TestReadRawReturnsExactBlockBytesWithoutTrailingLF(t *testing.T) {
	dir := t.TempDir()
	html, _, _ := threeBlockCanvas(t)
	file := writeFile(t, dir, "v1.html", html)

	for _, id := range []string{"home--mobile", "detail--mobile", "empty--desktop"} {
		start := strings.Index(html, `<template id="`+id+`"`)
		endRel := strings.Index(html[start:], `</template>`)
		want := html[start : start+endRel+len(`</template>`)]

		rawOut, errs, code := run("read", file, "--block", id, "--raw")
		if code != 0 {
			t.Fatalf("%s: code=%d errs=%s", id, code, errs)
		}
		if rawOut != want {
			t.Fatalf("%s: raw output mismatch:\nwant: %q\ngot:  %q", id, want, rawOut)
		}
	}
}

func TestWriteDeleteRemovesOnlyBlockByteRange(t *testing.T) {
	for name, eol := range map[string]string{"LF": "\n", "CRLF": "\r\n"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			blk := `<template id="empty--desktop" data-name="Empty" data-page="list" data-device="desktop" data-state="empty" data-w="1440"><p>x</p></template>`
			html := "<!doctype html>" + eol + "<html><head><script src=\"canvas.js\"></script></head><body>" + eol + blk + eol + "</body></html>" + eol
			src := writeFile(t, dir, "v1.html", html)
			out := filepath.Join(dir, "v2.html")

			if _, errs, code := run("write", src, "--block", "empty--desktop", "--delete", "--out", out); code != 0 {
				t.Fatalf("delete code=%d errs=%s", code, errs)
			}
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			start := strings.Index(html, blk)
			want := html[:start] + html[start+len(blk):]
			if string(got) != want {
				t.Fatalf("delete altered outside bytes:\nwant: %q\ngot:  %q", want, string(got))
			}
		})
	}
}

func TestWriteRejectsOutPointingToSameFile(t *testing.T) {
	dir := t.TempDir()
	html, _, _ := threeBlockCanvas(t)
	src := writeFile(t, dir, "alias.html", html)
	sym := filepath.Join(dir, "sym.html")
	if err := os.Symlink(src, sym); err != nil {
		t.Fatal(err)
	}
	hard := filepath.Join(dir, "hard.html")
	if err := os.Link(src, hard); err != nil {
		t.Fatal(err)
	}
	frag := `<template id="empty--desktop" data-name="空态 · 桌面 1440 · 无数据" data-page="list" data-device="desktop" data-state="empty" data-w="1440"><main><p>Changed</p></main></template>`

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	cases := []struct {
		name string
		in   string
		out  string
		del  bool
	}{
		{"same literal", "alias.html", "alias.html", false},
		{"dot-slash alias", "alias.html", "./alias.html", false},
		{"parent traversal alias", "alias.html", filepath.Join("..", filepath.Base(dir), "alias.html"), false},
		{"absolute alias", "alias.html", src, false},
		{"symlink alias", "alias.html", sym, false},
		{"hardlink alias", "alias.html", hard, false},
		{"delete dot-slash alias", "alias.html", "./alias.html", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var errs string
			var code int
			if tc.del {
				_, errs, code = run("write", tc.in, "--block", "empty--desktop", "--delete", "--out", tc.out)
			} else {
				_, errs, code = runWithInput(frag, "write", tc.in, "--block", "empty--desktop", "--from", "-", "--out", tc.out)
			}
			if code != 1 || errs == "" {
				t.Fatalf("%s: want exit 1 refusing overwrite, got code=%d errs=%q", tc.name, code, errs)
			}
			after, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != html {
				t.Fatalf("%s: source file was modified", tc.name)
			}
		})
	}
}

func TestDataURLHandleUnescapesPercentEncodedBase64(t *testing.T) {
	raw := make([]byte, 319)
	for i := range raw {
		raw[i] = byte((i*37 + 251) % 256)
	}
	b64 := base64.StdEncoding.EncodeToString(raw)
	if !strings.Contains(b64, "=") || !strings.Contains(b64, "+") || !strings.Contains(b64, "/") {
		t.Fatalf("fixture base64 missing =, +, or /: %s", b64)
	}
	unescapedURL := "data:image/png;base64," + b64
	escapedB64 := strings.NewReplacer("=", "%3D", "+", "%2B", "/", "%2F").Replace(b64)
	escapedURL := "data:image/png;base64," + escapedB64

	wantHandle := expectedHandle("image/png", raw)
	if got := dataURLToHandle(unescapedURL); got != wantHandle {
		t.Fatalf("unescaped handle=%s want=%s", got, wantHandle)
	}
	if got := dataURLToHandle(escapedURL); got != wantHandle {
		t.Fatalf("escaped handle=%s want=%s", got, wantHandle)
	}

	dir := t.TempDir()
	html := `<!doctype html><html><head><script src="canvas.js"></script></head><body>` + "\n" +
		`<template id="img--mobile" data-name="Img" data-page="img" data-device="mobile" data-state="default" data-w="390"><img src="` + escapedURL + `" alt="x"><p>Old</p></template>` + "\n" +
		`</body></html>` + "\n"
	v1 := writeFile(t, dir, "v1.html", html)
	v2 := filepath.Join(dir, "v2.html")

	readOut, errs, code := run("read", v1, "--block", "img--mobile")
	if code != 0 {
		t.Fatalf("read code=%d errs=%s", code, errs)
	}
	if !strings.Contains(readOut, `src="`+wantHandle+`"`) {
		t.Fatalf("read did not fold percent-escaped base64 to %s:\n%s", wantHandle, readOut)
	}
	edited := strings.Replace(readOut, "Old", "New", 1)
	if _, errs, code := runWithInput(edited, "write", v1, "--block", "img--mobile", "--from", "-", "--out", v2); code != 0 {
		t.Fatalf("write code=%d errs=%s", code, errs)
	}
	v2Bytes, err := os.ReadFile(v2)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(v2Bytes), `src="`+escapedURL+`"`) {
		t.Fatalf("write did not restore original percent-escaped URL verbatim:\n%s", string(v2Bytes))
	}
}

func TestInlineAssetThresholdUsesRuneCount(t *testing.T) {
	prefix := "data:image/svg+xml;utf8,"
	makeSVGDataURL := func(totalRunes int) string {
		prefixRunes := utf8.RuneCountInString(prefix)
		body := strings.Repeat("图", totalRunes-prefixRunes)
		return prefix + body
	}

	at256 := makeSVGDataURL(256)
	if utf8.RuneCountInString(at256) != 256 || len(at256) <= 256 {
		t.Fatalf("fixture at256 invalid: runes=%d bytes=%d", utf8.RuneCountInString(at256), len(at256))
	}
	at257 := makeSVGDataURL(257)
	if utf8.RuneCountInString(at257) != 257 {
		t.Fatalf("fixture at257 invalid: runes=%d", utf8.RuneCountInString(at257))
	}

	dir := t.TempDir()
	html := strings.Join([]string{
		`<!doctype html><html><head><script src="canvas.js"></script></head><body>`,
		`<template id="short--mobile" data-name="Short" data-page="p" data-device="mobile" data-state="short" data-w="390"><img src="` + at256 + `" alt="s"></template>`,
		`<template id="long--mobile" data-name="Long" data-page="p" data-device="mobile" data-state="long" data-w="390"><img src="` + at257 + `" alt="l"><p>Old</p></template>`,
		`</body></html>`,
	}, "\n") + "\n"
	v1 := writeFile(t, dir, "v1.html", html)

	listOut, errs, code := run("list", v1, "--json")
	if code != 0 {
		t.Fatalf("list code=%d errs=%s", code, errs)
	}
	var gotList struct {
		Blocks []BlockSummary `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(listOut), &gotList); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, listOut)
	}
	if len(gotList.Blocks) != 2 || gotList.Blocks[0].InlineAssets != 0 || gotList.Blocks[1].InlineAssets != 1 {
		t.Fatalf("unexpected inlineAssets counts (want 0 for 256 runes, 1 for 257 runes): %+v", gotList.Blocks)
	}

	shortOut, errs, code := run("read", v1, "--block", "short--mobile")
	if code != 0 {
		t.Fatalf("read short code=%d errs=%s", code, errs)
	}
	if !strings.Contains(shortOut, at256) || strings.Contains(shortOut, "asset:image/svg+xml;") {
		t.Fatalf("256-rune multi-byte data URL should not be folded:\n%s", shortOut)
	}
	handles := buildHandleMap(`<img src="` + at256 + `">`)
	if len(handles) != 0 {
		t.Fatalf("256-rune multi-byte data URL should not enter handle map: %+v", handles)
	}

	longOut, errs, code := run("read", v1, "--block", "long--mobile")
	if code != 0 {
		t.Fatalf("read long code=%d errs=%s", code, errs)
	}
	wantHandle := dataURLToHandle(at257)
	if !strings.Contains(longOut, wantHandle) || strings.Contains(longOut, at257) {
		t.Fatalf("257-rune multi-byte data URL should be folded to %s:\n%s", wantHandle, longOut)
	}

	v2 := filepath.Join(dir, "v2.html")
	edited := strings.Replace(longOut, "Old", "New", 1)
	if _, errs, code := runWithInput(edited, "write", v1, "--block", "long--mobile", "--from", "-", "--out", v2); code != 0 {
		t.Fatalf("write long code=%d errs=%s", code, errs)
	}
	v2Bytes, err := os.ReadFile(v2)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(v2Bytes), at257) {
		t.Fatalf("write did not restore 257-rune data URL verbatim:\n%s", string(v2Bytes))
	}
}

func TestWritePrefersTargetBlockEncodingOverOtherBlocks(t *testing.T) {
	raw := make([]byte, 319)
	for i := range raw {
		raw[i] = byte((i*37 + 251) % 256)
	}
	b64 := base64.StdEncoding.EncodeToString(raw)
	if !strings.Contains(b64, "=") || !strings.Contains(b64, "+") || !strings.Contains(b64, "/") {
		t.Fatalf("fixture base64 missing =, +, or /: %s", b64)
	}
	unescapedURL := "data:image/png;base64," + b64
	escapedURL := "data:image/png;base64," + strings.NewReplacer("=", "%3D", "+", "%2B", "/", "%2F").Replace(b64)
	wantHandle := dataURLToHandle(escapedURL)
	if got := dataURLToHandle(unescapedURL); got != wantHandle {
		t.Fatalf("handles differ: escaped=%s unescaped=%s", wantHandle, got)
	}

	alphaTpl := `<template id="alpha--mobile" data-name="Alpha" data-page="p" data-device="mobile" data-state="alpha" data-w="390"><img src="` + escapedURL + `" alt="a"><p>Alpha</p></template>`
	betaTpl := `<template id="beta--mobile" data-name="Beta" data-page="p" data-device="mobile" data-state="beta" data-w="390"><img src="` + unescapedURL + `" alt="b"><p>Beta</p></template>`
	gammaTpl := `<template id="gamma--mobile" data-name="Gamma" data-page="p" data-device="mobile" data-state="gamma" data-w="390"><p>Gamma</p></template>`
	html := "<!doctype html><html><head><script src=\"canvas.js\"></script></head><body>\n" +
		alphaTpl + "\n" + betaTpl + "\n" + gammaTpl + "\n</body></html>\n"

	dir := t.TempDir()
	v1 := writeFile(t, dir, "v1.html", html)

	readAlpha, errs, code := run("read", v1, "--block", "alpha--mobile")
	if code != 0 {
		t.Fatalf("read alpha code=%d errs=%s", code, errs)
	}
	if !strings.Contains(readAlpha, wantHandle) {
		t.Fatalf("read alpha missing handle %s:\n%s", wantHandle, readAlpha)
	}
	v2Alpha := filepath.Join(dir, "v2-alpha.html")
	editedAlpha := strings.Replace(readAlpha, "Alpha</p>", "Alpha v2</p>", 1)
	if out, errs, code := runWithInput(editedAlpha, "write", v1, "--block", "alpha--mobile", "--from", "-", "--out", v2Alpha); code != 0 {
		t.Fatalf("write alpha code=%d out=%s errs=%s", code, out, errs)
	}
	gotAlpha, err := os.ReadFile(v2Alpha)
	if err != nil {
		t.Fatal(err)
	}
	wantAlphaTpl := strings.Replace(alphaTpl, "Alpha</p>", "Alpha v2</p>", 1)
	if !strings.Contains(string(gotAlpha), wantAlphaTpl) {
		t.Fatalf("alpha block did not preserve escaped URL verbatim (len=%d vs unescaped len=%d)", len(escapedURL), len(unescapedURL))
	}
	if !strings.Contains(string(gotAlpha), betaTpl) {
		t.Fatalf("beta block changed when writing alpha")
	}

	readBeta, errs, code := run("read", v1, "--block", "beta--mobile")
	if code != 0 {
		t.Fatalf("read beta code=%d errs=%s", code, errs)
	}
	v2Beta := filepath.Join(dir, "v2-beta.html")
	editedBeta := strings.Replace(readBeta, "Beta</p>", "Beta v2</p>", 1)
	if out, errs, code := runWithInput(editedBeta, "write", v1, "--block", "beta--mobile", "--from", "-", "--out", v2Beta); code != 0 {
		t.Fatalf("write beta code=%d out=%s errs=%s", code, out, errs)
	}
	gotBeta, err := os.ReadFile(v2Beta)
	if err != nil {
		t.Fatal(err)
	}
	wantBetaTpl := strings.Replace(betaTpl, "Beta</p>", "Beta v2</p>", 1)
	if !strings.Contains(string(gotBeta), wantBetaTpl) {
		t.Fatalf("beta block did not preserve unescaped URL verbatim")
	}
	if !strings.Contains(string(gotBeta), alphaTpl) {
		t.Fatalf("alpha block changed when writing beta")
	}

	v2Gamma := filepath.Join(dir, "v2-gamma.html")
	gammaWithReuse := `<template id="gamma--mobile" data-name="Gamma" data-page="p" data-device="mobile" data-state="gamma" data-w="390"><img src="` + wantHandle + `" alt="g"><p>Gamma v2</p></template>`
	if out, errs, code := runWithInput(gammaWithReuse, "write", v1, "--block", "gamma--mobile", "--from", "-", "--out", v2Gamma); code != 0 {
		t.Fatalf("write gamma code=%d out=%s errs=%s", code, out, errs)
	}
	gotGamma, err := os.ReadFile(v2Gamma)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotGamma), `alt="g"`) || strings.Contains(string(gotGamma), wantHandle) {
		t.Fatalf("cross-block handle reuse failed in gamma")
	}
	if !strings.Contains(string(gotGamma), `src="`+escapedURL+`" alt="g"`) {
		t.Fatalf("gamma fallback should pick first-seen URL encoding from page")
	}
}
