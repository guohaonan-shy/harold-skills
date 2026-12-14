package ui

import (
	"encoding/json"
	"strings"
	"testing"
)

// Which block of a new canvas a cell compares against, and where each side is opened; on plain data, no browser.

var loginBlocks = []Block{
	{ID: "login--mobile", State: "login", W: "390"},
	{ID: "login--desktop", State: "login", W: "1440"},
	{ID: "login--mobile-dark", State: "login-dark", W: "390"},
}

func loginCell(name, state string, width float64, block string) Cell {
	return Cell{Name: name, Viewport: Viewport{Width: width, Height: 844}, State: state, Block: block}
}

func TestACellOfANewCanvasIsOpenedAloneAtItsBlockAndTheImplementationWithItsState(t *testing.T) {
	canvas := canvasPage{New: true, Blocks: loginBlocks}
	for _, c := range []struct {
		cell Cell
		want string
	}{
		{loginCell("m", "login", 390, ""), "file:///c/v2.html?solo=login--mobile"},
		{loginCell("d", "login", 1440, ""), "file:///c/v2.html?solo=login--desktop"},
		{loginCell("dark", "login", 390, "login--mobile-dark"), "file:///c/v2.html?solo=login--mobile-dark"},
	} {
		if got, err := canvas.address("file:///c/v2.html", c.cell); err != nil || got != c.want {
			t.Errorf("%s: %s %v, want %s", c.cell.Name, got, err, c.want)
		}
	}
	// an old canvas, or an implementation, takes the state as before; a cell's block means nothing to it
	if got, _ := (canvasPage{}).address("http://localhost:5173/__design/login", loginCell("m", "login", 390, "login--mobile")); got != "http://localhost:5173/__design/login?state=login" {
		t.Fatal(got)
	}
}

func TestABlockThatCannotBeFoundIsAnErrorThatSaysWhatToWrite(t *testing.T) {
	two := append([]Block{{ID: "login--mobile-zh", State: "login", W: "390"}}, loginBlocks...)
	for _, c := range []struct {
		blocks  []Block
		cell    Cell
		want    string
		noBlock bool
	}{
		{loginBlocks, loginCell("m/error", "login-error", 390, ""),
			`cell "m/error": 画布里没有状态 "login-error"、宽 390 的块；画布里有：login--mobile（状态 "login"，宽 390）、login--desktop（状态 "login"，宽 1440）、login--mobile-dark（状态 "login-dark"，宽 390）`, true},
		{loginBlocks, loginCell("tablet", "login", 768, ""), `cell "tablet": 画布里没有状态 "login"、宽 768 的块`, true},
		{two, loginCell("m", "login", 390, ""), `cell "m": 状态 "login"、宽 390 的块有 2 块：login--mobile-zh、login--mobile；在这一格写 "block": "<块 id>" 点名用哪一块`, false},
		{loginBlocks, loginCell("d", "login", 1440, "login--mobile"), `cell "d": "block" 指的块 login--mobile 宽 390，这一格的视口宽 1440`, false},
		{loginBlocks, loginCell("x", "login", 390, "nope"), `cell "x": 画布里没有块 "nope"`, true},
		{nil, loginCell("e", "login", 390, ""), "画布里一块设计稿都没有", true},
	} {
		_, err := findBlock(c.blocks, c.cell)
		if err == nil || !strings.HasPrefix(err.Error(), c.want) && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v\nwant %s", c.cell.Name, err, c.want)
			continue
		}
		if isNoBlock(err) != c.noBlock {
			t.Errorf("%s: a missing block is %v, want %v", c.cell.Name, isNoBlock(err), c.noBlock)
		}
	}
}

func TestABlockOnlyOneVersionHasIsAddedOrRemovedAndOneNeitherHasIsAnError(t *testing.T) {
	m := Matrix{Before: "file:///c/v1.html", After: "file:///c/v2.html"}
	v1 := canvasPage{New: true, Blocks: loginBlocks[:1]}
	v2 := canvasPage{New: true, Blocks: []Block{loginBlocks[0], {ID: "login-error--mobile", State: "login-error", W: "390"}}}
	b, a, kind, block, err := versionSides(v1, v2, m, loginCell("m", "login", 390, ""))
	if err != nil || kind != "" || b != "file:///c/v1.html?solo=login--mobile" || a != "file:///c/v2.html?solo=login--mobile" {
		t.Fatal(b, a, kind, err)
	}
	if _, _, kind, block, err = versionSides(v1, v2, m, loginCell("err", "login-error", 390, "")); err != nil || kind != "added" || block != "login-error--mobile" {
		t.Fatal(kind, block, err)
	}
	if _, _, kind, block, err = versionSides(v2, v1, m, loginCell("err", "login-error", 390, "")); err != nil || kind != "removed" || block != "login-error--mobile" {
		t.Fatal(kind, block, err)
	}
	if _, _, _, _, err = versionSides(v1, v2, m, loginCell("empty", "login-empty", 390, "")); err == nil || !strings.Contains(err.Error(), "两版画布都没有这一格的块") {
		t.Fatal(err)
	}
}

func TestAWholeBlockAddedReadsAsABlockInTheReport(t *testing.T) {
	r := DiffReport{Changed: []Change{
		{Cell: "mobile/error", State: "login-error", Block: "login-error--mobile", Kind: "added", Changes: []AnchorChange{}},
		{Cell: "mobile/empty", State: "login-empty", Block: "login-empty--mobile", Kind: "removed", Changes: []AnchorChange{}},
	}}
	contains(t, RenderCanvasDiff(r, false), "mobile/error · 块 login-error--mobile  新版新增的块", "mobile/empty · 块 login-empty--mobile  新版没有了这一块")
	raw, _ := json.Marshal(r.Changed[0])
	contains(t, string(raw), `"block":"login-error--mobile"`, `"anchor":""`, `"shots":null`)
}
