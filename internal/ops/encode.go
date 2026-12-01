package ops

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// Encoded is the result of encoding a Media.
type Encoded struct {
	Data   []byte
	Format string // "png", "jpeg", "gif"
	Width  int
	Height int
	Frames int
	Colors int // palette size for paletted output, 0 otherwise
}

// Ext returns the file extension for the encoded format.
func (e *Encoded) Ext() string {
	switch e.Format {
	case "jpeg":
		return ".jpg"
	default:
		return "." + e.Format
	}
}

// EncodePNG encodes the first frame as a full-colour PNG.
func EncodePNG(m *Media) (*Encoded, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, m.First()); err != nil {
		return nil, err
	}
	return &Encoded{Data: buf.Bytes(), Format: "png", Width: m.Width(), Height: m.Height(), Frames: 1}, nil
}

// EncodePNGPaletted encodes the first frame as a paletted PNG with at most
// maxColors colours (plus transparency).
func EncodePNGPaletted(m *Media, maxColors int, dither bool) (*Encoded, error) {
	f := m.First()
	pal := Quantize(m.Frames[:1], maxColors)
	trans := -1
	if hasTransparent(f) {
		trans = len(pal)
	}
	p := ToPaletted(f, pal, trans, dither)
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, p); err != nil {
		return nil, err
	}
	return &Encoded{Data: buf.Bytes(), Format: "png", Width: m.Width(), Height: m.Height(), Frames: 1, Colors: len(pal)}, nil
}

// EncodeJPEG encodes the first frame as JPEG (transparency is flattened to white).
func EncodeJPEG(m *Media, quality int) (*Encoded, error) {
	f := m.First()
	b := f.Bounds()
	rgb := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := f.NRGBAAt(x, y)
			a := int(c.A)
			rgb.SetRGBA(x, y, color.RGBA{
				uint8((int(c.R)*a + 255*(255-a)) / 255),
				uint8((int(c.G)*a + 255*(255-a)) / 255),
				uint8((int(c.B)*a + 255*(255-a)) / 255),
				255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, rgb, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return &Encoded{Data: buf.Bytes(), Format: "jpeg", Width: m.Width(), Height: m.Height(), Frames: 1}, nil
}

// GIFOptions tune the GIF encoder.
type GIFOptions struct {
	MaxColors int  // 2..256, default 256
	Dither    bool // Floyd–Steinberg
	Optimize  bool // inter-frame diffing + bounding boxes (default on via EncodeGIF)
}

// EncodeGIF encodes all frames as an animated GIF with a single global
// palette. Unchanged pixels between frames are made transparent and each
// frame is cropped to its changed bounding box, which is where most of the
// savings come from.
func EncodeGIF(m *Media, opts GIFOptions) (*Encoded, error) {
	if opts.MaxColors <= 0 || opts.MaxColors > 256 {
		opts.MaxColors = 256
	}
	anyTrans := false
	for _, f := range m.Frames {
		if hasTransparent(f) {
			anyTrans = true
			break
		}
	}
	maxColors := opts.MaxColors
	needTrans := anyTrans || (opts.Optimize && len(m.Frames) > 1)
	if needTrans {
		maxColors-- // reserve one index for transparency
	}
	pal := Quantize(m.Frames, maxColors)
	transIdx := -1
	if needTrans {
		transIdx = len(pal)
	}
	w, h := m.Width(), m.Height()

	g := &gif.GIF{LoopCount: m.Loop, Config: image.Config{Width: w, Height: h}}
	var prev *image.Paletted
	for i, f := range m.Frames {
		full := ToPaletted(f, pal, transIdx, opts.Dither)
		delay := 10
		if i < len(m.Delays) {
			delay = m.Delays[i]
		}
		if !opts.Optimize || prev == nil {
			g.Image = append(g.Image, full)
			g.Delay = append(g.Delay, delay)
			g.Disposal = append(g.Disposal, gif.DisposalNone)
			prev = full
			continue
		}
		// Does any pixel go from visible to transparent? Then the previous
		// frame must be cleared before drawing, and we draw this frame fully.
		needsClear := false
		for j := range full.Pix {
			if full.Pix[j] == uint8(transIdx) && prev.Pix[j] != uint8(transIdx) {
				needsClear = true
				break
			}
		}
		if needsClear {
			g.Disposal[len(g.Disposal)-1] = gif.DisposalBackground
			g.Image = append(g.Image, full)
			g.Delay = append(g.Delay, delay)
			g.Disposal = append(g.Disposal, gif.DisposalNone)
			prev = full
			continue
		}
		// Diff against previous: identical pixels become transparent.
		diff := image.NewPaletted(full.Rect, full.Palette)
		minX, minY, maxX, maxY := w, h, -1, -1
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				j := y*w + x
				if full.Pix[j] == prev.Pix[j] {
					diff.Pix[j] = uint8(transIdx)
					continue
				}
				diff.Pix[j] = full.Pix[j]
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
		if maxX < 0 {
			// Nothing changed: extend previous frame's delay instead of
			// emitting an empty frame.
			g.Delay[len(g.Delay)-1] += delay
			continue
		}
		sub := diff.SubImage(image.Rect(minX, minY, maxX+1, maxY+1)).(*image.Paletted)
		g.Image = append(g.Image, sub)
		g.Delay = append(g.Delay, delay)
		g.Disposal = append(g.Disposal, gif.DisposalNone)
		prev = full
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		return nil, err
	}
	return &Encoded{Data: buf.Bytes(), Format: "gif", Width: w, Height: h, Frames: len(g.Image), Colors: len(pal)}, nil
}

func hasTransparent(f *image.NRGBA) bool {
	for i := 3; i < len(f.Pix); i += 4 {
		if f.Pix[i] < AlphaCutoff {
			return true
		}
	}
	return false
}

// Encode picks the natural encoding for the media: GIF if animated, else PNG.
func Encode(m *Media) (*Encoded, error) {
	if m.Animated() {
		return EncodeGIF(m, GIFOptions{MaxColors: 256, Optimize: true})
	}
	return EncodePNG(m)
}

// OutputPath builds "<dir>/<base>-<tag><ext>" next to the input, never
// overwriting an existing file (adds -2, -3, ...).
func OutputPath(input, tag, ext string) string {
	dir := filepath.Dir(input)
	base := strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
	// strip a previous moji tag so chains don't grow forever
	for _, t := range []string{"-compressed", "-cropped", "-overlay", "-nobg", "-squeezed", "-trimmed"} {
		base = strings.TrimSuffix(base, t)
	}
	name := base + "-" + tag
	candidate := filepath.Join(dir, name+ext)
	for n := 2; ; n++ {
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
		candidate = filepath.Join(dir, fmt.Sprintf("%s-%d%s", name, n, ext))
	}
}

// WriteFile writes data to path, creating parent directories.
func WriteFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
