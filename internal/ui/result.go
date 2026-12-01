package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/moji-private/internal/ops"
)

// result shows before/after and the Slack verdict.
type result struct {
	st     *state
	res    *jobResult
	before *previewer
	after  *previewer
	tiles  []*previewer
}

func newResult(st *state, r *jobResult) *result {
	rs := &result{st: st, res: r, before: newPreviewer(r.before), after: newPreviewer(r.after)}
	for _, t := range r.tiles {
		rs.tiles = append(rs.tiles, newPreviewer(t.media))
	}
	return rs
}

func (r *result) Title() string { return r.res.op.name }

func (r *result) Init() tea.Cmd {
	cmds := []tea.Cmd{r.before.play(), r.after.play()}
	for _, t := range r.tiles {
		cmds = append(cmds, t.play())
	}
	return tea.Batch(cmds...)
}

func (r *result) Hints() []keyHint {
	h := []keyHint{{"⏎", "done"}}
	if r.res.after != nil {
		h = append(h, keyHint{"u", "use output as input"})
		if r.res.op.id != opCompress && r.res.op.id != opSqueeze && r.res.op.id != opMega {
			h = append(h, keyHint{"c", "compress it"})
		}
	}
	if r.res.pastePath != "" {
		h = append(h, keyHint{"p", "show paste text"})
	}
	h = append(h, keyHint{"o", "open another"})
	return h
}

func (r *result) Update(msg tea.Msg) (screen, tea.Cmd) {
	var cmds []tea.Cmd
	if c := r.before.update(msg); c != nil {
		cmds = append(cmds, c)
	}
	if c := r.after.update(msg); c != nil {
		cmds = append(cmds, c)
	}
	for _, t := range r.tiles {
		if c := t.update(msg); c != nil {
			cmds = append(cmds, c)
		}
	}
	if len(cmds) > 0 {
		return r, tea.Batch(cmds...)
	}
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return r, nil
	}
	switch k.String() {
	case "enter", "esc", "q":
		return r, goHome
	case "u":
		if r.res.after == nil {
			return r, nil
		}
		return r, r.adoptOutput(opNone)
	case "c":
		if r.res.after == nil {
			return r, nil
		}
		return r, r.adoptOutput(opCompress)
	case "o":
		return r, startOp(r.st, opOpen)
	case "p":
		if r.res.pastePath != "" {
			return r, push(newPasteView(r.st, r.res))
		}
	}
	return r, nil
}

// adoptOutput reloads the saved output as the working file.
func (r *result) adoptOutput(then opID) tea.Cmd {
	path := r.res.outPath
	if path == "" && len(r.res.tiles) > 0 {
		path = r.res.tiles[0].path
	}
	return func() tea.Msg {
		m, err := ops.Load(path)
		if err != nil {
			return toastMsg{text: err.Error(), bad: true}
		}
		return mediaLoadedMsg{media: m, then: then}
	}
}

func (r *result) View() string {
	if len(r.res.tiles) > 0 {
		return r.viewMega()
	}
	w, h := r.st.width, r.st.bodyHeight()
	res := r.res
	title := res.op.badge(r.st.ascii) + "  " + lipgloss.NewStyle().Foreground(res.op.color).Bold(true).Render(res.op.name) + sDim.Render("  done")

	// two preview panels side by side
	panelW := (w - 6) / 2
	if panelW > 56 {
		panelW = 56
	}
	inner := panelW - 4
	rows := h - 14
	if rows < 6 {
		rows = 6
	}
	r.before.resize(inner, rows)
	r.after.resize(inner, rows)
	beforeImg := lipgloss.Place(inner, rows, lipgloss.Center, lipgloss.Center, r.before.view())
	afterImg := lipgloss.Place(inner, rows, lipgloss.Center, lipgloss.Center, r.after.view())
	bm := res.before
	beforeCap := sMuted.Render(fmt.Sprintf("%d×%d · %s · %s", bm.Width(), bm.Height(), frameShort(bm), ops.HumanBytes(bm.Size)))
	var afterCap string
	if res.encoded != nil {
		e := res.encoded
		afterCap = sText.Render(fmt.Sprintf("%d×%d · %s · %s", e.Width, e.Height, frameShortN(e.Frames), ops.HumanBytes(int64(len(e.Data)))))
	}
	left := sPanel.Width(inner + 2).Render(lipgloss.JoinVertical(lipgloss.Left, sDim.Render("before"), beforeImg, beforeCap))
	right := sPanelActive.Width(inner + 2).Render(lipgloss.JoinVertical(lipgloss.Left, sAccent.Render("after"), afterImg, afterCap))
	panels := lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)

	// verdict + stats
	var verdict, gauge string
	var stats []string
	if res.encoded != nil {
		v := ops.CheckSlack(res.encoded)
		if v.Fits {
			verdict = sBadgeOK.Render("✓ SLACK READY")
		} else {
			verdict = sBadgeBad.Render("✗ NOT YET") + " " + sMuted.Render(strings.Join(v.Reasons, " · "))
		}
		if bm.Size > 0 {
			pct := 100 - float64(len(res.encoded.Data))*100/float64(bm.Size)
			if pct > 0 {
				stats = append(stats, sGreen.Render(fmt.Sprintf("−%.0f%%", pct))+sMuted.Render(" smaller"))
			} else {
				stats = append(stats, sYellow.Render(fmt.Sprintf("+%.0f%%", -pct))+sMuted.Render(" larger"))
			}
		}
		if res.encoded.Colors > 0 {
			stats = append(stats, sMuted.Render(fmt.Sprintf("%d colours", res.encoded.Colors)))
		}
		gauge = budgetGauge(int64(len(res.encoded.Data)), ops.SlackMaxBytes, minI(40, w-30))
	}
	saved := sMuted.Render("saved ") + sCyan.Render(shortenPath(res.outPath, w-12))
	if res.note != "" {
		saved += "\n" + sYellow.Render("note: "+res.note)
	}
	lines := []string{title, "", panels, "", verdict + "  " + strings.Join(stats, "  "), gauge, saved}
	return lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}

func (r *result) viewMega() string {
	w, h := r.st.width, r.st.bodyHeight()
	res := r.res
	title := res.op.badge(r.st.ascii) + "  " + lipgloss.NewStyle().Foreground(res.op.color).Bold(true).Render(res.op.name) +
		sDim.Render(fmt.Sprintf("  %d×%d grid", res.rows, res.cols))
	// tile grid: each tile in its own bordered cell
	cellW := minI(22, (w-8)/res.cols-2)
	if cellW < 8 {
		cellW = 8
	}
	cellRows := minI(10, (h-12)/res.rows-2)
	if cellRows < 3 {
		cellRows = 3
	}
	inner := cellW - 2
	var rowsOut []string
	allOK := true
	totalBytes := int64(0)
	for rr := 0; rr < res.rows; rr++ {
		var cells []string
		for cc := 0; cc < res.cols; cc++ {
			i := rr*res.cols + cc
			if i >= len(r.tiles) {
				break
			}
			r.tiles[i].resize(inner, cellRows)
			img := lipgloss.Place(inner, cellRows, lipgloss.Center, lipgloss.Center, r.tiles[i].view())
			t := res.tiles[i]
			ok := ops.CheckSlack(t.enc).Fits
			totalBytes += int64(len(t.enc.Data))
			mark := sGreen.Render("✓")
			if !ok {
				allOK = false
				mark = sRed.Render("✗")
			}
			cap := mark + " " + sDim.Render(ops.HumanBytes(int64(len(t.enc.Data))))
			cells = append(cells, lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cBorder).Render(lipgloss.JoinVertical(lipgloss.Left, img, cap)))
		}
		rowsOut = append(rowsOut, lipgloss.JoinHorizontal(lipgloss.Top, cells...))
	}
	grid := lipgloss.JoinVertical(lipgloss.Left, rowsOut...)
	verdict := sBadgeOK.Render(fmt.Sprintf("✓ %d TILES READY", len(res.tiles)))
	if !allOK {
		verdict = sBadgeBad.Render("✗ SOME TILES TOO BIG")
	}
	dir := filepath.Dir(res.tiles[0].path)
	info := lipgloss.JoinVertical(lipgloss.Left,
		verdict+"  "+sMuted.Render(ops.HumanBytes(totalBytes)+" total"),
		"",
		sMuted.Render("folder  ")+sCyan.Render(shortenPath(dir, w-20)),
		sMuted.Render("paste   ")+sCyan.Render(filepath.Base(res.pastePath))+sDim.Render("  (press p to view)"),
		"",
		sDim.Render("Upload every tile as a custom emoji with its file name, then paste the text in a message."),
	)
	return lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left, title, "", grid, "", info))
}

func frameShort(m *ops.Media) string {
	if !m.Animated() {
		return "still"
	}
	return fmt.Sprintf("%d frames", len(m.Frames))
}

func frameShortN(n int) string {
	if n <= 1 {
		return "still"
	}
	return fmt.Sprintf("%d frames", n)
}

// pasteView shows the mega emoji paste text full screen.
type pasteView struct {
	st  *state
	res *jobResult
}

func newPasteView(st *state, r *jobResult) *pasteView { return &pasteView{st: st, res: r} }
func (p *pasteView) Title() string                    { return "paste text" }
func (p *pasteView) Init() tea.Cmd                    { return nil }
func (p *pasteView) Hints() []keyHint                 { return []keyHint{{"esc", "back"}} }
func (p *pasteView) Update(msg tea.Msg) (screen, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "esc", "q", "enter":
			return p, pop
		}
	}
	return p, nil
}
func (p *pasteView) View() string {
	text := p.res.pasteText
	if text == "" {
		if b, err := os.ReadFile(p.res.pastePath); err == nil {
			text = string(b)
		}
	}
	body := sPanelActive.Render(sText.Render(strings.TrimRight(text, "\n")))
	return lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left,
		sAccent.Render("paste this into Slack"), sDim.Render(p.res.pastePath), "", body))
}
