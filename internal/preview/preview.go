// Package preview renders images into the terminal using half-block
// characters and 24-bit colour: every text cell shows two pixels (top and
// bottom), transparent pixels sit on a checkerboard.
package preview

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/PierreLessard/emojtui-private/internal/ops"
)

// Checker colours (dark grey pair that reads as "transparent").
var (
	CheckA = color.NRGBA{0x2C, 0x27, 0x34, 255}
	CheckB = color.NRGBA{0x3C, 0x36, 0x46, 255}
)

// FitScale returns the pixel size that fits an image of w×h into a box of
// cols text cells by rows text cells (each cell is 1×2 pixels), plus the
// scale factor relative to the source.
func FitScale(w, h, cols, rows int) (pw, ph int, scale float64) {
	maxW, maxH := float64(cols), float64(rows*2)
	sx, sy := maxW/float64(w), maxH/float64(h)
	scale = sx
	if sy < sx {
		scale = sy
	}
	pw = int(float64(w)*scale + 0.5)
	ph = int(float64(h)*scale + 0.5)
	if pw < 1 {
		pw = 1
	}
	if ph < 1 {
		ph = 1
	}
	return pw, ph, scale
}

// Fit scales img to fit into cols×rows cells, returning the scaled image
// and the scale factor.
// On a kitty-capable terminal the image is kept at SS() pixels per cell
// column so it stays sharp; the scale factor accounts for that.
func Fit(img *image.NRGBA, cols, rows int) (*image.NRGBA, float64) {
	b := img.Bounds()
	pw, ph, s := FitScale(b.Dx(), b.Dy(), cols, rows)
	ss := SS()
	if ss > 1 {
		w2, h2 := pw*ss, ph*ss
		// never upscale the source just to fill the supersample budget
		if w2 > b.Dx() || h2 > b.Dy() {
			f := float64(b.Dx()) / float64(w2)
			if g := float64(b.Dy()) / float64(h2); g < f {
				f = g
			}
			if f < 1 {
				w2, h2 = int(float64(w2)*f), int(float64(h2)*f)
			}
		}
		// and keep uploads modest: an emoji is 128 px, and every byte lives in
		// the terminal's image memory for as long as the frame is cached
		if long := maxI(w2, h2); long > MaxUploadPx {
			f := float64(MaxUploadPx) / float64(long)
			w2, h2 = int(float64(w2)*f), int(float64(h2)*f)
		}
		w2, h2 = maxI(pw, w2), maxI(ph, h2)
		return ops.Scale(img, w2, h2), s * float64(w2) / float64(pw)
	}
	return ops.Scale(img, pw, ph), s
}

// MaxUploadPx caps the long side of an image sent to a kitty terminal.
const MaxUploadPx = 512

// SS is the supersample factor Fit uses (1 for half-blocks, 8 for kitty).
func SS() int { return supersample() }

// Cells returns the cell size a fitted image occupies.
func Cells(img *image.NRGBA) (cols, rows int) {
	b := img.Bounds()
	if ss := SS(); ss > 1 {
		return cellsFor(b.Dx(), b.Dy())
	}
	return b.Dx(), (b.Dy() + 1) / 2
}

// cellsFor maps a fitted (possibly supersampled) image size to cells.
func cellsFor(w, h int) (int, int) {
	ss := SS()
	cols := (w + ss - 1) / ss
	rows := (h + 2*ss - 1) / (2 * ss)
	return maxI(cols, 1), maxI(rows, 1)
}

func maxI(a, b int) int {
	if a > b {
		return a
	}
	return b
}

type rgb struct {
	r, g, b int
	set     bool // false = transparent (no colour)
}

// Blocks renders a (pre-scaled) image as half-block text. With checker,
// transparency shows a checkerboard; otherwise it falls through to the
// terminal background.
func Blocks(img *image.NRGBA, checker bool) string {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if Kitty() {
		cols, rows := cellsFor(w, h)
		src := img
		if checker {
			src = withChecker(img)
		}
		return kittyCells(kittyUpload(src, cols, rows), cols, rows)
	}
	var sb strings.Builder
	sb.Grow(w * h * 12)
	rows := (h + 1) / 2
	for r := 0; r < rows; r++ {
		var curFg, curBg rgb // what the terminal currently has
		fgKnown, bgKnown := false, false
		for c := 0; c < w; c++ {
			top := px(img, b.Min.X+c, b.Min.Y+2*r, checker, c, r)
			bot := rgb{}
			if 2*r+1 < h {
				bot = px(img, b.Min.X+c, b.Min.Y+2*r+1, checker, c, r)
			}
			// Decide glyph + colours: fg paints the glyph, bg the rest.
			var fg, bg rgb
			glyph := "▀"
			switch {
			case !top.set && !bot.set:
				glyph = " "
			case top.set && !bot.set:
				fg, bg = top, rgb{}
			case !top.set && bot.set:
				glyph, fg, bg = "▄", bot, rgb{}
			default:
				fg, bg = top, bot
			}
			if fg.set {
				if !fgKnown || fg != curFg {
					sb.WriteString("\x1b[38;2;")
					sb.WriteString(strconv.Itoa(fg.r))
					sb.WriteByte(';')
					sb.WriteString(strconv.Itoa(fg.g))
					sb.WriteByte(';')
					sb.WriteString(strconv.Itoa(fg.b))
					sb.WriteByte('m')
					curFg, fgKnown = fg, true
				}
			}
			if bg.set {
				if !bgKnown || bg != curBg {
					sb.WriteString("\x1b[48;2;")
					sb.WriteString(strconv.Itoa(bg.r))
					sb.WriteByte(';')
					sb.WriteString(strconv.Itoa(bg.g))
					sb.WriteByte(';')
					sb.WriteString(strconv.Itoa(bg.b))
					sb.WriteByte('m')
					curBg, bgKnown = bg, true
				}
			} else if bgKnown {
				sb.WriteString("\x1b[49m")
				bgKnown = false
			}
			sb.WriteString(glyph)
		}
		sb.WriteString("\x1b[0m")
		if r < rows-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

func px(img *image.NRGBA, x, y int, checker bool, cellX, cellY int) rgb {
	c := img.NRGBAAt(x, y)
	a := int(c.A)
	if a == 255 {
		return rgb{int(c.R), int(c.G), int(c.B), true}
	}
	if !checker {
		if a == 0 {
			return rgb{}
		}
		return blend(c, CheckA, a)
	}
	bg := CheckA
	if ((cellX/2)+cellY)%2 == 1 {
		bg = CheckB
	}
	if a == 0 {
		return rgb{int(bg.R), int(bg.G), int(bg.B), true}
	}
	return blend(c, bg, a)
}

func blend(c, bg color.NRGBA, a int) rgb {
	return rgb{
		(int(c.R)*a + int(bg.R)*(255-a)) / 255,
		(int(c.G)*a + int(bg.G)*(255-a)) / 255,
		(int(c.B)*a + int(bg.B)*(255-a)) / 255,
		true,
	}
}

// Render fits img into cols×rows and renders it. Convenience wrapper.
func Render(img *image.NRGBA, cols, rows int, checker bool) string {
	if cols < 1 || rows < 1 {
		return ""
	}
	scaled, _ := Fit(img, cols, rows)
	return Blocks(scaled, checker)
}

// Dim darkens every pixel outside rect (in img coordinates).
func Dim(img *image.NRGBA, rect image.Rectangle) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if image.Pt(x, y).In(rect) {
				continue
			}
			i := img.PixOffset(x, y)
			if img.Pix[i+3] == 0 {
				img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 18, 18, 26, 255
				continue
			}
			img.Pix[i] = img.Pix[i] / 3
			img.Pix[i+1] = img.Pix[i+1] / 3
			img.Pix[i+2] = img.Pix[i+2] / 3
		}
	}
}

// Outline draws a rectangle outline in colour c, one cell-pixel thick.
func Outline(img *image.NRGBA, rect image.Rectangle, c color.NRGBA) {
	rect = rect.Intersect(img.Bounds())
	if rect.Empty() {
		return
	}
	t := SS()
	for x := rect.Min.X; x < rect.Max.X; x++ {
		for k := 0; k < t; k++ {
			if rect.Min.Y+k < rect.Max.Y {
				img.SetNRGBA(x, rect.Min.Y+k, c)
			}
			if rect.Max.Y-1-k >= rect.Min.Y {
				img.SetNRGBA(x, rect.Max.Y-1-k, c)
			}
		}
	}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for k := 0; k < t; k++ {
			if rect.Min.X+k < rect.Max.X {
				img.SetNRGBA(rect.Min.X+k, y, c)
			}
			if rect.Max.X-1-k >= rect.Min.X {
				img.SetNRGBA(rect.Max.X-1-k, y, c)
			}
		}
	}
}

// ScaleRect maps a source-pixel rect through a scale factor.
func ScaleRect(r image.Rectangle, s float64) image.Rectangle {
	out := image.Rect(
		int(float64(r.Min.X)*s),
		int(float64(r.Min.Y)*s),
		int(float64(r.Max.X)*s+0.999),
		int(float64(r.Max.Y)*s+0.999),
	)
	if out.Dx() < 1 {
		out.Max.X = out.Min.X + 1
	}
	if out.Dy() < 1 {
		out.Max.Y = out.Min.Y + 1
	}
	return out
}
