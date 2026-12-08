package ops

import (
	"image"
	"math"
	"sort"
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

// RotateOptions turn a whole image or GIF.
type RotateOptions struct {
	Angle  int  // degrees clockwise, applied to every frame
	Turns  int  // extra full turns spread over the animation (negative = anticlockwise); 0 = no spin
	Expand bool // grow the canvas to fit instead of clipping corners

	// Keys, when set, replace Angle with a per-frame angle interpolated
	// between keyed frames (spin still adds on top).
	Keys []AngleKey

	// SpinFrames is how many frames a still becomes when it spins
	// (default 12), each shown for SpinDelay 1/100 s (default 6).
	SpinFrames int
	SpinDelay  int
}

// AngleKey pins the rotation at one frame.
type AngleKey struct {
	Frame int
	Angle int
}

// SetKey adds or replaces the key for k.Frame, keeping Keys sorted.
func (o *RotateOptions) SetKey(k AngleKey) {
	for i := range o.Keys {
		if o.Keys[i].Frame == k.Frame {
			o.Keys[i] = k
			return
		}
	}
	o.Keys = append(o.Keys, k)
	sort.Slice(o.Keys, func(i, j int) bool { return o.Keys[i].Frame < o.Keys[j].Frame })
}

// DropKey removes the key on frame, if any.
func (o *RotateOptions) DropKey(frame int) bool {
	for i := range o.Keys {
		if o.Keys[i].Frame == frame {
			o.Keys = append(o.Keys[:i:i], o.Keys[i+1:]...)
			return true
		}
	}
	return false
}

// BaseAngleAt is the keyed (or fixed) angle on frame, without spin.
func (o RotateOptions) BaseAngleAt(frame int) float64 {
	if len(o.Keys) == 0 {
		return float64(o.Angle)
	}
	ks := o.Keys
	if frame <= ks[0].Frame {
		return float64(ks[0].Angle)
	}
	last := ks[len(ks)-1]
	if frame >= last.Frame {
		return float64(last.Angle)
	}
	i := sort.Search(len(ks), func(i int) bool { return ks[i].Frame > frame })
	a, b := ks[i-1], ks[i]
	t := float64(frame-a.Frame) / float64(b.Frame-a.Frame)
	return float64(a.Angle) + float64(b.Angle-a.Angle)*t
}

// AngleAt is the full angle on frame i of an n-frame timeline: the keyed
// angle plus the spin, which reaches Turns×360° one frame past the end so
// the loop is seamless.
func (o RotateOptions) AngleAt(i, n int) float64 {
	a := o.BaseAngleAt(i)
	if o.Turns != 0 && n > 0 {
		a += float64(o.Turns) * 360 * float64(i) / float64(n)
	}
	return a
}

// RotateTimeline is the media the rotation runs over: a still that spins
// becomes a GIF of SpinFrames copies.
func RotateTimeline(m *Media, o RotateOptions) *Media {
	if o.Turns == 0 || m.Animated() {
		return m
	}
	n, d := o.SpinFrames, o.SpinDelay
	if n < 2 {
		n = 12
	}
	if d < 2 {
		d = 6
	}
	out := &Media{Path: m.Path, Format: "gif", Size: m.Size}
	for i := 0; i < n; i++ {
		out.Frames = append(out.Frames, m.Frames[0])
		out.Delays = append(out.Delays, d)
	}
	return out
}

// RotateSize is the canvas size of a rotated frame. With Expand on an
// animation whose angle changes, every frame shares one canvas big enough
// for all of them (the diagonal), so the GIF doesn't jitter.
func RotateSize(m *Media, o RotateOptions) (int, int) {
	w, h := m.Width(), m.Height()
	if !o.Expand {
		return w, h
	}
	tl := RotateTimeline(m, o)
	n := len(tl.Frames)
	first := o.AngleAt(0, n)
	varies := false
	for i := 1; i < n; i++ {
		if o.AngleAt(i, n) != first {
			varies = true
			break
		}
	}
	if !varies {
		rad := first * math.Pi / 180
		if q := math.Mod(first, 90); q == 0 {
			if int(math.Round(first/90))%2 != 0 {
				return h, w
			}
			return w, h
		}
		return rotatedSize(w, h, math.Sin(rad), math.Cos(rad))
	}
	d := int(math.Ceil(math.Hypot(float64(w), float64(h))))
	pad := func(orig int) int { return orig + 2*((d-orig+1)/2) }
	return pad(w), pad(h)
}

// RotateFrameAt renders frame i of the rotated output (for previews).
func RotateFrameAt(m *Media, o RotateOptions, i int) *image.NRGBA {
	tl := RotateTimeline(m, o)
	ow, oh := RotateSize(m, o)
	return rotateOnto(tl, o, clamp(i, 0, len(tl.Frames)-1), ow, oh)
}

func rotateOnto(tl *Media, o RotateOptions, i, ow, oh int) *image.NRGBA {
	f := RotateFrame(tl.Frames[i], o.AngleAt(i, len(tl.Frames)), o.Expand)
	if b := f.Bounds(); b.Dx() == ow && b.Dy() == oh {
		return f
	}
	dst := image.NewNRGBA(image.Rect(0, 0, ow, oh))
	blit(dst, f, image.Pt((ow-f.Bounds().Dx())/2, (oh-f.Bounds().Dy())/2))
	return dst
}

// Rotate turns every frame of m. A still with spin becomes a looping GIF.
func Rotate(m *Media, o RotateOptions) *Media {
	tl := RotateTimeline(m, o)
	ow, oh := RotateSize(m, o)
	out := &Media{Path: tl.Path, Format: tl.Format, Loop: tl.Loop, Delays: append([]int(nil), tl.Delays...)}
	out.Frames = make([]*image.NRGBA, len(tl.Frames))
	for i := range tl.Frames {
		out.Frames[i] = rotateOnto(tl, o, i, ow, oh)
	}
	return out
}
