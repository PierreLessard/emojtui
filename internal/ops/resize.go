package ops

import (
	"image"

	xdraw "golang.org/x/image/draw"
)

// Scale resizes a frame to exactly w×h. Downscales use a box/Catmull-Rom
// blend that keeps emoji edges crisp; upscales use Catmull-Rom.
func Scale(src *image.NRGBA, w, h int) *image.NRGBA {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	b := src.Bounds()
	if b.Dx() == w && b.Dy() == h {
		return cloneNRGBA(src)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	var scaler xdraw.Scaler = xdraw.CatmullRom
	if w*2 <= b.Dx() || h*2 <= b.Dy() {
		scaler = xdraw.BiLinear // box-like behaviour for strong downscales, far fewer ringing artefacts
	}
	scaler.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)
	return dst
}

// FitSize returns the size that fits w×h inside max×max without upscaling.
func FitSize(w, h, max int) (int, int) {
	if w <= max && h <= max {
		return w, h
	}
	if w >= h {
		return max, maxInt(1, h*max/w)
	}
	return maxInt(1, w*max/h), max
}

// Fit scales every frame so the longest side is at most max pixels.
func Fit(m *Media, max int) *Media {
	w, h := FitSize(m.Width(), m.Height(), max)
	if w == m.Width() && h == m.Height() {
		return m.Clone()
	}
	return m.Map(func(f *image.NRGBA) *image.NRGBA { return Scale(f, w, h) })
}

// Resize scales every frame to exactly w×h.
func Resize(m *Media, w, h int) *Media {
	return m.Map(func(f *image.NRGBA) *image.NRGBA { return Scale(f, w, h) })
}

// PadToSquare centres every frame on a transparent square canvas.
func PadToSquare(m *Media) *Media {
	w, h := m.Width(), m.Height()
	if w == h {
		return m.Clone()
	}
	side := maxInt(w, h)
	return m.Map(func(f *image.NRGBA) *image.NRGBA {
		dst := image.NewNRGBA(image.Rect(0, 0, side, side))
		off := image.Pt((side-w)/2, (side-h)/2)
		blit(dst, f, off)
		return dst
	})
}

// blit copies src onto dst at offset (no blending; src alpha kept).
func blit(dst, src *image.NRGBA, off image.Point) {
	sb := src.Bounds()
	for y := 0; y < sb.Dy(); y++ {
		dy := off.Y + y
		if dy < 0 || dy >= dst.Rect.Dy() {
			continue
		}
		for x := 0; x < sb.Dx(); x++ {
			dx := off.X + x
			if dx < 0 || dx >= dst.Rect.Dx() {
				continue
			}
			si := src.PixOffset(sb.Min.X+x, sb.Min.Y+y)
			di := dst.PixOffset(dx, dy)
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
