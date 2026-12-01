package ops

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
)

// BGMode selects how background pixels are found.
type BGMode int

const (
	// BGEdges flood-fills from the image border: only background that
	// touches the outside is removed, so enclosed areas of the same colour
	// (eyes, highlights) survive.
	BGEdges BGMode = iota
	// BGGlobal removes every pixel close to the key colour, anywhere.
	BGGlobal
)

func (m BGMode) String() string {
	if m == BGGlobal {
		return "everywhere"
	}
	return "from edges"
}

// BGOptions configure background removal.
type BGOptions struct {
	Mode      BGMode
	Key       *color.NRGBA // key colour; nil = auto-detect from corners
	Tolerance int          // 0..100, how far a pixel may be from Key and still count
	Soft      bool         // feather the edge instead of a hard cut
	Trim      bool         // crop to the remaining content afterwards
}

// DetectKey guesses the background colour by voting among the border pixels.
func DetectKey(f *image.NRGBA) color.NRGBA {
	b := f.Bounds()
	w, h := b.Dx(), b.Dy()
	counts := map[uint32]int{}
	var colors = map[uint32]color.NRGBA{}
	vote := func(x, y int) {
		c := f.NRGBAAt(b.Min.X+x, b.Min.Y+y)
		if c.A < AlphaCutoff {
			return
		}
		// bucket to 4-bit per channel so near-identical shades agree
		k := uint32(c.R>>4)<<8 | uint32(c.G>>4)<<4 | uint32(c.B>>4)
		counts[k]++
		if _, ok := colors[k]; !ok {
			colors[k] = c
		}
	}
	for x := 0; x < w; x++ {
		vote(x, 0)
		vote(x, h-1)
	}
	for y := 0; y < h; y++ {
		vote(0, y)
		vote(w-1, y)
	}
	best, bestN := uint32(0), -1
	for k, n := range counts {
		if n > bestN {
			best, bestN = k, n
		}
	}
	if bestN < 0 {
		return color.NRGBA{255, 255, 255, 255}
	}
	return colors[best]
}

// ParseHex parses "#RRGGBB" or "RRGGBB".
func ParseHex(s string) (color.NRGBA, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return color.NRGBA{}, fmt.Errorf("want #RRGGBB, got %q", s)
	}
	var r, g, b uint8
	if _, err := fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b); err != nil {
		return color.NRGBA{}, fmt.Errorf("want #RRGGBB, got %q", s)
	}
	return color.NRGBA{r, g, b, 255}, nil
}

// Hex formats a colour as #RRGGBB.
func Hex(c color.NRGBA) string { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }

// colourDistance returns 0..100 distance between two colours.
func colourDistance(a, b color.NRGBA) float64 {
	dr, dg, db := float64(a.R)-float64(b.R), float64(a.G)-float64(b.G), float64(a.B)-float64(b.B)
	return math.Sqrt(dr*dr+dg*dg+db*db) / 441.67 * 100
}

// RemoveBackground makes background pixels transparent in every frame.
func RemoveBackground(m *Media, o BGOptions) *Media {
	key := o.Key
	if key == nil {
		k := DetectKey(m.First())
		key = &k
	}
	tol := float64(clamp(o.Tolerance, 0, 100))
	out := m.Map(func(f *image.NRGBA) *image.NRGBA {
		return removeFrame(f, *key, tol, o.Mode, o.Soft)
	})
	if o.Trim {
		out = Trim(out)
	}
	return out
}

func removeFrame(f *image.NRGBA, key color.NRGBA, tol float64, mode BGMode, soft bool) *image.NRGBA {
	b := f.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := cloneNRGBA(f)
	// alpha multiplier per pixel: 1 keep, 0 remove, in between for soft edges
	factor := func(c color.NRGBA) float64 {
		d := colourDistance(c, key)
		if d <= tol {
			return 0
		}
		if soft {
			edge := tol * 0.5
			if edge < 4 {
				edge = 4
			}
			if d < tol+edge {
				return (d - tol) / edge
			}
		}
		return 1
	}
	apply := func(x, y int, k float64) {
		i := dst.PixOffset(x, y)
		dst.Pix[i+3] = uint8(float64(dst.Pix[i+3]) * k)
	}
	if mode == BGGlobal {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				c := f.NRGBAAt(x, y)
				if c.A == 0 {
					continue
				}
				if k := factor(c); k < 1 {
					apply(x, y, k)
				}
			}
		}
		return dst
	}
	// Edge mode: BFS from the border over pixels that match the key.
	visited := make([]bool, w*h)
	queue := make([]int, 0, w*2+h*2)
	push := func(x, y int) {
		idx := y*w + x
		if visited[idx] {
			return
		}
		c := f.NRGBAAt(x, y)
		if c.A < AlphaCutoff || colourDistance(c, key) <= tol {
			visited[idx] = true
			queue = append(queue, idx)
		}
	}
	for x := 0; x < w; x++ {
		push(x, 0)
		push(x, h-1)
	}
	for y := 0; y < h; y++ {
		push(0, y)
		push(w-1, y)
	}
	for len(queue) > 0 {
		idx := queue[0]
		queue = queue[1:]
		x, y := idx%w, idx/w
		apply(x, y, 0)
		if x > 0 {
			push(x-1, y)
		}
		if x < w-1 {
			push(x+1, y)
		}
		if y > 0 {
			push(x, y-1)
		}
		if y < h-1 {
			push(x, y+1)
		}
	}
	if soft {
		// feather pixels adjacent to the removed region
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if visited[y*w+x] {
					continue
				}
				near := (x > 0 && visited[y*w+x-1]) || (x < w-1 && visited[y*w+x+1]) ||
					(y > 0 && visited[(y-1)*w+x]) || (y < h-1 && visited[(y+1)*w+x])
				if near {
					if k := factor(f.NRGBAAt(x, y)); k < 1 {
						apply(x, y, k)
					}
				}
			}
		}
	}
	return dst
}
