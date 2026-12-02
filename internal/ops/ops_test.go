package ops

import (
	"image"
	"image/color"
	"testing"
)

// synth builds a test image: white background, red disc in the centre, a
// small white dot inside the disc (which must survive edge-mode removal).
func synth(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx, cy, r := w/2, h/2, minInt(w, h)/3
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := x-cx, y-cy
			c := color.NRGBA{255, 255, 255, 255}
			if dx*dx+dy*dy <= r*r {
				c = color.NRGBA{220, 30, 60, 255}
			}
			if dx*dx+dy*dy <= 4 {
				c = color.NRGBA{255, 255, 255, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func synthGIF(n, w, h int) *Media {
	m := &Media{Format: "gif"}
	for i := 0; i < n; i++ {
		f := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				f.SetNRGBA(x, y, color.NRGBA{uint8(x * 255 / w), uint8(y * 255 / h), uint8(i * 255 / n), 255})
			}
		}
		// moving square
		for y := 0; y < 10; y++ {
			for x := 0; x < 10; x++ {
				f.SetNRGBA(i*3+x, 5+y, color.NRGBA{0, 0, 0, 255})
			}
		}
		m.Frames = append(m.Frames, f)
		m.Delays = append(m.Delays, 8)
	}
	return m
}

func TestGIFRoundTrip(t *testing.T) {
	m := synthGIF(12, 100, 60)
	e, err := EncodeGIF(m, GIFOptions{MaxColors: 256, Optimize: true})
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(e.Data)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Frames) != 12 {
		t.Fatalf("frames: got %d want 12", len(back.Frames))
	}
	// the moving square must be black in every decoded frame
	for i, f := range back.Frames {
		c := f.NRGBAAt(i*3+5, 10)
		if c.A != 255 || c.R > 20 || c.G > 20 || c.B > 20 {
			t.Errorf("frame %d: square pixel = %v", i, c)
		}
	}
	// unoptimized must be larger than optimized
	raw, _ := EncodeGIF(m, GIFOptions{MaxColors: 256, Optimize: false})
	if len(raw.Data) <= len(e.Data) {
		t.Errorf("optimized gif (%d) not smaller than raw (%d)", len(e.Data), len(raw.Data))
	}
}

func TestCompressStatic(t *testing.T) {
	m := Still(synth(600, 600), "png")
	res, err := Compress(m, CompressOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !CheckSlack(res.Encoded).Fits {
		t.Fatalf("does not fit: %v", CheckSlack(res.Encoded).Reasons)
	}
	if res.Encoded.Width != 128 || res.Encoded.Height != 128 {
		t.Errorf("size %dx%d", res.Encoded.Width, res.Encoded.Height)
	}
}

func TestCompressGIF(t *testing.T) {
	m := synthGIF(40, 400, 400)
	res, err := Compress(m, CompressOptions{}, nil)
	if err != nil {
		t.Fatal(err, res.Steps)
	}
	if !CheckSlack(res.Encoded).Fits {
		t.Fatalf("does not fit: %v", CheckSlack(res.Encoded).Reasons)
	}
}

func TestRemoveBackgroundEdges(t *testing.T) {
	m := Still(synth(80, 80), "png")
	out := RemoveBackground(m, BGOptions{Mode: BGEdges, Tolerance: 10})
	f := out.First()
	if f.NRGBAAt(0, 0).A != 0 {
		t.Error("corner should be transparent")
	}
	if f.NRGBAAt(40, 40).A != 255 {
		t.Error("enclosed white dot should survive in edge mode")
	}
	if f.NRGBAAt(40, 25).A != 255 {
		t.Error("disc should be kept")
	}
	g := RemoveBackground(m, BGOptions{Mode: BGGlobal, Tolerance: 10})
	if g.First().NRGBAAt(40, 40).A != 0 {
		t.Error("global mode should remove the enclosed dot")
	}
	tr := RemoveBackground(m, BGOptions{Mode: BGEdges, Tolerance: 10, Trim: true})
	if tr.Width() >= 80 {
		t.Errorf("trim should shrink, got %d", tr.Width())
	}
}

func TestSplit(t *testing.T) {
	m := Still(synth(300, 200), "png")
	tiles := Split(m, 2, 3, true)
	if len(tiles) != 6 {
		t.Fatalf("tiles: %d", len(tiles))
	}
	for _, tl := range tiles {
		if tl.Media.Width() != tl.Media.Height() {
			t.Errorf("tile %d,%d not square: %dx%d", tl.Row, tl.Col, tl.Media.Width(), tl.Media.Height())
		}
	}
	if PasteText("party", 2, 2) != ":party-1-1::party-1-2:\n:party-2-1::party-2-2:\n" {
		t.Error(PasteText("party", 2, 2))
	}
}

func TestOverlayAndCrop(t *testing.T) {
	base := synthGIF(6, 64, 64)
	over := Still(image.NewNRGBA(image.Rect(0, 0, 20, 20)), "png")
	for i := range over.First().Pix {
		over.First().Pix[i] = 255 // opaque white
	}
	out := Overlay(base, over, OverlayOptions{X: 40, Y: 40, ScalePct: 100, Opacity: 100, FrameFrom: 2, FrameTo: 3})
	if c := out.Frames[2].NRGBAAt(45, 45); c.R != 255 || c.G != 255 {
		t.Errorf("frame 2 should have overlay, got %v", c)
	}
	if c := out.Frames[0].NRGBAAt(45, 45); c.R == 255 && c.G == 255 && c.B == 255 {
		t.Errorf("frame 0 should be untouched")
	}
	cr := Crop(out, image.Rect(40, 40, 60, 60))
	if cr.Width() != 20 || len(cr.Frames) != 6 {
		t.Errorf("crop: %dx%d frames %d", cr.Width(), cr.Height(), len(cr.Frames))
	}
}

func TestOutputPath(t *testing.T) {
	p := OutputPath("/x/y/party-compressed.png", "cropped", ".png")
	if p != "/x/y/party-cropped.png" {
		t.Error(p)
	}
}

func TestOverlayKeyframes(t *testing.T) {
	var o OverlayOptions
	o.SetKey(Keyframe{Frame: 10, X: 100, Y: 0, ScalePct: 200})
	o.SetKey(Keyframe{Frame: 0, X: 0, Y: 0, ScalePct: 100})
	if o.Keys[0].Frame != 0 || o.Keys[1].Frame != 10 {
		t.Fatalf("keys not sorted: %+v", o.Keys)
	}
	if p := o.PoseAt(5); p.X != 50 || p.ScalePct != 150 {
		t.Fatalf("midpoint = %+v", p)
	}
	if p := o.PoseAt(-3); p.X != 0 {
		t.Fatalf("before first = %+v", p)
	}
	if p := o.PoseAt(99); p.X != 100 || p.ScalePct != 200 {
		t.Fatalf("after last = %+v", p)
	}
	o.SetKey(Keyframe{Frame: 10, X: 40, Y: 40, ScalePct: 100}) // replace
	if len(o.Keys) != 2 || o.Keys[1].X != 40 {
		t.Fatalf("replace failed: %+v", o.Keys)
	}
	o.DropKey(10)
	if len(o.Keys) != 1 || o.PoseAt(7).X != 0 {
		t.Fatalf("drop failed: %+v", o.Keys)
	}

	// A moving dot ends up where the keys say on each frame.
	base := &Media{Format: "gif", Loop: 0}
	for i := 0; i < 3; i++ {
		base.Frames = append(base.Frames, image.NewNRGBA(image.Rect(0, 0, 20, 20)))
		base.Delays = append(base.Delays, 5)
	}
	dot := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i := range dot.Pix {
		dot.Pix[i] = 255
	}
	over := &Media{Format: "png", Frames: []*image.NRGBA{dot}, Delays: []int{0}}
	mo := OverlayOptions{Opacity: 100, FrameTo: -1}
	mo.SetKey(Keyframe{Frame: 0, X: 0, Y: 0, ScalePct: 100})
	mo.SetKey(Keyframe{Frame: 2, X: 10, Y: 10, ScalePct: 100})
	out := Overlay(base, over, mo)
	if out.Frames[0].NRGBAAt(0, 0).A != 255 || out.Frames[1].NRGBAAt(5, 5).A != 255 || out.Frames[2].NRGBAAt(10, 10).A != 255 {
		t.Fatal("dot did not follow the keyframes")
	}
	if out.Frames[1].NRGBAAt(0, 0).A != 0 {
		t.Fatal("dot painted at the wrong place on frame 1")
	}
}

// A transparent-background GIF whose subject moves must round-trip exactly:
// pixels that become transparent have to be erased, not left behind.
func TestGIFTransparentMotionRoundTrip(t *testing.T) {
	m := &Media{Format: "gif"}
	for i := 0; i < 6; i++ {
		f := image.NewNRGBA(image.Rect(0, 0, 40, 20))
		x0 := i * 6
		for y := 4; y < 12; y++ {
			for x := x0; x < x0+8 && x < 40; x++ {
				f.SetNRGBA(x, y, color.NRGBA{200, 40, 90, 255})
			}
		}
		if i == 3 { // a frame where the subject vanishes entirely
			f = image.NewNRGBA(image.Rect(0, 0, 40, 20))
		}
		m.Frames = append(m.Frames, f)
		m.Delays = append(m.Delays, 5)
	}
	for _, opt := range []bool{true, false} {
		e, err := EncodeGIF(m, GIFOptions{MaxColors: 256, Optimize: opt})
		if err != nil {
			t.Fatal(err)
		}
		back, err := Decode(e.Data)
		if err != nil {
			t.Fatal(err)
		}
		if len(back.Frames) != len(m.Frames) {
			t.Fatalf("optimize=%v: %d frames, want %d", opt, len(back.Frames), len(m.Frames))
		}
		for i := range m.Frames {
			for j := 3; j < len(m.Frames[i].Pix); j += 4 {
				wantA, gotA := m.Frames[i].Pix[j] >= AlphaCutoff, back.Frames[i].Pix[j] >= AlphaCutoff
				if wantA != gotA {
					t.Fatalf("optimize=%v: frame %d pixel %d alpha mismatch (want visible=%v)", opt, i, j/4, wantA)
				}
			}
		}
	}
}

func TestOverlayAnimatedOnStill(t *testing.T) {
	still := &Media{Format: "png", Frames: []*image.NRGBA{image.NewNRGBA(image.Rect(0, 0, 10, 10))}, Delays: []int{0}}
	over := &Media{Format: "gif", Loop: 0}
	for i := 0; i < 4; i++ {
		f := image.NewNRGBA(image.Rect(0, 0, 2, 2))
		f.SetNRGBA(i%2, i/2, color.NRGBA{255, 0, 0, 255})
		over.Frames = append(over.Frames, f)
		over.Delays = append(over.Delays, 7)
	}
	out := Overlay(still, over, OverlayOptions{X: 3, Y: 3, ScalePct: 100, Opacity: 100, FrameTo: -1, Animate: true})
	if len(out.Frames) != 4 || !out.Animated() || out.Delays[2] != 7 {
		t.Fatalf("expected a 4-frame gif, got %d frames", len(out.Frames))
	}
	if out.Frames[0].NRGBAAt(3, 3).A != 255 || out.Frames[3].NRGBAAt(4, 4).A != 255 || out.Frames[3].NRGBAAt(3, 3).A != 0 {
		t.Fatal("overlay frames not cycled onto the still")
	}
	// Without animate the still stays a still.
	if o2 := Overlay(still, over, OverlayOptions{ScalePct: 100, Opacity: 100, FrameTo: -1}); len(o2.Frames) != 1 {
		t.Fatal("still should stay still without animate")
	}
}
