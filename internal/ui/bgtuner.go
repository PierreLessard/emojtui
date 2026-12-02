package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/emojtui-private/internal/ops"
	"github.com/PierreLessard/emojtui-private/internal/preview"
)

type bgMode int

const (
	bgTune bgMode = iota
	bgPick
	bgErase
)

// bgTuner is the live background-removal screen: key colour tuning, a
// picker that samples a block of the image, and a block eraser brush.
type bgTuner struct {
	st     *state
	o      ops.BGOptions
	key    color.NRGBA
	auto   bool
	frame  int
	mode   bgMode
	typing bool
	input  textinput.Model
	after  *image.NRGBA
	dirty  bool

	// cursor for pick/erase, in preview cells of the before image
	cx, cy  int
	brush   int // brush size in cells
	scale   float64
	allMask *ops.Mask
	perMask []*ops.Mask
	perOnly bool // brush paints this frame only
	erasing bool // true = erase, false = restore

	paneCols, paneRows int
}

func newBGTuner(st *state) *bgTuner {
	ti := textinput.New()
	ti.Prompt = sPink.Render("key › #")
	ti.Placeholder = "RRGGBB"
	ti.CharLimit = 7
	t := &bgTuner{st: st, auto: true, input: ti, dirty: true, brush: 2, erasing: true}
	t.o = ops.BGOptions{Mode: ops.BGEdges, Tolerance: 12, Soft: true, Trim: false}
	t.key = ops.DetectKey(st.media.First())
	w, h := st.media.Width(), st.media.Height()
	t.allMask = ops.NewMask(w, h)
	t.perMask = make([]*ops.Mask, len(st.media.Frames))
	return t
}

func (t *bgTuner) Title() string { return "remove background" }
func (t *bgTuner) Init() tea.Cmd { return nil }
func (t *bgTuner) Hints() []keyHint {
	if t.typing {
		return []keyHint{{"⏎", "set"}, {"esc", "cancel"}}
	}
	switch t.mode {
	case bgPick:
		return []keyHint{{"←↑↓→", "move"}, {"[ ]", "block size"}, {"⏎/space", "use this colour"}, {"esc", "done picking"}}
	case bgErase:
		h := []keyHint{{"←↑↓→", "move"}, {"space", "paint"}, {"x", "erase/restore"}, {"[ ]", "brush"}}
		if t.st.media.Animated() {
			h = append(h, keyHint{"b", "all frames/this frame"}, keyHint{", .", "frame"})
		}
		return append(h, keyHint{"esc", "done erasing"})
	}
	h := []keyHint{{"←→", "tolerance"}, {"↑↓", "±5"}, {"m", "mode"}, {"s", "soft"}, {"t", "trim"}, {"p", "pick colour"}, {"e", "eraser"}, {"k", "hex"}, {"a", "auto"}}
	if t.st.media.Animated() {
		h = append(h, keyHint{", .", "frame"})
	}
	return append(h, keyHint{"⏎", "apply"}, keyHint{"esc", "back"})
}

func (t *bgTuner) opts() ops.BGOptions {
	o := t.o
	k := t.key
	o.Key = &k
	return o
}

// brushRect maps the cursor block to source pixels.
func (t *bgTuner) brushRect() image.Rectangle {
	if t.scale <= 0 {
		t.scale = 1
	}
	x0 := int(float64(t.cx) / t.scale)
	y0 := int(float64(t.cy*2) / t.scale)
	x1 := int(float64(t.cx+t.brush)/t.scale + 0.999)
	y1 := int(float64((t.cy+t.brush)*2)/t.scale + 0.999)
	return image.Rect(x0, y0, maxI(x1, x0+1), maxI(y1, y0+1)).Intersect(t.st.media.Bounds())
}

func (t *bgTuner) previewCells() (cols, rows int) {
	b := t.st.media.Bounds()
	pw, ph, _ := preview.FitScale(b.Dx(), b.Dy(), t.paneCols, t.paneRows)
	return pw, (ph + 1) / 2
}

func (t *bgTuner) clampCursor() {
	cols, rows := t.previewCells()
	t.cx = clampI(t.cx, 0, maxI(0, cols-1))
	t.cy = clampI(t.cy, 0, maxI(0, rows-1))
}

func (t *bgTuner) paint() {
	r := t.brushRect()
	if t.perOnly && t.st.media.Animated() {
		if t.perMask[t.frame] == nil {
			t.perMask[t.frame] = ops.NewMask(t.st.media.Width(), t.st.media.Height())
		}
		t.perMask[t.frame].Paint(r, t.erasing)
	} else {
		t.allMask.Paint(r, t.erasing)
	}
	t.dirty = true
}

func (t *bgTuner) Update(msg tea.Msg) (screen, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return t, nil
	}
	if t.typing {
		switch k.String() {
		case "esc":
			t.typing = false
			t.input.Blur()
			return t, nil
		case "enter":
			c, err := ops.ParseHex(t.input.Value())
			t.typing = false
			t.input.Blur()
			if err != nil {
				return t, toastErr(err.Error())
			}
			t.key, t.auto, t.dirty = c, false, true
			return t, nil
		}
		var cmd tea.Cmd
		t.input, cmd = t.input.Update(msg)
		return t, cmd
	}
	if t.mode != bgTune {
		step := t.brush
		switch k.String() {
		case "esc":
			t.mode = bgTune
		case "left", "h":
			t.cx -= step
		case "right", "l":
			t.cx += step
		case "up", "k":
			t.cy -= step
		case "down", "j":
			t.cy += step
		case "[":
			t.brush = maxI(1, t.brush-1)
		case "]":
			t.brush = minI(12, t.brush+1)
		case "x":
			t.erasing = !t.erasing
		case "b":
			t.perOnly = !t.perOnly
		case ",":
			if t.frame > 0 {
				t.frame--
				t.dirty = true
			}
		case ".":
			if t.frame < len(t.st.media.Frames)-1 {
				t.frame++
				t.dirty = true
			}
		case " ", "enter":
			if t.mode == bgPick {
				if r, g, b, ok := ops.AverageColor(t.st.media.Frames[t.frame], t.brushRect()); ok {
					t.key, t.auto, t.dirty = color.NRGBA{r, g, b, 255}, false, true
					t.mode = bgTune
					return t, toast("key colour set from the image")
				}
				return t, toastErr("that block is transparent")
			}
			t.paint()
		}
		t.clampCursor()
		return t, nil
	}
	switch k.String() {
	case "esc", "q":
		return t, pop
	case "left", "h":
		t.o.Tolerance = maxI(0, t.o.Tolerance-1)
	case "right", "l":
		t.o.Tolerance = minI(100, t.o.Tolerance+1)
	case "down", "j":
		t.o.Tolerance = maxI(0, t.o.Tolerance-5)
	case "up":
		t.o.Tolerance = minI(100, t.o.Tolerance+5)
	case "m":
		if t.o.Mode == ops.BGEdges {
			t.o.Mode = ops.BGGlobal
		} else {
			t.o.Mode = ops.BGEdges
		}
	case "s":
		t.o.Soft = !t.o.Soft
	case "t":
		t.o.Trim = !t.o.Trim
	case "a":
		t.auto = true
		t.key = ops.DetectKey(t.st.media.Frames[t.frame])
	case "k":
		t.typing = true
		t.input.SetValue("")
		return t, t.input.Focus()
	case "p":
		t.mode = bgPick
		cols, rows := t.previewCells()
		t.cx, t.cy = cols/2, rows/2
		return t, nil
	case "e":
		t.mode = bgErase
		cols, rows := t.previewCells()
		t.cx, t.cy = cols/2, rows/2
		return t, nil
	case ",":
		if t.frame > 0 {
			t.frame--
		}
	case ".":
		if t.frame < len(t.st.media.Frames)-1 {
			t.frame++
		}
	case "enter":
		return t, t.apply()
	default:
		return t, nil
	}
	t.dirty = true
	return t, nil
}

func (t *bgTuner) apply() tea.Cmd {
	st, o := t.st, t.opts()
	media := st.media
	all, per := t.allMask, t.perMask
	trim := o.Trim
	o.Trim = false
	op := opByID(opRemoveBG)
	return push(newWork(st, op, func(report func(ops.Step)) (*jobResult, error) {
		out := ops.RemoveBackground(media, o)
		out = ops.Erase(out, all, per)
		if trim {
			out = ops.Trim(out)
		}
		e, err := ops.Encode(out)
		if err != nil {
			return nil, err
		}
		report(ops.Step{Label: fmt.Sprintf("remove %s · tolerance %d", o.Mode, o.Tolerance), Bytes: int64(len(e.Data)), OK: ops.CheckSlack(e).Fits})
		return &jobResult{op: op, before: media, after: out, encoded: e, outPath: ops.OutputPath(media.Path, "nobg", e.Ext())}, nil
	}))
}

// pane geometry remembered between Update and View so the cursor maps to
// the same preview scale the user sees.
func (t *bgTuner) layout() (paneW, paneRows, sideW int, portrait bool) {
	w, h := t.st.width, t.st.bodyHeight()
	portrait = t.st.portrait()
	if portrait {
		sideW = w - 4
		paneW = (w-13)/2 - 1
		paneRows = h - 30
	} else {
		sideW = minI(46, w*32/100)
		paneW = (w - sideW - 14) / 2
		paneRows = h - 7
	}
	if paneRows < 4 {
		paneRows = 4
	}
	t.paneCols, t.paneRows = paneW, paneRows
	return
}

func (t *bgTuner) View() string {
	paneW, rows, sideW, portrait := t.layout()
	src := t.st.media.Frames[t.frame]
	if t.dirty || t.after == nil {
		o := t.opts()
		o.Trim = false
		masks := []*ops.Mask{t.allMask}
		if t.frame < len(t.perMask) {
			masks = append(masks, t.perMask[t.frame])
		}
		t.after = ops.EraseFrame(ops.RemoveBackground(ops.Still(src, ""), o).First(), masks...)
		t.dirty = false
	}
	scaled, _ := preview.Fit(src, paneW, rows)
	_, _, t.scale = preview.FitScale(src.Bounds().Dx(), src.Bounds().Dy(), paneW, rows)
	if t.mode != bgTune {
		scaled = cloneImg(scaled)
		// map the cell cursor into the fitted image's pixels
		k := float64(scaled.Bounds().Dx()) / float64(maxI(1, int(float64(src.Bounds().Dx())*t.scale+0.5)))
		cell := image.Rect(int(float64(t.cx)*k), int(float64(t.cy*2)*k), int(float64(t.cx+t.brush)*k+0.999), int(float64((t.cy+t.brush)*2)*k+0.999)).Intersect(scaled.Bounds())
		col := color.NRGBA{0xF4, 0xA6, 0xC6, 255}
		if t.mode == bgErase && !t.erasing {
			col = color.NRGBA{0xA8, 0xD5, 0xA2, 255}
		}
		preview.Outline(scaled, cell, col)
	}
	before := lipgloss.Place(paneW, rows, lipgloss.Center, lipgloss.Center, preview.Blocks(scaled, true))
	after := lipgloss.Place(paneW, rows, lipgloss.Center, lipgloss.Center, preview.Render(t.after, paneW, rows, true))
	beforeTitle := sDim.Render("› before")
	if t.mode == bgPick {
		beforeTitle = sPink.Render("› pick a block to sample")
	} else if t.mode == bgErase {
		which := "all frames"
		if t.perOnly && t.st.media.Animated() {
			which = fmt.Sprintf("frame %d only", t.frame+1)
		}
		verb := "erasing"
		if !t.erasing {
			verb = "restoring"
		}
		beforeTitle = sPink.Render(fmt.Sprintf("› %s · %s", verb, which))
	}
	left := sPanel.Width(paneW + 2).Render(lipgloss.JoinVertical(lipgloss.Left, beforeTitle, before))
	if t.mode != bgTune {
		left = sPanelActive.Width(paneW + 2).Render(lipgloss.JoinVertical(lipgloss.Left, beforeTitle, before))
	}
	right := sPanel.Width(paneW + 2).Render(lipgloss.JoinVertical(lipgloss.Left, sAccent.Render("› after"), after))

	side := t.sidePanel(sideW, src)
	title := opByID(opRemoveBG).title(t.st.ascii, "tune it live, then enter")
	var body string
	if portrait {
		body = lipgloss.JoinVertical(lipgloss.Left, lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right), side)
	} else {
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right, " ", side)
	}
	return lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left, title, "", body))
}

func (t *bgTuner) sidePanel(sideW int, src *image.NRGBA) string {
	inner := sideW - 4
	onOff := func(b bool) string {
		if b {
			return sGreen.Render("on")
		}
		return sDim.Render("off")
	}
	keyLine := swatch(t.key)
	if t.auto {
		keyLine += sDim.Render(" (auto)")
	}
	if t.typing {
		t.input.Width = inner - 12
		keyLine = t.input.View()
	}
	barW := inner - 16
	if barW < 6 {
		barW = 6
	}
	filled := t.o.Tolerance * barW / 100
	bar := lipgloss.NewStyle().Foreground(cPink).Render(strings.Repeat("━", filled)) + sDim.Render(strings.Repeat("━", barW-filled))
	modeExpl := "only background touching the border goes; enclosed bits (eyes, highlights) stay"
	if t.o.Mode == ops.BGGlobal {
		modeExpl = "every pixel near the key colour goes, wherever it is"
	}
	removed := countTransparent(t.after) - countTransparent(src)
	pct := float64(removed) * 100 / float64(src.Bounds().Dx()*src.Bounds().Dy())
	erased := t.allMask.Count()
	if t.frame < len(t.perMask) && t.perMask[t.frame] != nil {
		erased += t.perMask[t.frame].Count()
	}
	frameLine := "still image"
	if t.st.media.Animated() {
		frameLine = fmt.Sprintf("%d / %d", t.frame+1, len(t.st.media.Frames))
	}
	verbose := inner >= 40 && t.st.bodyHeight() >= 34
	row := func(label, value, expl string) string {
		l := sMuted.Render(padRight(label, 10)) + " " + value
		if expl == "" || !verbose {
			return l
		}
		return l + "\n" + lipgloss.NewStyle().Foreground(cDim).Width(inner).PaddingLeft(11).Render(expl)
	}
	rows := []string{
		gradient("› tuning", "#F4A6C6", "#C9A7EB"),
		"",
		row("key", keyLine, "the colour treated as background. a auto-detects from the border, k types a hex, p samples a block of the image"),
		row("tolerance", fmt.Sprintf("%3d ", t.o.Tolerance)+bar, "how far a pixel may stray from the key and still count. raise it if fringes remain, lower it if the subject vanishes"),
		row("mode", sText.Render(t.o.Mode.String()), modeExpl),
		row("soft edge", onOff(t.o.Soft), "fades the boundary over a few shades instead of a hard cut"),
		row("trim after", onOff(t.o.Trim), "crops away the empty margins once the background is gone"),
		row("eraser", sText.Render(fmt.Sprintf("%d px hand-erased", erased)), "e paints blocks transparent by hand, for bits the key colour misses"),
		row("frame", sText.Render(frameLine), "settings apply to every frame; the eraser can target one"),
		"",
		sMuted.Render(fmt.Sprintf("%.0f%% of pixels removed", pct)),
	}
	if !verbose {
		rows = append(rows, lipgloss.NewStyle().Foreground(cDim).Width(inner).Render("mode: "+modeExpl))
	}
	return sPanel.Width(inner + 2).Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
}

func cloneImg(img *image.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(img.Bounds())
	copy(out.Pix, img.Pix)
	return out
}

func countTransparent(img *image.NRGBA) int {
	n := 0
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] < ops.AlphaCutoff {
			n++
		}
	}
	return n
}
