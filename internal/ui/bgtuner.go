package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/moji-private/internal/ops"
	"github.com/PierreLessard/moji-private/internal/preview"
)

// bgTuner is the live background-removal screen.
type bgTuner struct {
	st     *state
	o      ops.BGOptions
	key    color.NRGBA
	auto   bool
	frame  int
	typing bool
	input  textinput.Model
	after  *image.NRGBA // cached result for the current settings/frame
	dirty  bool
}

func newBGTuner(st *state) *bgTuner {
	ti := textinput.New()
	ti.Prompt = sPink.Render("key colour #")
	ti.Placeholder = "RRGGBB"
	ti.CharLimit = 7
	t := &bgTuner{st: st, auto: true, input: ti, dirty: true}
	t.o = ops.BGOptions{Mode: ops.BGEdges, Tolerance: 12, Soft: true, Trim: false}
	t.key = ops.DetectKey(st.media.First())
	return t
}

func (t *bgTuner) Title() string { return "remove background" }
func (t *bgTuner) Init() tea.Cmd { return nil }
func (t *bgTuner) Hints() []keyHint {
	if t.typing {
		return []keyHint{{"⏎", "set"}, {"esc", "cancel"}}
	}
	h := []keyHint{{"←→", "tolerance"}, {"↑↓", "±5"}, {"m", "mode"}, {"s", "soft edge"}, {"t", "trim"}, {"k", "key colour"}, {"a", "auto key"}}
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
	op := opByID(opRemoveBG)
	return push(newWork(st, op, func(report func(ops.Step)) (*jobResult, error) {
		out := ops.RemoveBackground(media, o)
		e, err := ops.Encode(out)
		if err != nil {
			return nil, err
		}
		report(ops.Step{Label: fmt.Sprintf("remove %s · tolerance %d", o.Mode, o.Tolerance), Bytes: int64(len(e.Data)), OK: ops.CheckSlack(e).Fits})
		path := ops.OutputPath(media.Path, "nobg", e.Ext())
		if err := ops.WriteFile(path, e.Data); err != nil {
			return nil, err
		}
		return &jobResult{op: op, before: media, after: out, encoded: e, outPath: path}, nil
	}))
}

func (t *bgTuner) View() string {
	w, h := t.st.width, t.st.bodyHeight()
	sideW := minI(40, w/3)
	paneW := (w - sideW - 14) / 2
	rows := h - 7
	if rows < 4 {
		rows = 4
	}
	src := t.st.media.Frames[t.frame]
	if t.dirty || t.after == nil {
		one := ops.Still(src, "")
		o := t.opts()
		o.Trim = false // keep the frame size for side-by-side comparison
		t.after = ops.RemoveBackground(one, o).First()
		t.dirty = false
	}
	before := lipgloss.Place(paneW, rows, lipgloss.Center, lipgloss.Center, preview.Render(src, paneW, rows, true))
	after := lipgloss.Place(paneW, rows, lipgloss.Center, lipgloss.Center, preview.Render(t.after, paneW, rows, true))
	left := sPanel.Render(lipgloss.JoinVertical(lipgloss.Left, sDim.Render("before"), before))
	right := sPanelActive.Render(lipgloss.JoinVertical(lipgloss.Left, sAccent.Render("after"), after))

	// side panel
	tol := t.o.Tolerance
	barW := sideW - 22
	if barW < 6 {
		barW = 6
	}
	filled := tol * barW / 100
	bar := lipgloss.NewStyle().Foreground(cPink).Render(strings.Repeat("━", filled)) + sDim.Render(strings.Repeat("━", barW-filled))
	keyLine := swatch(t.key)
	if t.auto {
		keyLine += sDim.Render(" auto")
	}
	if t.typing {
		t.input.Width = sideW - 18
		keyLine = t.input.View()
	}
	onOff := func(b bool) string {
		if b {
			return sGreen.Render("on")
		}
		return sDim.Render("off")
	}
	frameLine := "still"
	if t.st.media.Animated() {
		frameLine = fmt.Sprintf("%d / %d  ", t.frame+1, len(t.st.media.Frames)) + sDim.Render("(applies to all)")
	}
	removed := countTransparent(t.after) - countTransparent(src)
	pct := float64(removed) * 100 / float64(src.Bounds().Dx()*src.Bounds().Dy())
	info := kv([][2]string{
		{"key", keyLine},
		{"tolerance", fmt.Sprintf("%3d ", tol) + bar},
		{"mode", t.o.Mode.String()},
		{"soft edge", onOff(t.o.Soft)},
		{"trim after", onOff(t.o.Trim)},
		{"frame", frameLine},
		{"removed", fmt.Sprintf("%.0f%% of pixels", pct)},
	})
	tip := sDim.Render("edges mode keeps enclosed areas\n(eyes, highlights) that match the key.")
	side := sPanel.Width(sideW - 2).Render(lipgloss.JoinVertical(lipgloss.Left, sAccent.Render("tuning"), "", info, "", tip))
	title := opByID(opRemoveBG).badge(t.st.ascii) + "  " + lipgloss.NewStyle().Foreground(cViolet).Bold(true).Render("Remove Background") +
		sDim.Render("  adjust until it looks right, then enter")
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right, " ", side)
	return lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left, title, "", body))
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
