package ops

import (
	"image"
	"math"
)

// RotateFrame turns src by deg degrees clockwise about its centre. With
// expand the canvas grows (or shrinks) to the rotated bounding box, kept
// centred on the original centre; otherwise the canvas keeps its size and
// the corners are clipped. Pixels with nothing behind them are transparent.
// Quarter turns are exact; other angles use bilinear sampling.
func RotateFrame(src *image.NRGBA, deg float64, expand bool) *image.NRGBA {
	deg = math.Mod(deg, 360)
	if deg < 0 {
		deg += 360
	}
	sb := src.Bounds()
	w, h := sb.Dx(), sb.Dy()
	if q := deg / 90; q == math.Trunc(q) {
		return rotateQuarter(src, int(q), expand)
	}
	rad := deg * math.Pi / 180
	sin, cos := math.Sin(rad), math.Cos(rad)
	ow, oh := w, h
	if expand {
		ow, oh = rotatedSize(w, h, sin, cos)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, ow, oh))
	scx, scy := float64(w)/2, float64(h)/2
	dcx, dcy := float64(ow)/2, float64(oh)/2
	for y := 0; y < oh; y++ {
		for x := 0; x < ow; x++ {
			// inverse-map the destination pixel centre into the source
			dx, dy := float64(x)+0.5-dcx, float64(y)+0.5-dcy
			sx := dx*cos + dy*sin + scx - 0.5
			sy := -dx*sin + dy*cos + scy - 0.5
			if r, g, b, a, ok := bilinear(src, sx, sy); ok {
				i := dst.PixOffset(x, y)
				dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = r, g, b, a
			}
		}
	}
	return dst
}

// rotatedSize is the bounding box of a w×h rectangle turned by the angle,
// adjusted so the padding is equal on both sides (the centre stays put to
// the pixel).
func rotatedSize(w, h int, sin, cos float64) (int, int) {
	bw := math.Abs(float64(w)*cos) + math.Abs(float64(h)*sin)
	bh := math.Abs(float64(w)*sin) + math.Abs(float64(h)*cos)
	even := func(orig int, b float64) int {
		pad := int(math.Ceil((b-float64(orig))/2 - 1e-9))
		return maxInt(1, orig+2*pad)
	}
	return even(w, bw), even(h, bh)
}

func rotateQuarter(src *image.NRGBA, q int, expand bool) *image.NRGBA {
	sb := src.Bounds()
	w, h := sb.Dx(), sb.Dy()
	if q%4 == 0 {
		return cloneNRGBA(src)
	}
	rw, rh := w, h
	if q%2 == 1 {
		rw, rh = h, w
	}
	rot := image.NewNRGBA(image.Rect(0, 0, rw, rh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var nx, ny int
			switch q % 4 {
			case 1: // 90° clockwise
				nx, ny = h-1-y, x
			case 2:
				nx, ny = w-1-x, h-1-y
			case 3:
				nx, ny = y, w-1-x
			}
			si := src.PixOffset(sb.Min.X+x, sb.Min.Y+y)
			di := rot.PixOffset(nx, ny)
			copy(rot.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	if expand || (rw == w && rh == h) {
		return rot
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	blit(dst, rot, image.Pt((w-rw)/2, (h-rh)/2))
	return dst
}

// bilinear samples src at (x, y) in pixel-centre coordinates, blending in
// premultiplied space so transparent edges don't bleed dark fringes.
func bilinear(src *image.NRGBA, x, y float64) (r, g, b, a uint8, ok bool) {
	sb := src.Bounds()
	w, h := sb.Dx(), sb.Dy()
	if x <= -1 || y <= -1 || x >= float64(w) || y >= float64(h) {
		return 0, 0, 0, 0, false
	}
	x0, y0 := int(math.Floor(x)), int(math.Floor(y))
	fx, fy := x-float64(x0), y-float64(y0)
	var acc [4]float64
	for j := 0; j < 2; j++ {
		for i := 0; i < 2; i++ {
			px, py := x0+i, y0+j
			if px < 0 || py < 0 || px >= w || py >= h {
				continue
			}
			wt := (1 - math.Abs(float64(i)-fx)) * (1 - math.Abs(float64(j)-fy))
			o := src.PixOffset(sb.Min.X+px, sb.Min.Y+py)
			pa := float64(src.Pix[o+3]) * wt
			acc[0] += float64(src.Pix[o]) * pa
			acc[1] += float64(src.Pix[o+1]) * pa
			acc[2] += float64(src.Pix[o+2]) * pa
			acc[3] += pa
		}
	}
	if acc[3] < 0.5 {
		return 0, 0, 0, 0, false
	}
	u8 := func(v float64) uint8 { return uint8(math.Min(255, math.Max(0, v+0.5))) }
	return u8(acc[0] / acc[3]), u8(acc[1] / acc[3]), u8(acc[2] / acc[3]), u8(acc[3]), true
}

// Rotate turns every frame of m by deg degrees clockwise, growing the
// canvas to fit. Timing is kept, so it works the same on stills and GIFs.
func Rotate(m *Media, deg int) *Media {
	if deg%360 == 0 {
		return m.Clone()
	}
	return m.Map(func(f *image.NRGBA) *image.NRGBA { return RotateFrame(f, float64(deg), true) })
}
