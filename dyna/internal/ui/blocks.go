package ui

// A new canvas, the deterministic half: which block of it a cell is.
//
// A new canvas runs upstream's canvas.js: every design is a <template data-name> block, mounted in an open Shadow DOM,
// and `?solo=<block id>` opens one block alone at 1:1. Our three attributes say what a block is a design of:
// data-page, data-device, data-state (with data-w, the device's viewport width). A block with none of the three is not
// a design (a swatch, a note) and is never compared. The browser reads the blocks (chrome.go); which one a cell gets
// is decided here.

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/jsnum"
)

// Block is one design block of a new canvas, as its <template> writes it.
type Block struct {
	ID    string `json:"id"`
	State string `json:"state"`
	W     string `json:"w"` // data-w as written
}

// canvasPage is what opening an address found: a new canvas (with its design blocks), or not.
type canvasPage struct {
	New    bool    `json:"new"`
	Blocks []Block `json:"blocks"`
}

// noBlockError is a cell whose block the canvas does not have; in a two-version comparison one version without it is
// a block added or removed, not an error.
type noBlockError struct{ msg string }

func (e *noBlockError) Error() string { return e.msg }

func isNoBlock(err error) bool {
	var nb *noBlockError
	return errors.As(err, &nb)
}

func width(w float64) string { return jsnum.Format(w) }

func (b Block) width() (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(b.W), 64)
	return v, err == nil
}

func (b Block) fits(w float64) bool {
	v, ok := b.width()
	return ok && v == w
}

func listBlocks(blocks []Block) string {
	if len(blocks) == 0 {
		return "画布里一块设计稿都没有（带 data-page / data-device / data-state 的块）"
	}
	parts := make([]string, len(blocks))
	for i, b := range blocks {
		parts[i] = fmt.Sprintf("%s（状态 %q，宽 %s）", b.ID, b.State, b.W)
	}
	return "画布里有：" + strings.Join(parts, "、")
}

// findBlock is the block a cell compares against: the one its `block` names (whose width must still be the cell's),
// else the only one whose data-state is the cell's state and whose data-w is the cell's viewport width. The error
// names the cell and says what to write; it is a *noBlockError when the canvas has no such block.
func findBlock(blocks []Block, c Cell) (Block, error) {
	w := c.Viewport.Width
	if c.Block != "" {
		for _, b := range blocks {
			if b.ID != c.Block {
				continue
			}
			if !b.fits(w) {
				return Block{}, fmt.Errorf("cell %q: \"block\" 指的块 %s 宽 %s，这一格的视口宽 %s；改这一格的视口宽或 block", c.Name, b.ID, b.W, width(w))
			}
			return b, nil
		}
		return Block{}, &noBlockError{fmt.Sprintf("cell %q: 画布里没有块 %q；%s", c.Name, c.Block, listBlocks(blocks))}
	}
	var hits []Block
	for _, b := range blocks {
		if b.State == c.State && b.fits(w) {
			hits = append(hits, b)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return Block{}, &noBlockError{fmt.Sprintf("cell %q: 画布里没有状态 %q、宽 %s 的块；%s", c.Name, c.State, width(w), listBlocks(blocks))}
	}
	ids := make([]string, len(hits))
	for i, b := range hits {
		ids[i] = b.ID
	}
	return Block{}, fmt.Errorf("cell %q: 状态 %q、宽 %s 的块有 %d 块：%s；在这一格写 \"block\": \"<块 id>\" 点名用哪一块", c.Name, c.State, width(w), len(hits), strings.Join(ids, "、"))
}

// noAnchors is a cell whose canvas side has no anchor at all: nothing was compared, so it is an error, not a green.
func noAnchors(c Cell, side, url string) error {
	return fmt.Errorf("cell %q: %s这一侧一个锚点都没有（%s）；给块和关键元素写 data-anchor，或把这一格标 \"review\": \"human\"", c.Name, side, url)
}

// versionSides is where a cell opens the two versions of a canvas. When only one version has the cell's block, the
// block was added (only in after) or removed (only in before): kind says which, block is its id, and there is nothing
// to open. Neither version having it is an error, like any other block that cannot be found.
func versionSides(before, after canvasPage, m Matrix, c Cell) (beforeURL, afterURL, kind, block string, err error) {
	beforeURL, errB := before.address(m.Before, c)
	afterURL, errA := after.address(m.After, c)
	for _, e := range []error{errB, errA} {
		if e != nil && !isNoBlock(e) {
			return "", "", "", "", e
		}
	}
	switch {
	case errB != nil && errA != nil:
		return "", "", "", "", fmt.Errorf("两版画布都没有这一格的块：%v", errB)
	case errB != nil:
		b, _ := findBlock(after.Blocks, c)
		return "", "", "added", b.ID, nil
	case errA != nil:
		b, _ := findBlock(before.Blocks, c)
		return "", "", "removed", b.ID, nil
	}
	return beforeURL, afterURL, "", "", nil
}

// address is where a cell opens one side: a new canvas's block alone (?solo=<id>), anything else with ?state=.
func (p canvasPage) address(raw string, c Cell) (string, error) {
	if !p.New {
		return withState(raw, c.State)
	}
	b, err := findBlock(p.Blocks, c)
	if err != nil {
		return "", err
	}
	return withParam(raw, "solo", b.ID)
}
