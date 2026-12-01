package ops

import (
	"errors"
	"fmt"
	"image"
)

// CompressOptions control the search for a Slack-sized encoding.
type CompressOptions struct {
	Budget    int64  // target max bytes (default SlackMaxBytes)
	MaxDim    int    // longest side (default SlackMaxDim)
	MinDim    int    // never shrink below this (default 32)
	Format    string // "auto", "png", "jpeg", "gif"
	Dither    bool
	MaxColors int  // GIF/paletted ceiling (default 256)
	NoShrink  bool // forbid downscaling below MaxDim
	NoDrop    bool // forbid dropping GIF frames
	Speed     int  // GIF playback speed percent (100 = unchanged)
}

// Step is one attempt reported during compression.
type Step struct {
	Label string
	Bytes int64
	OK    bool
}

// CompressResult is the best encoding found.
type CompressResult struct {
	Encoded *Encoded
	Steps   []Step
	Media   *Media // the media that produced Encoded (post resize/drop)
}

func (o *CompressOptions) defaults() {
	if o.Budget <= 0 {
		o.Budget = SlackMaxBytes
	}
	if o.MaxDim <= 0 {
		o.MaxDim = SlackMaxDim
	}
	if o.MinDim <= 0 {
		o.MinDim = 32
	}
	if o.Format == "" {
		o.Format = "auto"
	}
	if o.MaxColors <= 0 {
		o.MaxColors = 256
	}
	if o.Speed <= 0 {
		o.Speed = 100
	}
}

// Compress searches progressively more aggressive encodings until one fits
// the budget. report (optional) is called after every attempt.
func Compress(m *Media, opts CompressOptions, report func(Step)) (*CompressResult, error) {
	opts.defaults()
	res := &CompressResult{}
	try := func(label string, media *Media, enc func() (*Encoded, error)) (*Encoded, bool) {
		e, err := enc()
		if err != nil {
			return nil, false
		}
		s := Step{Label: label, Bytes: int64(len(e.Data)), OK: int64(len(e.Data)) <= opts.Budget}
		res.Steps = append(res.Steps, s)
		if report != nil {
			report(s)
		}
		if res.Encoded == nil || len(e.Data) < len(res.Encoded.Data) {
			res.Encoded, res.Media = e, media
		}
		return e, s.OK
	}

	dims := dimLadder(m.Width(), m.Height(), opts)
	if m.Animated() || opts.Format == "gif" {
		if opts.Speed != 100 {
			m = Retime(m, opts.Speed)
		}
		drops := []int{1, 2, 3}
		if opts.NoDrop {
			drops = []int{1}
		}
		colors := []int{}
		for _, c := range []int{256, 128, 64, 32, 16} {
			if c <= opts.MaxColors {
				colors = append(colors, c)
			}
		}
		for _, dim := range dims {
			scaled := Fit(m, dim)
			for _, drop := range drops {
				media := scaled
				if drop > 1 {
					media = DropFrames(scaled, drop)
				}
				for _, c := range colors {
					label := fmt.Sprintf("GIF %dpx · %d colours", dim, c)
					if drop > 1 {
						label += fmt.Sprintf(" · every %s frame", ordinal(drop))
					}
					if _, ok := try(label, media, func() (*Encoded, error) {
						return EncodeGIF(media, GIFOptions{MaxColors: c, Dither: opts.Dither, Optimize: true})
					}); ok {
						return res, nil
					}
				}
			}
		}
		return res, errors.New("could not fit under budget; best effort kept")
	}

	opaque := !m.HasAlpha()
	for _, dim := range dims {
		scaled := Fit(m, dim)
		if opts.Format == "auto" || opts.Format == "png" {
			if _, ok := try(fmt.Sprintf("PNG %dpx · full colour", dim), scaled, func() (*Encoded, error) { return EncodePNG(scaled) }); ok {
				return res, nil
			}
			for _, c := range []int{256, 128, 64, 32} {
				if c > opts.MaxColors {
					continue
				}
				if _, ok := try(fmt.Sprintf("PNG %dpx · %d colours", dim, c), scaled, func() (*Encoded, error) {
					return EncodePNGPaletted(scaled, c, opts.Dither)
				}); ok {
					return res, nil
				}
			}
		}
		if (opts.Format == "jpeg") || (opts.Format == "auto" && opaque) {
			for _, q := range []int{90, 80, 70, 60} {
				if _, ok := try(fmt.Sprintf("JPEG %dpx · quality %d", dim, q), scaled, func() (*Encoded, error) { return EncodeJPEG(scaled, q) }); ok {
					return res, nil
				}
			}
		}
	}
	return res, errors.New("could not fit under budget; best effort kept")
}

func dimLadder(w, h int, opts CompressOptions) []int {
	longest := maxInt(w, h)
	first := minInt(longest, opts.MaxDim)
	dims := []int{first}
	if opts.NoShrink {
		return dims
	}
	for _, d := range []int{112, 96, 80, 64, 48, 32} {
		if d < first && d >= opts.MinDim {
			dims = append(dims, d)
		}
	}
	return dims
}

// DropFrames keeps every nth frame and folds the dropped delays into the
// kept ones so the animation runs at the same wall-clock speed.
func DropFrames(m *Media, n int) *Media {
	if n <= 1 || len(m.Frames) <= 2 {
		return m.Clone()
	}
	out := &Media{Path: m.Path, Format: m.Format, Loop: m.Loop}
	for i := 0; i < len(m.Frames); i += n {
		out.Frames = append(out.Frames, cloneNRGBA(m.Frames[i]))
		d := 0
		for j := i; j < i+n && j < len(m.Delays); j++ {
			d += m.Delays[j]
		}
		out.Delays = append(out.Delays, d)
	}
	return out
}

// Retime scales playback speed: 200 = twice as fast, 50 = half speed.
func Retime(m *Media, percent int) *Media {
	out := m.Clone()
	if percent <= 0 || percent == 100 {
		return out
	}
	for i := range out.Delays {
		d := out.Delays[i] * 100 / percent
		if d < 2 {
			d = 2
		}
		out.Delays[i] = d
	}
	return out
}

// Trim crops every frame to the union bounding box of visible pixels.
func Trim(m *Media) *Media {
	b := image.Rectangle{Min: image.Pt(m.Width(), m.Height()), Max: image.Pt(0, 0)}
	for _, f := range m.Frames {
		r := f.Bounds()
		for y := 0; y < r.Dy(); y++ {
			for x := 0; x < r.Dx(); x++ {
				if f.Pix[f.PixOffset(x, y)+3] >= 8 {
					if x < b.Min.X {
						b.Min.X = x
					}
					if y < b.Min.Y {
						b.Min.Y = y
					}
					if x+1 > b.Max.X {
						b.Max.X = x + 1
					}
					if y+1 > b.Max.Y {
						b.Max.Y = y + 1
					}
				}
			}
		}
	}
	if b.Empty() {
		return m.Clone()
	}
	return Crop(m, b)
}

func ordinal(n int) string {
	switch n {
	case 2:
		return "2nd"
	case 3:
		return "3rd"
	default:
		return fmt.Sprintf("%dth", n)
	}
}
