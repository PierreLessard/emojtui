package ops

import "image"

// Mask is a per-pixel erase mask over the canvas (true = make transparent).
type Mask struct {
	W, H int
	Bits []bool
}

// NewMask returns an empty mask for a canvas.
func NewMask(w, h int) *Mask { return &Mask{W: w, H: h, Bits: make([]bool, w*h)} }

// Any reports whether any pixel is masked.
func (m *Mask) Any() bool {
	if m == nil {
		return false
	}
	for _, b := range m.Bits {
		if b {
			return true
		}
	}
	return false
}

// Paint sets (or clears) every pixel in rect.
func (m *Mask) Paint(rect image.Rectangle, on bool) {
	rect = rect.Intersect(image.Rect(0, 0, m.W, m.H))
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			m.Bits[y*m.W+x] = on
		}
	}
}

// Count returns the number of masked pixels.
func (m *Mask) Count() int {
	n := 0
	for _, b := range m.Bits {
		if b {
			n++
		}
	}
	return n
}

// Erase applies masks: `all` to every frame and per[i] to frame i (either
// may be nil). Returns a new Media.
func Erase(m *Media, all *Mask, per []*Mask) *Media {
	out := m.Clone()
	for i, f := range out.Frames {
		apply := func(mk *Mask) {
			if mk == nil || mk.W != out.Width() || mk.H != out.Height() {
				return
			}
			for j, on := range mk.Bits {
				if on {
					f.Pix[j*4+3] = 0
				}
			}
		}
		apply(all)
		if i < len(per) {
			apply(per[i])
		}
	}
	return out
}

// EraseFrame applies the masks to a single frame image (for previews).
func EraseFrame(f *image.NRGBA, masks ...*Mask) *image.NRGBA {
	out := cloneNRGBA(f)
	w, h := f.Bounds().Dx(), f.Bounds().Dy()
	for _, mk := range masks {
		if mk == nil || mk.W != w || mk.H != h {
			continue
		}
		for j, on := range mk.Bits {
			if on {
				out.Pix[j*4+3] = 0
			}
		}
	}
	return out
}

// AverageColor returns the mean colour of visible pixels inside rect.
func AverageColor(f *image.NRGBA, rect image.Rectangle) (r, g, b uint8, ok bool) {
	rect = rect.Intersect(f.Bounds())
	var sr, sg, sb, n int
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			i := f.PixOffset(x, y)
			if f.Pix[i+3] < AlphaCutoff {
				continue
			}
			sr += int(f.Pix[i])
			sg += int(f.Pix[i+1])
			sb += int(f.Pix[i+2])
			n++
		}
	}
	if n == 0 {
		return 0, 0, 0, false
	}
	return uint8(sr / n), uint8(sg / n), uint8(sb / n), true
}
