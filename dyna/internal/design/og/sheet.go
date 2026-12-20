package og

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const (
	// SheetDefaultCols is the default number of columns in a contact sheet.
	SheetDefaultCols = 2
	// SheetDefaultWidth is the default thumbnail width in pixels.
	SheetDefaultWidth = 600
	// SheetMinWidth is the minimum allowed thumbnail width in pixels.
	SheetMinWidth = 100
	// SheetMaxWidth is the maximum allowed thumbnail width in pixels.
	SheetMaxWidth = 2400
)

// ErrInvalidPNG indicates that an input file could be read from disk but is not a valid PNG image.
var ErrInvalidPNG = errors.New("不是合法 PNG")

// SheetItem is one labeled PNG input for ComposeSheet.
type SheetItem struct {
	Label string
	Path  string
}

// SheetOptions controls the grid layout and dimensions of ComposeSheet.
type SheetOptions struct {
	Cols  int
	Width int
	Title string
}

// SheetResult holds the encoded PNG bytes and layout metadata produced by ComposeSheet.
type SheetResult struct {
	PNG    []byte
	Count  int
	Cols   int
	Rows   int
	Width  int
	Height int
}

// ParseSheetItem parses a CLI `<item>` argument into a SheetItem.
// If raw contains '=' with a non-empty left side, it splits at the first '=' into label and path;
// otherwise path is raw and label is the filename stem without its extension.
func ParseSheetItem(raw string) SheetItem {
	if idx := strings.IndexByte(raw, '='); idx > 0 {
		return SheetItem{
			Label: raw[:idx],
			Path:  raw[idx+1:],
		}
	}
	base := filepath.Base(raw)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	return SheetItem{
		Label: stem,
		Path:  raw,
	}
}

const (
	sheetOuterPad  = 24
	sheetCellGap   = 20
	sheetCardPad   = 12
	sheetLabelBarH = 32
	sheetTitleBarH = 44
	sheetFontScale = 2
	sheetGlyphW    = 5
	sheetGlyphH    = 7
	sheetGlyphGap  = 1
)

var (
	sheetCanvasBg   = color.RGBA{R: 244, G: 245, B: 247, A: 255}
	sheetCardBg     = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	sheetCardBorder = color.RGBA{R: 214, G: 218, B: 224, A: 255}
	sheetLabelInk   = color.RGBA{R: 31, G: 41, B: 55, A: 255}
	sheetTitleInk   = color.RGBA{R: 17, G: 24, B: 39, A: 255}
)

// ComposeSheet decodes the input PNG files, scales each proportionally to opts.Width,
// arranges them in a labeled grid with an optional top title, and encodes a deterministic PNG.
// Missing or unreadable files return an I/O error; non-PNG files return an error wrapping ErrInvalidPNG.
func ComposeSheet(items []SheetItem, opts SheetOptions) (SheetResult, error) {
	if len(items) == 0 {
		return SheetResult{}, errors.New("至少需要 1 张输入图片")
	}
	if opts.Cols <= 0 {
		return SheetResult{}, fmt.Errorf("--cols 必须为正整数，收到 %d", opts.Cols)
	}
	if opts.Width < SheetMinWidth || opts.Width > SheetMaxWidth {
		return SheetResult{}, fmt.Errorf("--width 必须在 [%d, %d] 范围内，收到 %d", SheetMinWidth, SheetMaxWidth, opts.Width)
	}

	thumbs := make([]*image.RGBA, len(items))
	for i, it := range items {
		raw, err := os.ReadFile(it.Path)
		if err != nil {
			return SheetResult{}, fmt.Errorf("读不了 %s：%w", it.Path, err)
		}
		decoded, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			return SheetResult{}, fmt.Errorf("%s %w：%v", it.Path, ErrInvalidPNG, err)
		}
		b := decoded.Bounds()
		if b.Dx() <= 0 || b.Dy() <= 0 {
			return SheetResult{}, fmt.Errorf("%s %w：尺寸为 %dx%d", it.Path, ErrInvalidPNG, b.Dx(), b.Dy())
		}
		dstH := (b.Dy()*opts.Width + b.Dx()/2) / b.Dx()
		if dstH < 1 {
			dstH = 1
		}
		thumbs[i] = resizeRGBA(decoded, opts.Width, dstH)
	}

	cols := opts.Cols
	if len(items) < cols {
		cols = len(items)
	}
	rows := (len(items) + cols - 1) / cols

	rowThumbH := make([]int, rows)
	for i, th := range thumbs {
		r := i / cols
		if h := th.Bounds().Dy(); h > rowThumbH[r] {
			rowThumbH[r] = h
		}
	}

	title := strings.TrimSpace(opts.Title)
	titleH := 0
	if title != "" {
		titleH = sheetTitleBarH
	}

	cellW := opts.Width + 2*sheetCardPad
	canvasW := 2*sheetOuterPad + cols*cellW + (cols-1)*sheetCellGap
	canvasH := 2*sheetOuterPad + titleH + (rows-1)*sheetCellGap
	for r := 0; r < rows; r++ {
		canvasH += sheetCardPad + sheetLabelBarH + rowThumbH[r] + sheetCardPad
	}

	canvas := image.NewRGBA(image.Rect(0, 0, canvasW, canvasH))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: sheetCanvasBg}, image.Point{}, draw.Src)

	if title != "" {
		textH := sheetGlyphH * sheetFontScale
		ty := sheetOuterPad + (sheetTitleBarH-textH)/2 - 4
		drawText(canvas, sheetOuterPad, ty, canvasW-2*sheetOuterPad, title, sheetFontScale, sheetTitleInk)
	}

	rowY := sheetOuterPad + titleH
	for r := 0; r < rows; r++ {
		cardH := sheetCardPad + sheetLabelBarH + rowThumbH[r] + sheetCardPad
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			if idx >= len(items) {
				break
			}
			x0 := sheetOuterPad + c*(cellW+sheetCellGap)
			y0 := rowY
			cardRect := image.Rect(x0, y0, x0+cellW, y0+cardH)
			draw.Draw(canvas, cardRect, &image.Uniform{C: sheetCardBg}, image.Point{}, draw.Src)
			drawRectBorder(canvas, cardRect, sheetCardBorder)

			textH := sheetGlyphH * sheetFontScale
			labelY := y0 + sheetCardPad + (sheetLabelBarH-textH)/2
			drawText(canvas, x0+sheetCardPad, labelY, opts.Width, items[idx].Label, sheetFontScale, sheetLabelInk)

			th := thumbs[idx]
			thumbOffsetY := (rowThumbH[r] - th.Bounds().Dy()) / 2
			dstRect := image.Rect(
				x0+sheetCardPad,
				y0+sheetCardPad+sheetLabelBarH+thumbOffsetY,
				x0+sheetCardPad+th.Bounds().Dx(),
				y0+sheetCardPad+sheetLabelBarH+thumbOffsetY+th.Bounds().Dy(),
			)
			draw.Draw(canvas, dstRect, th, image.Point{}, draw.Over)
		}
		rowY += cardH + sheetCellGap
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas); err != nil {
		return SheetResult{}, fmt.Errorf("编码 PNG 失败：%w", err)
	}
	return SheetResult{
		PNG:    buf.Bytes(),
		Count:  len(items),
		Cols:   cols,
		Rows:   rows,
		Width:  canvasW,
		Height: canvasH,
	}, nil
}

func drawRectBorder(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	for x := r.Min.X; x < r.Max.X; x++ {
		dst.SetRGBA(x, r.Min.Y, c)
		dst.SetRGBA(x, r.Max.Y-1, c)
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		dst.SetRGBA(r.Min.X, y, c)
		dst.SetRGBA(r.Max.X-1, y, c)
	}
}

func toRGBA(src image.Image) *image.RGBA {
	if rgba, ok := src.(*image.RGBA); ok && rgba.Rect.Min == (image.Point{}) {
		return rgba
	}
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

func resizeRGBA(src image.Image, dstW, dstH int) *image.RGBA {
	s := toRGBA(src)
	srcW := s.Rect.Dx()
	srcH := s.Rect.Dy()
	if srcW == dstW && srcH == dstH {
		out := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
		copy(out.Pix, s.Pix)
		return out
	}

	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	scaleX := float64(srcW) / float64(dstW)
	scaleY := float64(srcH) / float64(dstH)

	if scaleX > 1 || scaleY > 1 {
		for dy := 0; dy < dstH; dy++ {
			sy0 := float64(dy) * scaleY
			sy1 := float64(dy+1) * scaleY
			iy0 := int(math.Floor(sy0))
			iy1 := int(math.Ceil(sy1))
			if iy1 > srcH {
				iy1 = srcH
			}
			for dx := 0; dx < dstW; dx++ {
				sx0 := float64(dx) * scaleX
				sx1 := float64(dx+1) * scaleX
				ix0 := int(math.Floor(sx0))
				ix1 := int(math.Ceil(sx1))
				if ix1 > srcW {
					ix1 = srcW
				}
				var rSum, gSum, bSum, aSum, wSum float64
				for iy := iy0; iy < iy1; iy++ {
					wy := math.Min(float64(iy+1), sy1) - math.Max(float64(iy), sy0)
					rowOff := iy * s.Stride
					for ix := ix0; ix < ix1; ix++ {
						wx := math.Min(float64(ix+1), sx1) - math.Max(float64(ix), sx0)
						w := wx * wy
						off := rowOff + ix*4
						rSum += float64(s.Pix[off]) * w
						gSum += float64(s.Pix[off+1]) * w
						bSum += float64(s.Pix[off+2]) * w
						aSum += float64(s.Pix[off+3]) * w
						wSum += w
					}
				}
				if wSum > 0 {
					doff := dy*dst.Stride + dx*4
					dst.Pix[doff] = clampByte(rSum / wSum)
					dst.Pix[doff+1] = clampByte(gSum / wSum)
					dst.Pix[doff+2] = clampByte(bSum / wSum)
					dst.Pix[doff+3] = clampByte(aSum / wSum)
				}
			}
		}
		return dst
	}

	for dy := 0; dy < dstH; dy++ {
		fy := (float64(dy)+0.5)*scaleY - 0.5
		if fy < 0 {
			fy = 0
		}
		if fy > float64(srcH-1) {
			fy = float64(srcH - 1)
		}
		y0 := int(math.Floor(fy))
		y1 := y0 + 1
		if y1 >= srcH {
			y1 = srcH - 1
		}
		wy := fy - float64(y0)
		for dx := 0; dx < dstW; dx++ {
			fx := (float64(dx)+0.5)*scaleX - 0.5
			if fx < 0 {
				fx = 0
			}
			if fx > float64(srcW-1) {
				fx = float64(srcW - 1)
			}
			x0 := int(math.Floor(fx))
			x1 := x0 + 1
			if x1 >= srcW {
				x1 = srcW - 1
			}
			wx := fx - float64(x0)

			o00 := y0*s.Stride + x0*4
			o10 := y0*s.Stride + x1*4
			o01 := y1*s.Stride + x0*4
			o11 := y1*s.Stride + x1*4
			doff := dy*dst.Stride + dx*4
			for ch := 0; ch < 4; ch++ {
				top := float64(s.Pix[o00+ch])*(1-wx) + float64(s.Pix[o10+ch])*wx
				bot := float64(s.Pix[o01+ch])*(1-wx) + float64(s.Pix[o11+ch])*wx
				dst.Pix[doff+ch] = clampByte(top*(1-wy) + bot*wy)
			}
		}
	}
	return dst
}

func clampByte(v float64) uint8 {
	r := math.Round(v)
	if r < 0 {
		return 0
	}
	if r > 255 {
		return 255
	}
	return uint8(r)
}

func sanitizeASCII(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		switch {
		case r >= 0x20 && r <= 0x7E:
			b.WriteRune(r)
		case r > 0x7E:
			b.WriteByte('?')
		case r == '\t' || r == '\n' || r == '\r':
			b.WriteByte(' ')
		}
	}
	return b.String()
}

func drawText(dst *image.RGBA, x, y, maxW int, text string, scale int, ink color.RGBA) {
	clean := sanitizeASCII(text)
	if clean == "" || maxW <= 0 {
		return
	}
	advance := (sheetGlyphW + sheetGlyphGap) * scale
	maxChars := (maxW + sheetGlyphGap*scale) / advance
	if maxChars <= 0 {
		return
	}
	if len(clean) > maxChars {
		if maxChars <= 3 {
			clean = strings.Repeat(".", maxChars)
		} else {
			clean = clean[:maxChars-3] + "..."
		}
	}
	cx := x
	for i := 0; i < len(clean); i++ {
		glyph := font5x7[clean[i]-0x20]
		for row := 0; row < sheetGlyphH; row++ {
			bits := glyph[row]
			for col := 0; col < sheetGlyphW; col++ {
				if bits&(1<<(sheetGlyphW-1-col)) == 0 {
					continue
				}
				px := cx + col*scale
				py := y + row*scale
				for sy := 0; sy < scale; sy++ {
					for sx := 0; sx < scale; sx++ {
						if image.Pt(px+sx, py+sy).In(dst.Rect) {
							dst.SetRGBA(px+sx, py+sy, ink)
						}
					}
				}
			}
		}
		cx += advance
	}
}

// font5x7 contains 5×7 monochrome bitmaps for printable ASCII (0x20..0x7E).
// Each glyph has 7 rows; the low 5 bits (MSB on left) encode columns 0..4.
var font5x7 = [95][7]uint8{
	{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}, // ' '
	{0x04, 0x04, 0x04, 0x04, 0x04, 0x00, 0x04}, // '!'
	{0x0A, 0x0A, 0x0A, 0x00, 0x00, 0x00, 0x00}, // '"'
	{0x0A, 0x0A, 0x1F, 0x0A, 0x1F, 0x0A, 0x0A}, // '#'
	{0x04, 0x0F, 0x14, 0x0E, 0x05, 0x1E, 0x04}, // '$'
	{0x18, 0x19, 0x02, 0x04, 0x08, 0x13, 0x03}, // '%'
	{0x0C, 0x12, 0x14, 0x08, 0x15, 0x12, 0x0D}, // '&'
	{0x06, 0x04, 0x08, 0x00, 0x00, 0x00, 0x00}, // '\''
	{0x02, 0x04, 0x08, 0x08, 0x08, 0x04, 0x02}, // '('
	{0x08, 0x04, 0x02, 0x02, 0x02, 0x04, 0x08}, // ')'
	{0x00, 0x04, 0x15, 0x0E, 0x15, 0x04, 0x00}, // '*'
	{0x00, 0x04, 0x04, 0x1F, 0x04, 0x04, 0x00}, // '+'
	{0x00, 0x00, 0x00, 0x00, 0x06, 0x04, 0x08}, // ','
	{0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00}, // '-'
	{0x00, 0x00, 0x00, 0x00, 0x00, 0x06, 0x06}, // '.'
	{0x01, 0x01, 0x02, 0x04, 0x08, 0x10, 0x10}, // '/'
	{0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E}, // '0'
	{0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E}, // '1'
	{0x0E, 0x11, 0x01, 0x02, 0x04, 0x08, 0x1F}, // '2'
	{0x1F, 0x02, 0x04, 0x02, 0x01, 0x11, 0x0E}, // '3'
	{0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02}, // '4'
	{0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E}, // '5'
	{0x06, 0x08, 0x10, 0x1E, 0x11, 0x11, 0x0E}, // '6'
	{0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08}, // '7'
	{0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E}, // '8'
	{0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C}, // '9'
	{0x00, 0x06, 0x06, 0x00, 0x06, 0x06, 0x00}, // ':'
	{0x00, 0x06, 0x06, 0x00, 0x06, 0x04, 0x08}, // ';'
	{0x02, 0x04, 0x08, 0x10, 0x08, 0x04, 0x02}, // '<'
	{0x00, 0x00, 0x1F, 0x00, 0x1F, 0x00, 0x00}, // '='
	{0x08, 0x04, 0x02, 0x01, 0x02, 0x04, 0x08}, // '>'
	{0x0E, 0x11, 0x01, 0x02, 0x04, 0x00, 0x04}, // '?'
	{0x0E, 0x11, 0x01, 0x0D, 0x15, 0x15, 0x0E}, // '@'
	{0x0E, 0x11, 0x11, 0x11, 0x1F, 0x11, 0x11}, // 'A'
	{0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E}, // 'B'
	{0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E}, // 'C'
	{0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C}, // 'D'
	{0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F}, // 'E'
	{0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10}, // 'F'
	{0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F}, // 'G'
	{0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11}, // 'H'
	{0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E}, // 'I'
	{0x07, 0x02, 0x02, 0x02, 0x02, 0x12, 0x0C}, // 'J'
	{0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11}, // 'K'
	{0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F}, // 'L'
	{0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11}, // 'M'
	{0x11, 0x11, 0x19, 0x15, 0x13, 0x11, 0x11}, // 'N'
	{0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E}, // 'O'
	{0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10}, // 'P'
	{0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D}, // 'Q'
	{0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11}, // 'R'
	{0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E}, // 'S'
	{0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04}, // 'T'
	{0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E}, // 'U'
	{0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04}, // 'V'
	{0x11, 0x11, 0x11, 0x15, 0x15, 0x15, 0x0A}, // 'W'
	{0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11}, // 'X'
	{0x11, 0x11, 0x11, 0x0A, 0x04, 0x04, 0x04}, // 'Y'
	{0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F}, // 'Z'
	{0x0E, 0x08, 0x08, 0x08, 0x08, 0x08, 0x0E}, // '['
	{0x10, 0x10, 0x08, 0x04, 0x02, 0x01, 0x01}, // '\'
	{0x0E, 0x02, 0x02, 0x02, 0x02, 0x02, 0x0E}, // ']'
	{0x04, 0x0A, 0x11, 0x00, 0x00, 0x00, 0x00}, // '^'
	{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1F}, // '_'
	{0x08, 0x04, 0x02, 0x00, 0x00, 0x00, 0x00}, // '`'
	{0x00, 0x00, 0x0E, 0x01, 0x0F, 0x11, 0x0F}, // 'a'
	{0x10, 0x10, 0x16, 0x19, 0x11, 0x11, 0x1E}, // 'b'
	{0x00, 0x00, 0x0E, 0x10, 0x10, 0x11, 0x0E}, // 'c'
	{0x01, 0x01, 0x0D, 0x13, 0x11, 0x11, 0x0F}, // 'd'
	{0x00, 0x00, 0x0E, 0x11, 0x1F, 0x10, 0x0E}, // 'e'
	{0x06, 0x09, 0x08, 0x1C, 0x08, 0x08, 0x08}, // 'f'
	{0x00, 0x0F, 0x11, 0x11, 0x0F, 0x01, 0x0E}, // 'g'
	{0x10, 0x10, 0x16, 0x19, 0x11, 0x11, 0x11}, // 'h'
	{0x04, 0x00, 0x0C, 0x04, 0x04, 0x04, 0x0E}, // 'i'
	{0x02, 0x00, 0x06, 0x02, 0x02, 0x12, 0x0C}, // 'j'
	{0x10, 0x10, 0x12, 0x14, 0x18, 0x14, 0x12}, // 'k'
	{0x0C, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E}, // 'l'
	{0x00, 0x00, 0x1A, 0x15, 0x15, 0x11, 0x11}, // 'm'
	{0x00, 0x00, 0x16, 0x19, 0x11, 0x11, 0x11}, // 'n'
	{0x00, 0x00, 0x0E, 0x11, 0x11, 0x11, 0x0E}, // 'o'
	{0x00, 0x00, 0x1E, 0x11, 0x1E, 0x10, 0x10}, // 'p'
	{0x00, 0x00, 0x0D, 0x13, 0x0F, 0x01, 0x01}, // 'q'
	{0x00, 0x00, 0x16, 0x19, 0x10, 0x10, 0x10}, // 'r'
	{0x00, 0x00, 0x0E, 0x10, 0x0E, 0x01, 0x1E}, // 's'
	{0x08, 0x08, 0x1C, 0x08, 0x08, 0x09, 0x06}, // 't'
	{0x00, 0x00, 0x11, 0x11, 0x11, 0x13, 0x0D}, // 'u'
	{0x00, 0x00, 0x11, 0x11, 0x11, 0x0A, 0x04}, // 'v'
	{0x00, 0x00, 0x11, 0x11, 0x15, 0x15, 0x0A}, // 'w'
	{0x00, 0x00, 0x11, 0x0A, 0x04, 0x0A, 0x11}, // 'x'
	{0x00, 0x00, 0x11, 0x11, 0x0F, 0x01, 0x0E}, // 'y'
	{0x00, 0x00, 0x1F, 0x02, 0x04, 0x08, 0x1F}, // 'z'
	{0x02, 0x04, 0x04, 0x08, 0x04, 0x04, 0x02}, // '{'
	{0x04, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04}, // '|'
	{0x08, 0x04, 0x04, 0x02, 0x04, 0x04, 0x08}, // '}'
	{0x00, 0x00, 0x08, 0x15, 0x02, 0x00, 0x00}, // '~'
}
