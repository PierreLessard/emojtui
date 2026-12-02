// Package ops holds every image operation emojtui performs. It is pure: no
// terminal, no UI, just images in and images out, so it can be tested and
// reused from a CLI.
package ops

import (
	"image"
	"image/color"
)

// Media is a decoded image: one frame for a still, many for a GIF.
// Every frame is a full-canvas NRGBA image (GIF disposal already applied).
type Media struct {
	Path   string
	Format string // "png", "jpeg", "gif", "webp"
	Frames []*image.NRGBA
	Delays []int // per-frame delay in 1/100 s (GIF only, else empty)
	Loop   int   // GIF loop count, 0 = forever
	Size   int64 // encoded size on disk, if known
}

// Animated reports whether the media has more than one frame.
func (m *Media) Animated() bool { return len(m.Frames) > 1 }

// First returns the first frame.
func (m *Media) First() *image.NRGBA { return m.Frames[0] }

// Width of the canvas in pixels.
func (m *Media) Width() int { return m.First().Bounds().Dx() }

// Height of the canvas in pixels.
func (m *Media) Height() int { return m.First().Bounds().Dy() }

// Bounds of the canvas.
func (m *Media) Bounds() image.Rectangle { return m.First().Bounds() }

// Duration of the animation in milliseconds (0 for stills).
func (m *Media) Duration() int {
	total := 0
	for _, d := range m.Delays {
		total += d * 10
	}
	return total
}

// Clone deep-copies the media.
func (m *Media) Clone() *Media {
	c := &Media{Path: m.Path, Format: m.Format, Loop: m.Loop, Size: m.Size}
	c.Frames = make([]*image.NRGBA, len(m.Frames))
	for i, f := range m.Frames {
		c.Frames[i] = cloneNRGBA(f)
	}
	c.Delays = append([]int(nil), m.Delays...)
	return c
}

// Map applies fn to every frame and returns a new Media with the same timing.
func (m *Media) Map(fn func(*image.NRGBA) *image.NRGBA) *Media {
	out := &Media{Path: m.Path, Format: m.Format, Loop: m.Loop}
	out.Frames = make([]*image.NRGBA, len(m.Frames))
	for i, f := range m.Frames {
		out.Frames[i] = fn(f)
	}
	out.Delays = append([]int(nil), m.Delays...)
	return out
}

// Still wraps a single frame as Media.
func Still(img *image.NRGBA, format string) *Media {
	return &Media{Format: format, Frames: []*image.NRGBA{img}}
}

// HasAlpha reports whether any pixel in any frame is not fully opaque.
func (m *Media) HasAlpha() bool {
	for _, f := range m.Frames {
		for i := 3; i < len(f.Pix); i += 4 {
			if f.Pix[i] != 255 {
				return true
			}
		}
	}
	return false
}

func cloneNRGBA(src *image.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	return dst
}

// toNRGBA converts any image into a zero-origin NRGBA.
func toNRGBA(src image.Image) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	if n, ok := src.(*image.NRGBA); ok && b.Min == (image.Point{}) {
		copy(dst.Pix, n.Pix)
		return dst
	}
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.SetNRGBA(x, y, color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
		}
	}
	return dst
}
