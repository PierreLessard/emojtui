package ops

import "image"

// OverlayOptions place an overlay on top of a base.
type OverlayOptions struct {
	X, Y      int  // top-left of the overlay in base pixels
	ScalePct  int  // overlay scale in percent of its natural size (100 = as is)
	Opacity   int  // 0..100
	FrameFrom int  // first base frame to affect (0-based)
	FrameTo   int  // last base frame to affect (inclusive); -1 = last
	Animate   bool // if the overlay is animated, cycle its frames
}

// OverlaySize returns the overlay's size after scaling.
func OverlaySize(over *Media, scalePct int) (int, int) {
	if scalePct <= 0 {
		scalePct = 100
	}
	return maxInt(1, over.Width()*scalePct/100), maxInt(1, over.Height()*scalePct/100)
}

// Overlay composites over onto base for the chosen frame range.
func Overlay(base, over *Media, o OverlayOptions) *Media {
	if o.ScalePct <= 0 {
		o.ScalePct = 100
	}
	if o.Opacity <= 0 {
		o.Opacity = 100
	}
	w, h := OverlaySize(over, o.ScalePct)
	scaled := Resize(over, w, h)
	from, to := o.FrameFrom, o.FrameTo
	if to < 0 || to >= len(base.Frames) {
		to = len(base.Frames) - 1
	}
	from = clamp(from, 0, to)

	out := base.Clone()
	for i := from; i <= to; i++ {
		src := scaled.First()
		if o.Animate && scaled.Animated() {
			src = scaled.Frames[(i-from)%len(scaled.Frames)]
		}
		composite(out.Frames[i], src, image.Pt(o.X, o.Y), o.Opacity)
	}
	return out
}

// Stamp composites a single overlay frame onto one base frame, returning a
// new image. Used for live previews.
func Stamp(base *image.NRGBA, over *Media, overFrame int, o OverlayOptions) *image.NRGBA {
	if o.ScalePct <= 0 {
		o.ScalePct = 100
	}
	if o.Opacity <= 0 {
		o.Opacity = 100
	}
	w, h := OverlaySize(over, o.ScalePct)
	src := over.Frames[overFrame%len(over.Frames)]
	dst := cloneNRGBA(base)
	composite(dst, Scale(src, w, h), image.Pt(o.X, o.Y), o.Opacity)
	return dst
}

// composite alpha-blends src over dst at off with global opacity (0..100).
func composite(dst, src *image.NRGBA, off image.Point, opacity int) {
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
			sa := int(src.Pix[si+3]) * opacity / 100
			if sa == 0 {
				continue
			}
			di := dst.PixOffset(dx, dy)
			da := int(dst.Pix[di+3])
			// standard "over" in non-premultiplied space
			outA := sa + da*(255-sa)/255
			if outA == 0 {
				continue
			}
			for c := 0; c < 3; c++ {
				sc, dc := int(src.Pix[si+c]), int(dst.Pix[di+c])
				dst.Pix[di+c] = uint8((sc*sa + dc*da*(255-sa)/255) / outA)
			}
			dst.Pix[di+3] = uint8(outA)
		}
	}
}
