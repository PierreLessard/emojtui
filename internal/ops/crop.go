package ops

import "image"

// Crop cuts rect (in canvas pixels) out of every frame.
func Crop(m *Media, rect image.Rectangle) *Media {
	rect = rect.Intersect(m.Bounds())
	if rect.Empty() {
		return m.Clone()
	}
	return m.Map(func(f *image.NRGBA) *image.NRGBA {
		dst := image.NewNRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
		for y := 0; y < rect.Dy(); y++ {
			si := f.PixOffset(rect.Min.X, rect.Min.Y+y)
			di := dst.PixOffset(0, y)
			copy(dst.Pix[di:di+rect.Dx()*4], f.Pix[si:si+rect.Dx()*4])
		}
		return dst
	})
}

// CenterSquare returns the largest centred square within the canvas.
func CenterSquare(m *Media) image.Rectangle {
	w, h := m.Width(), m.Height()
	side := minInt(w, h)
	x, y := (w-side)/2, (h-side)/2
	return image.Rect(x, y, x+side, y+side)
}

// SplitResult is one tile of a mega emoji.
type Tile struct {
	Row, Col int
	Media    *Media
}

// Split cuts the media into rows×cols tiles. With padSquare, the canvas is
// first padded so every tile is square (so the grid lines up in Slack).
func Split(m *Media, rows, cols int, padSquare bool) []Tile {
	rows, cols = maxInt(rows, 1), maxInt(cols, 1)
	src := m
	if padSquare {
		// pad so that (w/cols) == (h/rows)
		cell := maxInt((m.Width()+cols-1)/cols, (m.Height()+rows-1)/rows)
		W, H := cell*cols, cell*rows
		if W != m.Width() || H != m.Height() {
			src = m.Map(func(f *image.NRGBA) *image.NRGBA {
				dst := image.NewNRGBA(image.Rect(0, 0, W, H))
				blit(dst, f, image.Pt((W-m.Width())/2, (H-m.Height())/2))
				return dst
			})
		}
	}
	w, h := src.Width(), src.Height()
	var tiles []Tile
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			x0, x1 := c*w/cols, (c+1)*w/cols
			y0, y1 := r*h/rows, (r+1)*h/rows
			tiles = append(tiles, Tile{Row: r, Col: c, Media: Crop(src, image.Rect(x0, y0, x1, y1))})
		}
	}
	return tiles
}

// TileName returns the emoji short name for a tile, e.g. "party-2-1".
func TileName(base string, row, col int) string {
	return base + "-" + itoa(row+1) + "-" + itoa(col+1)
}

// PasteText builds the text to paste in Slack: one line per row of
// :name-r-c: codes.
func PasteText(base string, rows, cols int) string {
	s := ""
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			s += ":" + TileName(base, r, c) + ":"
		}
		s += "\n"
	}
	return s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
