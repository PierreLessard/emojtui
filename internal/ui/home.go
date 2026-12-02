package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/emojtui-private/internal/ops"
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
	hints := []keyHint{{"↑↓←→", "choose"}, {"⏎", "go"}, {"o", "open file"}}
	if h.st.unsaved != nil {
		hints = append(hints, keyHint{"s", "save"})
	}
	return append(hints, keyHint{"1-6", "jump"}, keyHint{"q", "quit"})
}

// cols is 1 on tall landscape windows (a list of tools beside a big
// workbench) and 2 otherwise.
func (h *home) cols() int {
	if !h.st.portrait() && h.st.bodyHeight() >= 36 {
		return 1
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
	case "s":
		if h.st.unsaved == nil {
			return h, nil
		}
		if err := ops.WriteFile(h.st.media.Path, h.st.unsaved.Data); err != nil {
			return h, toastErr(err.Error())
		}
		h.st.unsaved = nil
		return h, toast("saved " + shortenPath(h.st.media.Path, 60))
	case "1", "2", "3", "4", "5", "6":
		h.sel = int(k.String()[0] - '1')
		return h, startOp(h.st, opDefs[h.sel].id)
	}
	return h, nil
}

func (h *home) View() string {
	w, hh := h.st.width, h.st.bodyHeight()
	if h.st.portrait() {
		// preview on top, tools below
		benchH := hh * 45 / 100
		if h.st.media == nil {
			benchH = 7
		}
		head := h.header(w, true)
		grid := h.grid(w-2, 0)
		// the workbench takes whatever the tools leave, so the page fills
		if room := hh - lipgloss.Height(head) - lipgloss.Height(grid); room > benchH {
			benchH = room
		}
		bench := h.workbench(w-2, benchH)
		out := lipgloss.JoinVertical(lipgloss.Left, head, bench, grid)
		return lipgloss.NewStyle().Padding(0, 1).Render(out)
	}
	// landscape: tools on the left, the workbench is the hero on the right
	leftW := minI(74, w*45/100)
	if h.cols() == 1 {
		leftW = minI(52, w*38/100)
	}
	if leftW < 48 {
		leftW = 48
	}
	benchW := w - leftW - 3
	head := h.header(leftW, false)
	grid := h.grid(leftW, 0)
	left := lipgloss.JoinVertical(lipgloss.Left, head, grid)
	// Fill the whole body: spare rows go between the cards (one each), the
	// rest stays below. Both columns get exactly the same height so the
	// borders line up.
	benchH := maxI(lipgloss.Height(left), hh)
	if nrows := (len(opDefs) + h.cols() - 1) / h.cols(); benchH-lipgloss.Height(left) >= nrows-1 && nrows > 1 {
		grid = h.grid(leftW, 1)
		left = lipgloss.JoinVertical(lipgloss.Left, head, grid)
	}
	bench := h.workbench(benchW, benchH)
	left = lipgloss.NewStyle().Height(benchH).Render(left)
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, " ", bench)
	return lipgloss.NewStyle().Padding(0, 1).Render(body)
}

func (h *home) header(w int, compact bool) string {
	tag := sMuted.Render("a mochi-soft workbench for slack emoji ") + sDim.Render("· "+Version)
	if compact {
		return lipgloss.JoinVertical(lipgloss.Left, gradient("emojtui", "#F4A6C6", "#C9A7EB", "#A8D5A2")+"  "+tag, "")
	}
	return lipgloss.NewStyle().Padding(0, 0, 1, 1).Render(lipgloss.JoinVertical(lipgloss.Left, banner(), tag))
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

// grid lays the tool cards out; vgap blank lines separate the rows.
func (h *home) grid(width, vgap int) string {
	cols := h.cols()
	gap := 1
	cardW := (width - gap*(cols-1)) / cols
	var rows []string
	nrows := (len(opDefs) + cols - 1) / cols
	for r := 0; r < nrows; r++ {
		var cards []string
		for c := 0; c < cols && r*cols+c < len(opDefs); c++ {
			i := r*cols + c
			if c > 0 {
				cards = append(cards, strings.Repeat(" ", gap))
			}
			cards = append(cards, h.card(opDefs[i], i == h.sel, cardW))
		}
		if r > 0 && vgap > 0 {
			rows = append(rows, strings.Repeat("\n", vgap-1))
		}
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, cards...))
	}
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

func (h *home) card(o opDef, selected bool, width int) string {
	inner := width - 4
	num := sDim.Render(fmt.Sprintf("%d", o.id))
	title := lipgloss.NewStyle().Foreground(o.color).Bold(true).Render(o.name)
	if selected {
		title = lipgloss.NewStyle().Foreground(cInk).Background(o.color).Bold(true).Padding(0, 1).Render(o.name)
	}
	head := o.badge(h.st.ascii) + " " + title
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
	body := lipgloss.JoinVertical(lipgloss.Left, head, blurbStyle.Render(text))
	style := sPanel.Width(inner + 2)
	if selected {
		style = style.BorderForeground(o.color)
	}
	return style.Render(body)
}

// workbench renders the loaded file as large as the panel allows.
func (h *home) workbench(width, height int) string {
	inner := width - 4
	bodyH := height - 2
	var body string
	if h.st.media == nil {
		msg := lipgloss.JoinVertical(lipgloss.Center,
			gradient("( ˶ᵔ ᵕ ᵔ˶ )", "#F4A6C6", "#C9A7EB"),
			"",
			sMuted.Render("Nothing loaded yet."),
			sDim.Render("Press o to browse, or pick a tool"),
			sDim.Render("and you'll be asked for a file."),
		)
		body = lipgloss.Place(inner, bodyH, lipgloss.Center, lipgloss.Center, msg)
	} else {
		m := h.st.media
		name := sChip.Render(filepath.Base(m.Path))
		info := sMuted.Render(mediaSummary(m))
		verdict := lipgloss.NewStyle().Width(inner).Render(slackVerdictLine(m))
		footer := lipgloss.JoinVertical(lipgloss.Left, name+" "+info, verdict)
		if lipgloss.Width(name+" "+info) > inner {
			footer = lipgloss.JoinVertical(lipgloss.Left, lipgloss.NewStyle().Width(inner).Render(name), lipgloss.NewStyle().Foreground(cMuted).Width(inner).Render(mediaSummary(m)), verdict)
		}
		if h.st.unsaved != nil {
			// brought in from a tool's result without saving: offer it here
			unsaved := lipgloss.NewStyle().Width(inner).Render(sBadgeWarn.Render("NOT SAVED") + " " + sMuted.Render("only in memory · ") + sKey.Render("s") + sMuted.Render(" saves it to ") + sText.Render(shortenPath(m.Path, inner-40)))
			footer = lipgloss.JoinVertical(lipgloss.Left, footer, unsaved)
		}
		rows := bodyH - lipgloss.Height(footer) - 1
		if rows < 2 {
			rows = 2
		}
		h.prev.resize(inner, rows)
		img := lipgloss.Place(inner, rows, lipgloss.Center, lipgloss.Center, h.prev.view())
		body = lipgloss.JoinVertical(lipgloss.Left, img, "", footer)
	}
	return sPanel.Width(inner + 2).Height(bodyH).Render(body)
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
