package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/moji-private/internal/ops"
)

type home struct {
	st   *state
	sel  int
	prev *previewer
}

func newHome(st *state) *home {
	return &home{st: st, prev: newPreviewer(nil)}
}

func (h *home) Title() string { return "home" }

func (h *home) Init() tea.Cmd {
	if h.st.media != h.prev.media {
		return h.prev.set(h.st.media)
	}
	return h.prev.play()
}

func (h *home) Hints() []keyHint {
	return []keyHint{{"↑↓←→", "choose"}, {"⏎", "go"}, {"o", "open file"}, {"1-6", "jump"}, {"q", "quit"}}
}

func (h *home) cols() int {
	if h.st.width >= 118 {
		return 3
	}
	return 2
}

func (h *home) Update(msg tea.Msg) (screen, tea.Cmd) {
	if cmd := h.prev.update(msg); cmd != nil {
		return h, cmd
	}
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return h, nil
	}
	n, cols := len(opDefs), h.cols()
	switch k.String() {
	case "q", "esc":
		return h, tea.Quit
	case "left", "h":
		if h.sel > 0 {
			h.sel--
		}
	case "right", "l":
		if h.sel < n-1 {
			h.sel++
		}
	case "up", "k":
		if h.sel-cols >= 0 {
			h.sel -= cols
		}
	case "down", "j":
		if h.sel+cols < n {
			h.sel += cols
		}
	case "tab":
		h.sel = (h.sel + 1) % n
	case "enter", " ":
		return h, startOp(h.st, opDefs[h.sel].id)
	case "o":
		return h, startOp(h.st, opOpen)
	case "1", "2", "3", "4", "5", "6":
		h.sel = int(k.String()[0] - '1')
		return h, startOp(h.st, opDefs[h.sel].id)
	}
	return h, nil
}

func (h *home) View() string {
	w, hh := h.st.width, h.st.bodyHeight()
	head := h.header(w)
	// right-hand workbench panel
	panelW := 0
	if w >= 100 {
		panelW = minI(44, w/3)
	}
	gridW := w - panelW - 2
	grid := h.grid(gridW)
	body := grid
	if panelW > 0 {
		panel := h.workbench(panelW, lipgloss.Height(grid))
		body = lipgloss.JoinHorizontal(lipgloss.Top, grid, " ", panel)
	}
	out := lipgloss.JoinVertical(lipgloss.Left, head, body)
	if lipgloss.Height(out) < hh {
		out = lipgloss.PlaceVertical(hh, lipgloss.Top, out)
	}
	return out
}

func (h *home) header(w int) string {
	left := lipgloss.JoinVertical(lipgloss.Left, banner(),
		sMuted.Render("a mochi-soft workbench for slack emoji ")+sDim.Render("· "+Version))
	fileLine := sDim.Render("no file loaded — press ") + sAccent.Render("o") + sDim.Render(" or pick a tool")
	if h.st.media != nil {
		m := h.st.media
		fileLine = sChip.Render(filepath.Base(m.Path)) + " " + sMuted.Render(mediaSummary(m))
	}
	right := lipgloss.NewStyle().Width(w - lipgloss.Width(left) - 5).Align(lipgloss.Right).Render(fileLine)
	return lipgloss.NewStyle().Padding(1, 1, 1, 2).Render(lipgloss.JoinHorizontal(lipgloss.Bottom, left, "  ", right))
}

func mediaSummary(m *ops.Media) string {
	s := fmt.Sprintf("%d×%d · %s", m.Width(), m.Height(), strings.ToUpper(m.Format))
	if m.Animated() {
		s += fmt.Sprintf(" · %d frames · %.1fs", len(m.Frames), float64(m.Duration())/1000)
	}
	if m.Size > 0 {
		s += " · " + ops.HumanBytes(m.Size)
	}
	return s
}

func (h *home) grid(width int) string {
	cols := h.cols()
	cardW := (width-2)/cols - 1
	if cardW < 24 {
		cardW = 24
	}
	var rows []string
	for r := 0; r*cols < len(opDefs); r++ {
		var cards []string
		for c := 0; c < cols && r*cols+c < len(opDefs); c++ {
			i := r*cols + c
			cards = append(cards, h.card(opDefs[i], i == h.sel, cardW))
		}
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, cards...))
	}
	return lipgloss.NewStyle().PaddingLeft(2).Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
}

func (h *home) card(o opDef, selected bool, width int) string {
	inner := width - 4
	num := sDim.Render(fmt.Sprintf("%d", o.id))
	title := lipgloss.NewStyle().Foreground(o.color).Bold(true).Render(o.name)
	if selected {
		title = lipgloss.NewStyle().Foreground(cInk).Background(o.color).Bold(true).Padding(0, 1).Render(o.name)
	}
	icon := o.badge(h.st.ascii)
	head := icon + "  " + title
	gap := inner - lipgloss.Width(head) - lipgloss.Width(num)
	if gap > 0 {
		head += strings.Repeat(" ", gap) + num
	}
	blurbStyle := lipgloss.NewStyle().Foreground(cMuted).Width(inner).Height(2).MaxHeight(2)
	if selected {
		blurbStyle = blurbStyle.Foreground(cText)
	}
	text := o.blurb
	if o.gif && h.st.media != nil && !h.st.media.Animated() {
		blurbStyle = blurbStyle.Foreground(cDim)
		text = "Needs an animated GIF. " + text
	}
	blurb := blurbStyle.Render(text)
	body := lipgloss.JoinVertical(lipgloss.Left, head, blurb)
	style := sPanel.Width(inner+2).Margin(0, 1, 1, 0)
	if selected {
		style = style.BorderForeground(o.color)
	}
	return style.Render(body)
}

func (h *home) workbench(width, height int) string {
	inner := width - 4
	var body string
	if h.st.media == nil {
		msg := lipgloss.JoinVertical(lipgloss.Center,
			gradient("( ˶ᵔ ᵕ ᵔ˶ )", "#F4A6C6", "#C9A7EB"),
			"",
			sMuted.Render("Nothing loaded yet."),
			sDim.Render("Pick a tool and you'll be asked"),
			sDim.Render("for a file, or press o to browse."),
			"",
			sDim.Render("Tip: moji <file> opens it directly."),
		)
		body = lipgloss.Place(inner, height-3, lipgloss.Center, lipgloss.Center, msg)
	} else {
		m := h.st.media
		previewRows := height - 7
		if previewRows < 4 {
			previewRows = 4
		}
		h.prev.resize(inner, previewRows)
		img := lipgloss.Place(inner, previewRows, lipgloss.Center, lipgloss.Center, h.prev.view())
		verdict := slackVerdictLine(m)
		info := kv([][2]string{
			{"size", fmt.Sprintf("%d×%d px", m.Width(), m.Height())},
			{"file", ops.HumanBytes(m.Size) + " " + strings.ToUpper(m.Format)},
			{"frames", frameInfo(m)},
		})
		body = lipgloss.JoinVertical(lipgloss.Left, img, "", info, verdict)
	}
	title := sAccent.Render("workbench")
	return sPanel.Width(inner + 2).Render(lipgloss.JoinVertical(lipgloss.Left, title, body))
}

func frameInfo(m *ops.Media) string {
	if !m.Animated() {
		return "still"
	}
	return fmt.Sprintf("%d · %.1fs loop", len(m.Frames), float64(m.Duration())/1000)
}

// slackVerdictLine summarises whether the loaded file is already Slack-ready.
func slackVerdictLine(m *ops.Media) string {
	e := &ops.Encoded{Width: m.Width(), Height: m.Height()}
	e.Data = make([]byte, m.Size)
	v := ops.CheckSlack(e)
	if v.Fits {
		return sBadgeOK.Render("✓ slack ready")
	}
	return sBadgeWarn.Render("needs work") + " " + sMuted.Render(strings.Join(v.Reasons, ", "))
}
