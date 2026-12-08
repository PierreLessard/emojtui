package ops

import (
	"image"
	"image/color"
	"testing"
)

// dotAt is a w×h canvas with a single red pixel at (x, y).
func dotAt(w, h, x, y int) *image.NRGBA {
	f := image.NewNRGBA(image.Rect(0, 0, w, h))
	f.SetNRGBA(x, y, color.NRGBA{255, 0, 0, 255})
	return f
}

func redAt(f *image.NRGBA) (int, int) {
	best, bx, by := uint8(0), -1, -1
	for y := 0; y < f.Bounds().Dy(); y++ {
		for x := 0; x < f.Bounds().Dx(); x++ {
			if c := f.NRGBAAt(x, y); c.R > 128 && c.A > best {
				best, bx, by = c.A, x, y
			}
		}
	}
	return bx, by
}

func TestRotateQuarterTurns(t *testing.T) {
	src := dotAt(4, 2, 0, 0) // top-left of a wide canvas
	r := RotateFrame(src, 90, true)
	if b := r.Bounds(); b.Dx() != 2 || b.Dy() != 4 {
		t.Fatalf("90° expand size %v", b)
	}
	if x, y := redAt(r); x != 1 || y != 0 { // clockwise: top-left → top-right
		t.Fatalf("90° moved the dot to %d,%d", x, y)
	}
	if x, y := redAt(RotateFrame(src, 180, false)); x != 3 || y != 1 {
		t.Fatalf("180° moved the dot to %d,%d", x, y)
	}
	if x, y := redAt(RotateFrame(src, -90, true)); x != 0 || y != 3 {
		t.Fatalf("-90° moved the dot to %d,%d", x, y)
	}
	if r := RotateFrame(src, 90, false); r.Bounds().Dx() != 4 || r.Bounds().Dy() != 2 {
		t.Fatalf("keep-size changed the canvas: %v", r.Bounds())
	}
}

func TestRotateArbitraryAngle(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 20, 10))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	r := RotateFrame(src, 45, true)
	b := r.Bounds()
	if b.Dx() < 21 || b.Dy() < 21 || (b.Dx()-20)%2 != 0 || (b.Dy()-10)%2 != 0 {
		t.Fatalf("45° expanded canvas %v should hold the box with even padding", b)
	}
	if r.NRGBAAt(b.Dx()/2, b.Dy()/2).A != 255 {
		t.Fatal("centre should stay opaque")
	}
	if r.NRGBAAt(0, 0).A != 0 {
		t.Fatal("corner should be transparent")
	}
}

func TestRotateSpinStillBecomesGIF(t *testing.T) {
	still := Still(dotAt(9, 9, 4, 0), "png") // dot at top-centre
	out := Rotate(still, RotateOptions{Turns: 1, SpinFrames: 4, SpinDelay: 5})
	if len(out.Frames) != 4 || out.Format != "gif" || out.Delays[0] != 5 {
		t.Fatalf("got %d frames format %s", len(out.Frames), out.Format)
	}
	want := [][2]int{{4, 0}, {8, 4}, {4, 8}, {0, 4}} // top, right, bottom, left
	for i, w := range want {
		if x, y := redAt(out.Frames[i]); x != w[0] || y != w[1] {
			t.Fatalf("frame %d dot at %d,%d want %v", i, x, y, w)
		}
	}
	if o := Rotate(still, RotateOptions{Angle: 90}); len(o.Frames) != 1 {
		t.Fatal("a plain rotation keeps a still a still")
	}
}

func TestRotateGIFKeyframes(t *testing.T) {
	m := &Media{Format: "gif"}
	for i := 0; i < 5; i++ {
		m.Frames = append(m.Frames, dotAt(9, 9, 4, 0))
		m.Delays = append(m.Delays, 7)
	}
	var o RotateOptions
	o.SetKey(AngleKey{Frame: 4, Angle: 180})
	o.SetKey(AngleKey{Frame: 0, Angle: 0})
	if a := o.AngleAt(2, 5); a != 90 {
		t.Fatalf("midpoint angle %v", a)
	}
	out := Rotate(m, o)
	if len(out.Frames) != 5 || out.Delays[3] != 7 {
		t.Fatal("timing not kept")
	}
	if x, y := redAt(out.Frames[2]); x != 8 || y != 4 {
		t.Fatalf("frame 2 (90°) dot at %d,%d", x, y)
	}
	if x, y := redAt(out.Frames[4]); x != 4 || y != 8 {
		t.Fatalf("frame 4 (180°) dot at %d,%d", x, y)
	}
	// Spin adds on top of keys; with expand every frame shares one canvas.
	o.Turns, o.Expand = 1, true
	out = Rotate(m, o)
	w, h := out.Width(), out.Height()
	for i, f := range out.Frames {
		if f.Bounds().Dx() != w || f.Bounds().Dy() != h {
			t.Fatalf("frame %d canvas %v differs", i, f.Bounds())
		}
	}
	if w < 13 {
		t.Fatalf("spinning canvas %d should fit the diagonal", w)
	}
}

func TestOverlayKeyframedRotation(t *testing.T) {
	base := &Media{Format: "gif"}
	for i := 0; i < 3; i++ {
		base.Frames = append(base.Frames, image.NewNRGBA(image.Rect(0, 0, 20, 20)))
		base.Delays = append(base.Delays, 5)
	}
	// a 5×1 bar: horizontal at 0°, vertical at 90°
	bar := image.NewNRGBA(image.Rect(0, 0, 5, 1))
	for i := range bar.Pix {
		bar.Pix[i] = 255
	}
	over := Still(bar, "png")
	o := OverlayOptions{Opacity: 100, FrameTo: -1}
	o.SetKey(Pose{X: 8, Y: 10, ScalePct: 100, Angle: 0}.Key(0))
	o.SetKey(Pose{X: 8, Y: 10, ScalePct: 100, Angle: 180}.Key(2))
	if p := o.PoseAt(1); p.Angle != 90 {
		t.Fatalf("tweened angle %d", p.Angle)
	}
	out := Overlay(base, over, o)
	// frame 0: horizontal through row 10
	if out.Frames[0].NRGBAAt(8, 10).A == 0 || out.Frames[0].NRGBAAt(10, 8).A != 0 {
		t.Fatal("frame 0 bar should be horizontal")
	}
	// frame 1: vertical through the bar's centre column (10)
	if out.Frames[1].NRGBAAt(10, 8).A == 0 || out.Frames[1].NRGBAAt(8, 10).A != 0 {
		t.Fatal("frame 1 bar should be vertical")
	}
	// Stamp (the live preview) agrees with Overlay.
	st := Stamp(base.Frames[1], over, 0, o.at(1))
	for i := range st.Pix {
		if st.Pix[i] != out.Frames[1].Pix[i] {
			t.Fatal("Stamp and Overlay disagree on a rotated overlay")
		}
	}
}

// An animated overlay keeps cycling its own frames while it rotates.
func TestOverlayRotatingGIFOnGIF(t *testing.T) {
	base := &Media{Format: "gif"}
	for i := 0; i < 4; i++ {
		base.Frames = append(base.Frames, image.NewNRGBA(image.Rect(0, 0, 16, 16)))
		base.Delays = append(base.Delays, 5)
	}
	over := &Media{Format: "gif"}
	for i := 0; i < 2; i++ {
		over.Frames = append(over.Frames, dotAt(3, 3, i*2, 0))
		over.Delays = append(over.Delays, 5)
	}
	o := OverlayOptions{Opacity: 100, FrameTo: -1, Animate: true}
	o.SetKey(Pose{X: 6, Y: 6, ScalePct: 100, Angle: 0}.Key(0))
	o.SetKey(Pose{X: 6, Y: 6, ScalePct: 100, Angle: 270}.Key(3))
	out := Overlay(base, over, o)
	// The overlay alternates a dot top-left / top-right while turning
	// 0°, 90°, 180°, 270° about its centre (7, 7).
	want := [][2]int{
		{6, 6}, // top-left, upright
		{8, 8}, // top-right turned 90° cw → bottom-right
		{8, 8}, // top-left turned 180° → bottom-right
		{6, 6}, // top-right turned 270° cw → top-left
	}
	for i, w := range want {
		if x, y := redAt(out.Frames[i]); x != w[0] || y != w[1] {
			t.Fatalf("frame %d dot at %d,%d want %v", i, x, y, w)
		}
	}
}
