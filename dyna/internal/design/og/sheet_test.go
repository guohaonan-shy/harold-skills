package og

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeTestPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseSheetItemHandlesExplicitLabelAndFilenameStem(t *testing.T) {
	cases := []struct {
		raw   string
		label string
		path  string
	}{
		{"style-a / zh=/tmp/style-a-zh.png", "style-a / zh", "/tmp/style-a-zh.png"},
		{"label=dir/a=b.png", "label", "dir/a=b.png"},
		{"dir/style-b-en.png", "style-b-en", "dir/style-b-en.png"},
		{"=leading.png", "=leading", "=leading.png"},
		{"plain", "plain", "plain"},
	}
	for _, tc := range cases {
		got := ParseSheetItem(tc.raw)
		if got.Label != tc.label || got.Path != tc.path {
			t.Errorf("ParseSheetItem(%q) = %+v, want label=%q path=%q", tc.raw, got, tc.label, tc.path)
		}
	}
}

func TestComposeSheetProducesDeterministicValidPNGWithExpectedGrid(t *testing.T) {
	d := t.TempDir()
	p1 := put(t, d, "a.png", makeTestPNG(t, 1200, 630, color.RGBA{220, 60, 60, 255}))
	p2 := put(t, d, "b.png", makeTestPNG(t, 1200, 630, color.RGBA{60, 180, 75, 255}))
	p3 := put(t, d, "c.png", makeTestPNG(t, 1200, 630, color.RGBA{60, 100, 220, 255}))

	items := []SheetItem{
		{Label: "style-a / zh", Path: p1},
		{Label: "style-a / en", Path: p2},
		{Label: "style-b / zh", Path: p3},
	}
	opts := SheetOptions{Cols: 2, Width: 400, Title: "OG Comparison"}

	res1, err := ComposeSheet(items, opts)
	if err != nil {
		t.Fatal(err)
	}
	res2, err := ComposeSheet(items, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(res1.PNG, res2.PNG) {
		t.Fatal("ComposeSheet output is not deterministic")
	}
	if res1.Count != 3 || res1.Cols != 2 || res1.Rows != 2 {
		t.Fatalf("unexpected grid counts: %+v", res1)
	}
	decoded, err := png.Decode(bytes.NewReader(res1.PNG))
	if err != nil {
		t.Fatalf("output is not valid PNG: %v", err)
	}
	if decoded.Bounds().Dx() != res1.Width || decoded.Bounds().Dy() != res1.Height {
		t.Fatalf("decoded size %dx%d != reported %dx%d", decoded.Bounds().Dx(), decoded.Bounds().Dy(), res1.Width, res1.Height)
	}
	single, err := ComposeSheet(items[:1], SheetOptions{Cols: 4, Width: 400})
	if err != nil {
		t.Fatal(err)
	}
	if single.Cols != 1 || single.Rows != 1 || single.Count != 1 {
		t.Fatalf("expected cols clamped to 1, got %+v", single)
	}
	if single.Width >= res1.Width || single.Height >= res1.Height {
		t.Fatalf("single-item sheet without title should be smaller than 3-item sheet with title: single=%dx%d multi=%dx%d",
			single.Width, single.Height, res1.Width, res1.Height)
	}
}

func TestComposeSheetHandlesMixedSizesLongLabelsAndNonASCII(t *testing.T) {
	d := t.TempDir()
	widePath := put(t, d, "wide.png", makeTestPNG(t, 400, 100, color.RGBA{255, 0, 0, 255}))
	tallPath := put(t, d, "tall.png", makeTestPNG(t, 100, 200, color.RGBA{0, 0, 255, 255}))

	res, err := ComposeSheet([]SheetItem{
		{Label: strings.Repeat("very-long-style-name-", 10), Path: widePath},
		{Label: "中文标签 / 日本語 / emoji 🎨", Path: tallPath},
	}, SheetOptions{Cols: 2, Width: 200, Title: "标题对比 " + strings.Repeat("long-title-", 12)})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(res.PNG))
	if err != nil {
		t.Fatal(err)
	}
	col0X := sheetOuterPad + sheetCardPad + 100
	thumbTopY := sheetOuterPad + sheetTitleBarH + sheetCardPad + sheetLabelBarH
	topPixel := color.RGBAModel.Convert(img.At(col0X, thumbTopY+5)).(color.RGBA)
	midPixel := color.RGBAModel.Convert(img.At(col0X, thumbTopY+200)).(color.RGBA)
	if topPixel != sheetCardBg {
		t.Fatalf("wide image was stretched into top padding: got %v, want %v", topPixel, sheetCardBg)
	}
	if midPixel != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("wide image not drawn at vertical center: got %v", midPixel)
	}
}

func TestComposeSheetDistinguishesMissingFileFromInvalidPNGAndBadOptions(t *testing.T) {
	d := t.TempDir()
	valid := put(t, d, "ok.png", makeTestPNG(t, 200, 100, color.RGBA{10, 20, 30, 255}))
	badPNG := put(t, d, "bad.png", "not a png at all")

	if _, err := ComposeSheet([]SheetItem{{Label: "missing", Path: filepath.Join(d, "none.png")}}, SheetOptions{Cols: 2, Width: 200}); err == nil || errors.Is(err, ErrInvalidPNG) {
		t.Fatalf("missing file should return non-ErrInvalidPNG error, got %v", err)
	}
	if _, err := ComposeSheet([]SheetItem{{Label: "bad", Path: badPNG}}, SheetOptions{Cols: 2, Width: 200}); !errors.Is(err, ErrInvalidPNG) {
		t.Fatalf("corrupt PNG should wrap ErrInvalidPNG, got %v", err)
	}
	if _, err := ComposeSheet(nil, SheetOptions{Cols: 2, Width: 200}); err == nil {
		t.Fatal("empty items should fail")
	}
	if _, err := ComposeSheet([]SheetItem{{Label: "ok", Path: valid}}, SheetOptions{Cols: 0, Width: 200}); err == nil {
		t.Fatal("cols=0 should fail")
	}
	for _, w := range []int{99, 2401} {
		if _, err := ComposeSheet([]SheetItem{{Label: "ok", Path: valid}}, SheetOptions{Cols: 2, Width: w}); err == nil {
			t.Fatalf("width=%d should fail", w)
		}
	}
}

func TestSheetCommandWritesPNGPrintsJSONAndIsDeterministic(t *testing.T) {
	d := t.TempDir()
	a := put(t, d, "style-a-zh.png", makeTestPNG(t, 1200, 630, color.RGBA{200, 50, 50, 255}))
	b := put(t, d, "style-a-en.png", makeTestPNG(t, 1200, 630, color.RGBA{50, 200, 50, 255}))
	c := put(t, d, "style-b-zh.png", makeTestPNG(t, 1200, 630, color.RGBA{50, 50, 200, 255}))
	e := put(t, d, "style-b-en.png", makeTestPNG(t, 1200, 630, color.RGBA{200, 200, 50, 255}))

	out1 := filepath.Join(d, "sheet1.png")
	out2 := filepath.Join(d, "sheet2.png")
	args := func(out string) []string {
		return []string{
			"sheet", out,
			"style-a / zh=" + a,
			"style-a / en=" + b,
			c,
			e,
			"--cols", "2",
			"--width", "400",
			"--title", "Styles",
		}
	}

	r1 := run(Deps{}, args(out1)...)
	if r1.code != 0 || r1.stderr != "" {
		t.Fatalf("sheet command failed: %+v", r1)
	}
	var got struct {
		PNG    string `json:"png"`
		Count  int    `json:"count"`
		Cols   int    `json:"cols"`
		Rows   int    `json:"rows"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	if err := json.Unmarshal([]byte(r1.stdout), &got); err != nil {
		t.Fatalf("invalid json stdout %q: %v", r1.stdout, err)
	}
	if !strings.HasPrefix(r1.stdout, `{"png":`) {
		t.Fatalf("expected key order starting with png: %s", r1.stdout)
	}
	if got.PNG != out1 || got.Count != 4 || got.Cols != 2 || got.Rows != 2 {
		t.Fatalf("unexpected summary: %+v", got)
	}
	raw1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(raw1))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != got.Width || decoded.Bounds().Dy() != got.Height {
		t.Fatalf("file dimensions %dx%d != json %dx%d", decoded.Bounds().Dx(), decoded.Bounds().Dy(), got.Width, got.Height)
	}

	r2 := run(Deps{}, args(out2)...)
	if r2.code != 0 {
		t.Fatalf("second sheet run failed: %+v", r2)
	}
	raw2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw1, raw2) {
		t.Fatal("two identical sheet runs produced different PNG bytes")
	}
}

func TestSheetCommandExitCodes(t *testing.T) {
	d := t.TempDir()
	valid := put(t, d, "ok.png", makeTestPNG(t, 200, 100, color.RGBA{10, 20, 30, 255}))
	corrupt := put(t, d, "corrupt.png", "not a png")
	out := filepath.Join(d, "out.png")

	exit1Cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"sheet"}},
		{"missing items", []string{"sheet", out}},
		{"cols zero", []string{"sheet", out, valid, "--cols", "0"}},
		{"cols negative", []string{"sheet", out, valid, "--cols", "-2"}},
		{"cols non-int", []string{"sheet", out, valid, "--cols", "abc"}},
		{"width too small", []string{"sheet", out, valid, "--width", "99"}},
		{"width too large", []string{"sheet", out, valid, "--width", "2401"}},
		{"missing input file", []string{"sheet", out, filepath.Join(d, "none.png")}},
		{"unwritable output", []string{"sheet", filepath.Join(d, "no-such-dir", "out.png"), valid}},
	}
	for _, tc := range exit1Cases {
		t.Run(tc.name, func(t *testing.T) {
			r := run(Deps{}, tc.args...)
			if r.code != 1 {
				t.Fatalf("expected exit 1, got %+v", r)
			}
		})
	}

	r := run(Deps{}, "sheet", out, corrupt)
	if r.code != 2 {
		t.Fatalf("expected exit 2 for invalid PNG, got %+v", r)
	}
}

func TestDeprecatedSeoOGSheetAliasOutputsPureJSONAndWarnsOnStderr(t *testing.T) {
	d := t.TempDir()
	a := put(t, d, "a.png", makeTestPNG(t, 200, 100, color.RGBA{100, 120, 140, 255}))
	out := filepath.Join(d, "sheet.png")

	want := runCmd(Command, Deps{}, "sheet", out, "card="+a, "--cols", "2", "--width", "200")
	got := runCmd(DeprecatedCommand, Deps{}, "sheet", out, "card="+a, "--cols", "2", "--width", "200")
	if got.code != 0 || got.code != want.code || got.stdout != want.stdout {
		t.Fatalf("mismatch:\nwant: %+v\ngot:  %+v", want, got)
	}
	if !strings.Contains(got.stderr, "dyna design og") {
		t.Fatalf("expected deprecation warning on stderr, got %q", got.stderr)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &parsed); err != nil {
		t.Fatalf("stdout is not pure JSON: %q (%v)", got.stdout, err)
	}
}
