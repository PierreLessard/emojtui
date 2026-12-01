package ui

import (
	"fmt"
	"image"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/moji-private/internal/ops"
	"github.com/PierreLessard/moji-private/internal/preview"
)

// placer positions an overlay on the base interactively.
type placer struct {
	st    *state
	over  *ops.Media
	o     ops.OverlayOptions
	frame int
	step  int
}

func newPlacer(st *state, over *ops.Media, o ops.OverlayOptions) *placer {
	return &placer{st: st, over: over, o: o, frame: o.FrameFrom, step: 4}
}

func (p *placer) Title() string { return "overlay" }
func (p *placer) Init() tea.Cmd { return nil }
func (p *placer) Hints() []keyHint {
	h := []keyHint{{"←↑↓→", "move"}, {"+/-", "scale"}, {"o", "opacity"}, {"c", "centre"}, {"[ ]", "step"}}
	if p.st.media.Animated() {
		h = append(h, keyHint{", .", "frame"})
	}
	return append(h, keyHint{"⏎", "apply"}, keyHint{"esc", "back"})
}

func (p *placer) lastFrame() int {
	if p.o.FrameTo < 0 || p.o.FrameTo >= len(p.st.media.Frames) {
		return len(p.st.media.Frames) - 1
	}
	return p.o.FrameTo
}

func (p *placer) Update(msg tea.Msg) (screen, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return p, nil
	}
	s := p.step
	switch k.String() {
	case "esc", "q":
		return p, pop
	case "left", "h":
		p.o.X -= s
	case "right", "l":
		p.o.X += s
	case "up", "k":
		p.o.Y -= s
	case "down", "j":
		p.o.Y += s
	case "+", "=":
		p.o.ScalePct = minI(800, p.o.ScalePct+maxI(1, p.o.ScalePct/10))
	case "-", "_":
		p.o.ScalePct = maxI(1, p.o.ScalePct-maxI(1, p.o.ScalePct/10))
	case "o":
		switch {
		case p.o.Opacity >= 100:
			p.o.Opacity = 25
		case p.o.Opacity >= 75:
			p.o.Opacity = 100
		case p.o.Opacity >= 50:
			p.o.Opacity = 75
		default:
			p.o.Opacity = 50
		}
	case "c":
		w, h := ops.OverlaySize(p.over, p.o.ScalePct)
		p.o.X, p.o.Y = (p.st.media.Width()-w)/2, (p.st.media.Height()-h)/2
	case "[":
		if p.step > 1 {
			p.step /= 2
		}
	case "]":
		if p.step < 64 {
			p.step *= 2
		}
	case ",":
		if p.frame > 0 {
			p.frame--
		}
	case ".":
		if p.frame < len(p.st.media.Frames)-1 {
			p.frame++
		}
	case "enter":
		return p, p.apply()
	}
	return p, nil
}

func (p *placer) apply() tea.Cmd {
	st, over, o := p.st, p.over, p.o
	media := st.media
	op := opByID(opOverlay)
	return push(newWork(st, op, func(report func(ops.Step)) (*jobResult, error) {
		out := ops.Overlay(media, over, o)
		e, err := ops.Encode(out)
		if err != nil {
			return nil, err
		}
		report(ops.Step{Label: "overlay", Bytes: int64(len(e.Data)), OK: ops.CheckSlack(e).Fits})
		return &jobResult{op: op, before: media, after: out, encoded: e, outPath: ops.OutputPath(media.Path, "overlay", e.Ext())}, nil
	}))
}

func (p *placer) View() string {
	w, h := p.st.width, p.st.bodyHeight()
	portrait := p.st.portrait()
	sideW := minI(38, w/3)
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
	base := p.st.media.Frames[p.frame]
	inRange := p.frame >= p.o.FrameFrom && p.frame <= p.lastFrame()
	var img *image.NRGBA
	if inRange {
		of := 0
		if p.o.Animate {
			of = p.frame - p.o.FrameFrom
		}
		img = ops.Stamp(base, p.over, of, p.o)
	} else {
		img = base
	}
	main := lipgloss.Place(mainW, rows, lipgloss.Center, lipgloss.Center, preview.Render(img, mainW, rows, true))

	ow, oh := ops.OverlaySize(p.over, p.o.ScalePct)
	frameLine := "still"
	if p.st.media.Animated() {
		frameLine = fmt.Sprintf("%d / %d", p.frame+1, len(p.st.media.Frames))
		if !inRange {
			frameLine += " " + sDim.Render("(not affected)")
		}
	}
	rangeLine := "all"
	if p.o.FrameFrom != 0 || p.lastFrame() != len(p.st.media.Frames)-1 {
		rangeLine = fmt.Sprintf("%d – %d", p.o.FrameFrom+1, p.lastFrame()+1)
	}
	thumbRows := minI(8, rows/3)
	thumbW := sideW - 4
	if portrait {
		thumbW, thumbRows = 24, 8
	}
	thumb := lipgloss.Place(thumbW, thumbRows, lipgloss.Center, lipgloss.Center, preview.Render(p.over.First(), thumbW, thumbRows, true))
	info := kv([][2]string{
		{"overlay", filepath.Base(p.over.Path)},
		{"size", fmt.Sprintf("%d × %d px (%d%%)", ow, oh, p.o.ScalePct)},
		{"position", fmt.Sprintf("%d, %d", p.o.X, p.o.Y)},
		{"opacity", fmt.Sprintf("%d%%", p.o.Opacity)},
		{"frames", rangeLine},
		{"viewing", frameLine},
		{"step", fmt.Sprintf("%d px", p.step)},
	})
	var side string
	if portrait {
		side = sPanel.Width(sideW - 2).Render(lipgloss.JoinHorizontal(lipgloss.Top, thumb, "  ", lipgloss.JoinVertical(lipgloss.Left, gradient("› overlay", "#9CC7E8", "#C9A7EB"), info)))
	} else {
		side = sPanel.Width(sideW - 2).Render(lipgloss.JoinVertical(lipgloss.Left, gradient("› overlay", "#9CC7E8", "#C9A7EB"), thumb, "", info))
	}
	title := opByID(opOverlay).title(p.st.ascii, "place it, then press enter")
	body := lipgloss.JoinHorizontal(lipgloss.Top, sPanelActive.Render(main), " ", side)
	if portrait {
		body = lipgloss.JoinVertical(lipgloss.Left, sPanelActive.Render(main), side)
	}
	return lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left, title, "", body))
}
