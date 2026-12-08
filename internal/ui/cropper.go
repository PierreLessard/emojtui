package ui

import (
	"fmt"
	"image"
	"image/color"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/emojtui/internal/ops"
	"github.com/PierreLessard/emojtui/internal/preview"
)

// cropper is the interactive crop screen. e / r turn the image first; the
// crop is cut from the turned image.
type cropper struct {
	st     *state
	src    *ops.Media // st.media turned by angle
	angle  int
	rect   image.Rectangle
	square bool
	step   int
	prev   *previewer // drives animation frame index
	scaled map[int]*image.NRGBA
	cols   int
	rows   int
}

func newCropper(st *state) *cropper {
	c := &cropper{st: st, src: st.media, step: 4, prev: newPreviewer(st.media), scaled: map[int]*image.NRGBA{}}
	c.rect = ops.CenterSquare(st.media)
	c.square = true
	return c
}

func (c *cropper) Title() string { return "crop" }
func (c *cropper) Init() tea.Cmd { return c.prev.play() }
func (c *cropper) Hints() []keyHint {
	return []keyHint{{"←↑↓→", "move"}, {"shift+←↑↓→", "resize"}, {"+/-", "grow/shrink"}, {"e/r", "rotate"}, {"s", "square"}, {"c", "centre"}, {"t", "auto-trim"}, {"f", "full"}, {"[ ]", "step"}, {"⏎", "apply"}, {"esc", "back"}}
}

func (c *cropper) clampRect() {
	b := c.src.Bounds()
	w, h := c.rect.Dx(), c.rect.Dy()
	w = clampI(w, 1, b.Dx())
	h = clampI(h, 1, b.Dy())
	if c.square {
		s := minI(w, h)
		w, h = s, s
	}
	x := clampI(c.rect.Min.X, 0, b.Dx()-w)
	y := clampI(c.rect.Min.Y, 0, b.Dy()-h)
	c.rect = image.Rect(x, y, x+w, y+h)
}

func clampI(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (c *cropper) Update(msg tea.Msg) (screen, tea.Cmd) {
	if cmd := c.prev.update(msg); cmd != nil {
		return c, cmd
	}
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return c, nil
	}
	s := c.step
	switch k.String() {
	case "esc", "q":
		return c, pop
	case "left", "h":
		c.rect = c.rect.Add(image.Pt(-s, 0))
	case "right", "l":
		c.rect = c.rect.Add(image.Pt(s, 0))
	case "up", "k":
		c.rect = c.rect.Add(image.Pt(0, -s))
	case "down", "j":
		c.rect = c.rect.Add(image.Pt(0, s))
	case "shift+left", "H":
		c.rect.Max.X -= s
		if c.square {
			c.rect.Max.Y -= s
		}
	case "shift+right", "L":
		c.rect.Max.X += s
		if c.square {
			c.rect.Max.Y += s
		}
	case "shift+up", "K":
		c.rect.Max.Y -= s
		if c.square {
			c.rect.Max.X -= s
		}
	case "shift+down", "J":
		c.rect.Max.Y += s
		if c.square {
			c.rect.Max.X += s
		}
	case "+", "=":
		c.rect = c.rect.Inset(-s)
	case "-", "_":
		c.rect = c.rect.Inset(s)
	case "r":
		return c, c.rotate(rotStep)
	case "e":
		return c, c.rotate(-rotStep)
	case "s":
		c.square = !c.square
	case "c":
		b := c.src.Bounds()
		w, h := c.rect.Dx(), c.rect.Dy()
		c.rect = image.Rect((b.Dx()-w)/2, (b.Dy()-h)/2, (b.Dx()-w)/2+w, (b.Dy()-h)/2+h)
	case "f":
		c.square = false
		c.rect = c.src.Bounds()
	case "t":
		c.square = false
		c.rect = contentBounds(c.src)
	case "[":
		if c.step > 1 {
			c.step /= 2
		}
	case "]":
		if c.step < 64 {
			c.step *= 2
		}
	case "enter":
		return c, c.apply()
	}
	c.clampRect()
	return c, nil
}

// rotate turns the source by d degrees, keeping the crop box's size and
// its centre relative to the canvas centre.
func (c *cropper) rotate(d int) tea.Cmd {
	ob := c.src.Bounds()
	c.angle = ((c.angle+d)%360 + 360) % 360
	c.src = ops.Rotate(c.st.media, c.angle)
	nb := c.src.Bounds()
	off := image.Pt((nb.Dx()-ob.Dx())/2, (nb.Dy()-ob.Dy())/2)
	c.rect = c.rect.Add(off)
	c.clampRect()
	c.scaled = map[int]*image.NRGBA{}
	return c.prev.set(c.src)
}

// contentBounds finds the union bbox of visible pixels across frames.
func contentBounds(m *ops.Media) image.Rectangle {
	b := image.Rectangle{Min: image.Pt(m.Width(), m.Height())}
	for _, f := range m.Frames {
		for y := 0; y < m.Height(); y++ {
			for x := 0; x < m.Width(); x++ {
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
		return m.Bounds()
	}
	return b
}

func (c *cropper) apply() tea.Cmd {
	st, rect, src := c.st, c.rect, c.src
	media := st.media
	op := opByID(opCrop)
	return push(newWork(st, op, func(report func(ops.Step)) (*jobResult, error) {
		out := ops.Crop(src, rect)
		e, err := ops.Encode(out)
		if err != nil {
			return nil, err
		}
		report(ops.Step{Label: fmt.Sprintf("crop %d×%d", rect.Dx(), rect.Dy()), Bytes: int64(len(e.Data)), OK: ops.CheckSlack(e).Fits})
		return &jobResult{op: op, before: media, after: out, encoded: e, outPath: ops.OutputPath(media.Path, "cropped", e.Ext())}, nil
	}))
}

func (c *cropper) View() string {
	w, h := c.st.width, c.st.bodyHeight()
	portrait := c.st.portrait()
	sideW := minI(36, w/3)
	mainW := w - sideW - 9
	rows := h - 6
	if portrait {
		sideW = w - 4
		mainW = w - 8
		rows = h - 16
	}
	if rows < 4 {
		rows = 4
	}
	if mainW != c.cols || rows != c.rows {
		c.cols, c.rows = mainW, rows
		c.scaled = map[int]*image.NRGBA{}
	}
	fi := c.prev.frame
	base, ok := c.scaled[fi]
	var scale float64
	if !ok {
		base, scale = preview.Fit(c.src.Frames[fi], mainW, rows)
		c.scaled[fi] = base
	} else {
		_, _, scale = preview.FitScale(c.src.Width(), c.src.Height(), mainW, rows)
		scale *= float64(base.Bounds().Dx()) / float64(maxI(1, int(float64(c.src.Width())*scale+0.5)))
	}
	img := image.NewNRGBA(base.Bounds())
	copy(img.Pix, base.Pix)
	pr := preview.ScaleRect(c.rect, scale)
	preview.Dim(img, pr)
	preview.Outline(img, pr, color.NRGBA{0xF4, 0xA6, 0xC6, 255})
	main := lipgloss.Place(mainW, rows, lipgloss.Center, lipgloss.Center, preview.Blocks(img, true))

	// side panel: numbers + a small preview of the crop
	cropped := ops.Crop(ops.Still(c.src.Frames[fi], ""), c.rect)
	thumbRows := minI(10, rows/2)
	thumbW := sideW - 4
	if portrait {
		thumbW, thumbRows = 24, 8
	}
	thumb := lipgloss.Place(thumbW, thumbRows, lipgloss.Center, lipgloss.Center, preview.Render(cropped.First(), thumbW, thumbRows, true))
	lock := sDim.Render("off")
	if c.square {
		lock = sGreen.Render("on")
	}
	fits := sGreen.Render("✓ fits 128 px")
	if c.rect.Dx() > ops.SlackMaxDim || c.rect.Dy() > ops.SlackMaxDim {
		fits = sYellow.Render(fmt.Sprintf("will be scaled to %d px", ops.SlackMaxDim))
	}
	info := kv([][2]string{
		{"size", fmt.Sprintf("%d × %d px", c.rect.Dx(), c.rect.Dy())},
		{"origin", fmt.Sprintf("%d, %d", c.rect.Min.X, c.rect.Min.Y)},
		{"rotation", fmt.Sprintf("%d°", c.angle)},
		{"square", lock},
		{"step", fmt.Sprintf("%d px", c.step)},
	})
	var side string
	if portrait {
		side = sPanel.Width(sideW - 2).Render(lipgloss.JoinHorizontal(lipgloss.Top, thumb, "  ", lipgloss.JoinVertical(lipgloss.Left, gradient("› crop", "#A6D8F0", "#C9A7EB"), info, "", fits)))
	} else {
		side = sPanel.Width(sideW - 2).Render(lipgloss.JoinVertical(lipgloss.Left, gradient("› crop", "#A6D8F0", "#C9A7EB"), thumb, "", info, "", fits))
	}
	title := opByID(opCrop).title(c.st.ascii, fmt.Sprintf("%d×%d source", c.src.Width(), c.src.Height()))
	body := lipgloss.JoinHorizontal(lipgloss.Top, sPanelActive.Render(main), " ", side)
	if portrait {
		body = lipgloss.JoinVertical(lipgloss.Left, sPanelActive.Render(main), side)
	}
	return lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left, title, "", body))
}
