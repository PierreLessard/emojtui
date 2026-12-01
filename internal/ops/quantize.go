package ops

import (
	"image"
	"image/color"
	"sort"
)

// AlphaCutoff: pixels with alpha below this are treated as transparent in
// paletted output (GIF has 1-bit alpha).
const AlphaCutoff = 128

// Quantize builds a palette of at most maxColors opaque colours via median
// cut over the given frames. Pixels are sampled when there are many.
func Quantize(frames []*image.NRGBA, maxColors int) []color.NRGBA {
	if maxColors < 2 {
		maxColors = 2
	}
	// Collect unique opaque colours (with counts) so median cut sees
	// the colour distribution rather than raw pixel volume.
	counts := map[uint32]int{}
	total := 0
	for _, f := range frames {
		total += len(f.Pix) / 4
	}
	step := 1
	if total > 400_000 {
		step = total / 400_000
	}
	n := 0
	for _, f := range frames {
		for i := 0; i+3 < len(f.Pix); i += 4 {
			n++
			if n%step != 0 {
				continue
			}
			if f.Pix[i+3] < AlphaCutoff {
				continue
			}
			key := uint32(f.Pix[i])<<16 | uint32(f.Pix[i+1])<<8 | uint32(f.Pix[i+2])
			counts[key]++
		}
	}
	if len(counts) == 0 {
		return []color.NRGBA{{0, 0, 0, 255}}
	}
	type entry struct {
		c   [3]int
		cnt int
	}
	entries := make([]entry, 0, len(counts))
	for k, cnt := range counts {
		entries = append(entries, entry{[3]int{int(k >> 16), int(k >> 8 & 255), int(k & 255)}, cnt})
	}
	if len(entries) <= maxColors {
		pal := make([]color.NRGBA, 0, len(entries))
		for _, e := range entries {
			pal = append(pal, color.NRGBA{uint8(e.c[0]), uint8(e.c[1]), uint8(e.c[2]), 255})
		}
		sort.Slice(pal, func(i, j int) bool { return lum(pal[i]) < lum(pal[j]) })
		return pal
	}

	type box struct {
		items []entry
	}
	boxes := []box{{entries}}
	for len(boxes) < maxColors {
		// pick the box with the largest channel range (weighted by population)
		best, bestScore, bestCh := -1, -1, 0
		for i, b := range boxes {
			if len(b.items) < 2 {
				continue
			}
			lo, hi := [3]int{255, 255, 255}, [3]int{0, 0, 0}
			for _, e := range b.items {
				for ch := 0; ch < 3; ch++ {
					lo[ch] = minInt(lo[ch], e.c[ch])
					hi[ch] = maxInt(hi[ch], e.c[ch])
				}
			}
			for ch := 0; ch < 3; ch++ {
				r := hi[ch] - lo[ch]
				if ch == 1 {
					r = r * 3 / 2 // eyes are more sensitive to green
				}
				if r > bestScore {
					best, bestScore, bestCh = i, r, ch
				}
			}
		}
		if best < 0 || bestScore == 0 {
			break
		}
		b := boxes[best]
		ch := bestCh
		sort.Slice(b.items, func(i, j int) bool { return b.items[i].c[ch] < b.items[j].c[ch] })
		// split at the population median
		half, acc := 0, 0
		totalCnt := 0
		for _, e := range b.items {
			totalCnt += e.cnt
		}
		for i, e := range b.items {
			acc += e.cnt
			if acc*2 >= totalCnt {
				half = i + 1
				break
			}
		}
		if half <= 0 || half >= len(b.items) {
			half = len(b.items) / 2
		}
		boxes[best] = box{b.items[:half]}
		boxes = append(boxes, box{b.items[half:]})
	}
	pal := make([]color.NRGBA, 0, len(boxes))
	for _, b := range boxes {
		var sum [3]int
		cnt := 0
		for _, e := range b.items {
			for ch := 0; ch < 3; ch++ {
				sum[ch] += e.c[ch] * e.cnt
			}
			cnt += e.cnt
		}
		if cnt == 0 {
			continue
		}
		pal = append(pal, color.NRGBA{uint8(sum[0] / cnt), uint8(sum[1] / cnt), uint8(sum[2] / cnt), 255})
	}
	sort.Slice(pal, func(i, j int) bool { return lum(pal[i]) < lum(pal[j]) })
	return pal
}

func lum(c color.NRGBA) int { return int(c.R)*299 + int(c.G)*587 + int(c.B)*114 }

// paletteMapper maps colours to palette indices with a lookup cache.
type paletteMapper struct {
	pal   color.Palette
	cache map[uint32]uint8
}

func newMapper(pal []color.NRGBA) *paletteMapper {
	p := make(color.Palette, len(pal))
	for i, c := range pal {
		p[i] = c
	}
	return &paletteMapper{pal: p, cache: make(map[uint32]uint8, 4096)}
}

func (pm *paletteMapper) index(r, g, b uint8) uint8 {
	key := uint32(r)<<16 | uint32(g)<<8 | uint32(b)
	if idx, ok := pm.cache[key]; ok {
		return idx
	}
	best, bestD := 0, int(^uint(0)>>1)
	for i, pc := range pm.pal {
		c := pc.(color.NRGBA)
		dr, dg, db := int(c.R)-int(r), int(c.G)-int(g), int(c.B)-int(b)
		d := dr*dr*2 + dg*dg*4 + db*db*3
		if d < bestD {
			best, bestD = i, d
			if d == 0 {
				break
			}
		}
	}
	pm.cache[key] = uint8(best)
	return uint8(best)
}

// ToPaletted converts a frame to a paletted image using pal, with index
// transIdx used for transparent pixels. If dither is set, Floyd–Steinberg
// error diffusion is applied to opaque pixels.
func ToPaletted(f *image.NRGBA, pal []color.NRGBA, transIdx int, dither bool) *image.Paletted {
	b := f.Bounds()
	w, h := b.Dx(), b.Dy()
	full := make(color.Palette, len(pal), len(pal)+1)
	for i, c := range pal {
		full[i] = c
	}
	if transIdx >= 0 {
		full = append(full, color.NRGBA{0, 0, 0, 0})
	}
	dst := image.NewPaletted(image.Rect(0, 0, w, h), full)
	pm := newMapper(pal)
	if !dither {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				i := f.PixOffset(b.Min.X+x, b.Min.Y+y)
				if f.Pix[i+3] < AlphaCutoff {
					dst.Pix[y*w+x] = uint8(transIdx)
					continue
				}
				dst.Pix[y*w+x] = pm.index(f.Pix[i], f.Pix[i+1], f.Pix[i+2])
			}
		}
		return dst
	}
	// Floyd–Steinberg on a float error buffer
	errBuf := make([][3]float32, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := f.PixOffset(b.Min.X+x, b.Min.Y+y)
			if f.Pix[i+3] < AlphaCutoff {
				dst.Pix[y*w+x] = uint8(transIdx)
				continue
			}
			e := errBuf[y*w+x]
			r := clampF(float32(f.Pix[i]) + e[0])
			g := clampF(float32(f.Pix[i+1]) + e[1])
			bl := clampF(float32(f.Pix[i+2]) + e[2])
			idx := pm.index(uint8(r), uint8(g), uint8(bl))
			dst.Pix[y*w+x] = idx
			pc := pal[idx]
			er, eg, eb := r-float32(pc.R), g-float32(pc.G), bl-float32(pc.B)
			spread := func(dx, dy int, k float32) {
				nx, ny := x+dx, y+dy
				if nx < 0 || nx >= w || ny >= h {
					return
				}
				ni := f.PixOffset(b.Min.X+nx, b.Min.Y+ny)
				if f.Pix[ni+3] < AlphaCutoff {
					return
				}
				e := &errBuf[ny*w+nx]
				e[0] += er * k
				e[1] += eg * k
				e[2] += eb * k
			}
			spread(1, 0, 7.0/16)
			spread(-1, 1, 3.0/16)
			spread(0, 1, 5.0/16)
			spread(1, 1, 1.0/16)
		}
	}
	return dst
}

func clampF(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}
