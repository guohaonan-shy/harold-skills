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

	// Block with associated taste.setup and --with-head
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

	// 1. list
	if _, errs, code := run("list", v1, "--json"); code != 0 {
		t.Fatalf("list failed: code=%d errs=%s", code, errs)
	}
	// 2. read detail--mobile (folded handles)
	readOut, errs, code := run("read", v1, "--block", "detail--mobile")
	if code != 0 {
		t.Fatalf("read failed: code=%d errs=%s", code, errs)
	}
	if strings.Contains(readOut, dataURL) {
		t.Fatalf("expected folded asset handle in read output")
	}
	// 3. edit text and write via stdin to v2.html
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
	// Untouched head, other blocks, and setup script must remain byte-for-byte identical.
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

	// Append via fragment file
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
	// Duplicate id on append rejected
	if _, errs, code := run("write", file, "--block", "settings--mobile", "--from", frag, "--append"); code != 1 || errs == "" {
		t.Fatalf("duplicate append should exit 1, got code=%d errs=%q", code, errs)
	}

	// Delete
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
	// Delete missing block rejected
	if _, errs, code := run("write", file, "--block", "missing", "--delete"); code != 1 || errs == "" {
		t.Fatalf("delete missing should exit 1, got code=%d errs=%q", code, errs)
	}

	// In-place replace piping read output of block with setup comment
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
