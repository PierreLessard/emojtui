package ops

import (
	"image"
	"sort"
)

// OverlayOptions place an overlay on top of a base.
type OverlayOptions struct {
	X, Y      int  // top-left of the (unrotated) overlay in base pixels
	ScalePct  int  // overlay scale in percent of its natural size (100 = as is)
	Angle     int  // degrees clockwise about the overlay's centre
	Opacity   int  // 0..100
	FrameFrom int  // first base frame to affect (0-based)
	FrameTo   int  // last base frame to affect (inclusive); -1 = last
	Animate   bool // if the overlay is animated, cycle its frames

	// Keys, when set, make the overlay move: each keyframe pins a position,
	// scale and angle to a base frame and the frames in between are
	// interpolated linearly. Before the first key the first key's pose is
	// used, after the last key the last one's. X/Y/ScalePct/Angle above are
	// ignored when Keys is non-empty. Angles are not wrapped, so keys at 0°
	// and 720° spin the overlay twice.
	Keys []Keyframe
}

// Keyframe pins the overlay's pose at one base frame.
type Keyframe struct {
	Frame    int
	X, Y     int
	ScalePct int
	Angle    int
}

// Pose is where, how big and how turned the overlay is on one frame.
type Pose struct {
	X, Y     int
	ScalePct int
	Angle    int
}

// Key pins p to frame.
func (p Pose) Key(frame int) Keyframe {
	return Keyframe{Frame: frame, X: p.X, Y: p.Y, ScalePct: p.ScalePct, Angle: p.Angle}
}

func (k Keyframe) pose() Pose { return Pose{k.X, k.Y, k.ScalePct, k.Angle} }

// SetKey adds or replaces the keyframe for frame, keeping Keys sorted.
func (o *OverlayOptions) SetKey(k Keyframe) {
	for i := range o.Keys {
		if o.Keys[i].Frame == k.Frame {
			o.Keys[i] = k
			return
		}
	}
	o.Keys = append(o.Keys, k)
	sort.Slice(o.Keys, func(i, j int) bool { return o.Keys[i].Frame < o.Keys[j].Frame })
}

// DropKey removes the keyframe for frame, if any.
func (o *OverlayOptions) DropKey(frame int) {
	for i := range o.Keys {
		if o.Keys[i].Frame == frame {
			o.Keys = append(o.Keys[:i:i], o.Keys[i+1:]...)
			return
		}
	}
}

// KeyAt returns the keyframe pinned to frame, if there is one.
func (o OverlayOptions) KeyAt(frame int) (Keyframe, bool) {
	for _, k := range o.Keys {
		if k.Frame == frame {
			return k, true
		}
	}
	return Keyframe{}, false
}

// PoseAt returns the overlay's pose on a given base frame.
func (o OverlayOptions) PoseAt(frame int) Pose {
	if len(o.Keys) == 0 {
		return Pose{o.X, o.Y, o.ScalePct, o.Angle}
	}
	ks := o.Keys
	if frame <= ks[0].Frame {
		return ks[0].pose()
	}
	last := ks[len(ks)-1]
	if frame >= last.Frame {
		return last.pose()
	}
	i := sort.Search(len(ks), func(i int) bool { return ks[i].Frame > frame }) // first key after frame
	a, b := ks[i-1], ks[i]
	t := float64(frame-a.Frame) / float64(b.Frame-a.Frame)
	lerp := func(x, y int) int { return int(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return Pose{lerp(a.X, b.X), lerp(a.Y, b.Y), lerp(a.ScalePct, b.ScalePct), lerp(a.Angle, b.Angle)}
}

// SetPose sets the fixed (unkeyed) pose.
func (o *OverlayOptions) SetPose(p Pose) {
	o.X, o.Y, o.ScalePct, o.Angle = p.X, p.Y, p.ScalePct, p.Angle
}

// at returns a copy of o with the pose resolved for frame.
func (o OverlayOptions) at(frame int) OverlayOptions {
	o.SetPose(o.PoseAt(frame))
	o.Keys = nil
	return o
}

// OverlaySize returns the overlay's size after scaling.
func OverlaySize(over *Media, scalePct int) (int, int) {
	if scalePct <= 0 {
		scalePct = 100
	}
	return maxInt(1, over.Width()*scalePct/100), maxInt(1, over.Height()*scalePct/100)
}

// OverlayTimeline returns the base the overlay is drawn on. Usually that is
// base itself, but an animated overlay on a still turns the still into a GIF
// that plays the overlay: the single frame is repeated once per overlay
// frame with the overlay's timing.
func OverlayTimeline(base, over *Media, animate bool) *Media {
	if !animate || base.Animated() || !over.Animated() {
		return base
	}
	out := &Media{Path: base.Path, Format: "gif", Loop: over.Loop, Size: base.Size}
	for i := range over.Frames {
		out.Frames = append(out.Frames, base.Frames[0])
		d := 10
		if i < len(over.Delays) {
			d = over.Delays[i]
		}
		out.Delays = append(out.Delays, d)
	}
	return out
}

// Overlay composites over onto base for the chosen frame range.
func Overlay(base, over *Media, o OverlayOptions) *Media {
	if o.ScalePct <= 0 {
		o.ScalePct = 100
	}
	if o.Opacity <= 0 {
		o.Opacity = 100
	}
	base = OverlayTimeline(base, over, o.Animate)
	from, to := o.FrameFrom, o.FrameTo
	if to < 0 || to >= len(base.Frames) {
		to = len(base.Frames) - 1
	}
	from = clamp(from, 0, to)

	// Resize once per distinct scale (the common case is a single scale).
	// Rotation happens per frame, after scaling.
	scaledAt := map[int]*Media{}
	out := base.Clone()
	for i := from; i <= to; i++ {
		f := o.at(i)
		scaled, ok := scaledAt[f.ScalePct]
		if !ok {
			w, h := OverlaySize(over, f.ScalePct)
			scaled = Resize(over, w, h)
			scaledAt[f.ScalePct] = scaled
		}
		src := scaled.First()
		if o.Animate && scaled.Animated() {
			src = scaled.Frames[(i-from)%len(scaled.Frames)]
		}
		stampRotated(out.Frames[i], src, f.X, f.Y, f.Angle, o.Opacity)
	}
	return out
}

// stampRotated composites src (already scaled) with its unrotated top-left
// at (x, y), turned by angle degrees about its centre.
func stampRotated(dst, src *image.NRGBA, x, y, angle, opacity int) {
	if angle%360 == 0 {
		composite(dst, src, image.Pt(x, y), opacity)
		return
	}
	r := RotateFrame(src, float64(angle), true)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	rw, rh := r.Bounds().Dx(), r.Bounds().Dy()
	composite(dst, r, image.Pt(x+(w-rw)/2, y+(h-rh)/2), opacity)
}

// Stamp composites a single overlay frame onto one base frame, returning a
// new image. Used for live previews. Keyframes are ignored; use PoseAt to
// resolve them first.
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
	stampRotated(dst, Scale(src, w, h), o.X, o.Y, o.Angle, o.Opacity)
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
