package ops

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/gen2brain/avif"
	_ "golang.org/x/image/webp"
)

// SupportedExt reports whether a filename has an extension emojtui can open.
func SupportedExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif":
		return true
	}
	return false
}

// Load decodes a PNG, JPEG, WebP or (animated) GIF from disk.
func Load(path string) (*Media, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m, err := Decode(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	m.Path = path
	m.Size = int64(len(data))
	return m, nil
}

// Decode decodes image bytes of any supported format.
func Decode(data []byte) (*Media, error) {
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("not a supported image (%v)", err)
	}
	if format == "gif" {
		g, err := gif.DecodeAll(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return fromGIF(g), nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return &Media{Format: format, Frames: []*image.NRGBA{toNRGBA(img)}}, nil
}

// fromGIF composites every GIF frame onto a full canvas, honouring the
// per-frame disposal method, so callers never have to think about it.
func fromGIF(g *gif.GIF) *Media {
	w, h := g.Config.Width, g.Config.Height
	if w == 0 || h == 0 {
		b := g.Image[0].Bounds()
		w, h = b.Max.X, b.Max.Y
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, w, h))
	m := &Media{Format: "gif", Loop: g.LoopCount}
	for i, fr := range g.Image {
		var before *image.NRGBA
		disposal := byte(gif.DisposalNone)
		if i < len(g.Disposal) {
			disposal = g.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			before = cloneNRGBA(canvas)
		}
		draw.Draw(canvas, fr.Bounds(), fr, fr.Bounds().Min, draw.Over)
		m.Frames = append(m.Frames, cloneNRGBA(canvas))
		delay := 10
		if i < len(g.Delay) {
			delay = g.Delay[i]
		}
		if delay <= 1 {
			delay = 10 // browsers clamp near-zero delays to 100 ms
		}
		m.Delays = append(m.Delays, delay)
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, fr.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			canvas = before
		}
	}
	return m
}
