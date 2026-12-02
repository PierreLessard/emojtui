package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/emojtui-private/internal/ops"
)

// result shows before/after, the Slack verdict, and saves on request.
type result struct {
	st     *state
	res    *jobResult
	before *previewer
	after  *previewer
	tiles  []*previewer
	saveAs bool
	input  textinput.Model
}

func newResult(st *state, r *jobResult) *result {
	ti := textinput.New()
	ti.Prompt = sPink.Render("save as › ")
	ti.CharLimit = 512
	rs := &result{st: st, res: r, before: newPreviewer(r.before), after: newPreviewer(r.after), input: ti}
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
	if r.saveAs {
		return []keyHint{{"⏎", "save"}, {"esc", "cancel"}}
	}
	h := []keyHint{}
	if !r.res.saved {
		h = append(h, keyHint{"s", "save"}, keyHint{"a", "save as…"})
	} else {
		h = append(h, keyHint{"a", "save a copy as…"})
	}
	h = append(h, keyHint{"esc", "back & tweak"}, keyHint{"⏎", "done"}, keyHint{"u", "use in another tool"})
	if r.res.encoded != nil && !ops.CheckSlack(r.res.encoded).Fits {
		h = append(h, keyHint{"c", "compress"})
	}
	if r.res.pastePath != "" {
		h = append(h, keyHint{"p", "paste text"})
	}
	h = append(h, keyHint{"y", "copy path"}, keyHint{"n", "new file"})
	return h
}

// save writes the output (or every tile) to disk.
func (r *result) save(path string) tea.Cmd {
	res := r.res
	if len(res.tiles) > 0 {
		dir := path
		for i := range res.tiles {
			t := &res.tiles[i]
			t.path = filepath.Join(dir, filepath.Base(t.path))
			if err := ops.WriteFile(t.path, t.enc.Data); err != nil {
				return toastErr(err.Error())
			}
		}
		res.pastePath = filepath.Join(dir, filepath.Base(res.pastePath))
		if err := ops.WriteFile(res.pastePath, []byte(res.pasteText)); err != nil {
			return toastErr(err.Error())
		}
		res.outPath = dir
		res.saved = true
		return toast(fmt.Sprintf("saved %d tiles to %s", len(res.tiles), shortenPath(dir, 50)))
	}
	if err := ops.WriteFile(path, res.encoded.Data); err != nil {
		return toastErr(err.Error())
	}
	res.outPath = path
	res.saved = true
	return toast("saved " + shortenPath(path, 60))
}

// adoptOutput makes the output the working file (from memory, saved or not).
func (r *result) adoptOutput(then opID) tea.Cmd {
	res := r.res
	return func() tea.Msg {
		var m *ops.Media
		var err error
		switch {
		case len(res.tiles) > 0:
			m, err = ops.Decode(res.tiles[0].enc.Data)
			if m != nil {
				m.Path, m.Size = res.tiles[0].path, int64(len(res.tiles[0].enc.Data))
			}
		default:
			m, err = ops.Decode(res.encoded.Data)
			if m != nil {
				m.Path, m.Size = res.outPath, int64(len(res.encoded.Data))
			}
		}
		if err != nil {
			return toastMsg{text: err.Error(), bad: true}
		}
		var unsaved *ops.Encoded
		if !res.saved && len(res.tiles) == 0 {
			unsaved = res.encoded
		}
		return mediaLoadedMsg{media: m, then: then, unsaved: unsaved}
	}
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
	if r.saveAs {
		switch k.String() {
		case "esc":
			r.saveAs = false
			r.input.Blur()
			return r, nil
		case "enter":
			p := expandHome(strings.TrimSpace(r.input.Value()))
			r.saveAs = false
			r.input.Blur()
			if p == "" {
				return r, nil
			}
			if len(r.res.tiles) == 0 && filepath.Ext(p) == "" {
				p += r.res.encoded.Ext()
			}
			return r, r.save(p)
		}
		var cmd tea.Cmd
		r.input, cmd = r.input.Update(msg)
		return r, cmd
	}
	switch k.String() {
	case "enter", "q":
		return r, goHome
	case "esc":
		return r, pop
	case "s":
		if r.res.saved {
			return r, toast("already saved; a = save a copy")
		}
		return r, r.save(r.res.outPath)
	case "a":
		r.saveAs = true
		r.input.SetValue(shortenPath(r.res.outPath, 400))
		r.input.CursorEnd()
		return r, r.input.Focus()
	case "u":
		return r, r.adoptOutput(opNone)
	case "c":
		if r.res.encoded != nil && !ops.CheckSlack(r.res.encoded).Fits {
			return r, r.adoptOutput(opCompress)
		}
	case "n":
		return r, startOp(r.st, opOpen)
	case "y":
		if err := copyText(r.res.outPath); err != nil {
			return r, toastErr("copy failed: " + err.Error())
		}
		return r, toast("path copied")
	case "p":
		if r.res.pastePath != "" {
			return r, push(newPasteView(r.st, r.res))
		}
	}
	return r, nil
}

// verdictBlock explains the Slack check in plain words.
func (r *result) verdictBlock(width int) string {
	res := r.res
	if res.encoded == nil {
		return ""
	}
	e := res.encoded
	v := ops.CheckSlack(e)
	size := int64(len(e.Data))
	var lines []string
	if v.Fits {
		lines = append(lines, sBadgeOK.Render("✓ SLACK READY")+"  "+sMuted.Render(fmt.Sprintf("%s, %d×%d. Upload it as is.", ops.HumanBytes(size), e.Width, e.Height)))
	} else {
		lines = append(lines, sBadgeBad.Render("✗ NOT SLACK READY YET"))
		if size > ops.SlackMaxBytes {
			lines = append(lines, sText.Render(fmt.Sprintf("  › file is %s, Slack allows %s", ops.HumanBytes(size), ops.HumanBytes(ops.SlackMaxBytes))))
		}
		if e.Width > ops.SlackMaxDim || e.Height > ops.SlackMaxDim {
			lines = append(lines, sText.Render(fmt.Sprintf("  › image is %d×%d, Slack allows %d×%d", e.Width, e.Height, ops.SlackMaxDim, ops.SlackMaxDim)))
		}
		lines = append(lines, sYellow.Render("  press c to run Compress on this output"))
	}
	var stats []string
	if res.before.Size > 0 {
		pct := 100 - float64(size)*100/float64(res.before.Size)
		if pct > 0 {
			stats = append(stats, sGreen.Render(fmt.Sprintf("%.0f%% smaller", pct))+sDim.Render(" than the original"))
		} else if pct < 0 {
			stats = append(stats, sYellow.Render(fmt.Sprintf("%.0f%% larger", -pct))+sDim.Render(" than the original"))
		}
	}
	if e.Colors > 0 {
		stats = append(stats, sMuted.Render(fmt.Sprintf("%d colours", e.Colors)))
	}
	if len(stats) > 0 {
		lines = append(lines, strings.Join(stats, sDim.Render("  ·  ")))
	}
	lines = append(lines, budgetGauge(size, ops.SlackMaxBytes, minI(40, width-30)))
	return strings.Join(lines, "\n")
}

// saveBlock shows where the output is (or will be) saved.
func (r *result) saveBlock(width int) string {
	res := r.res
	if r.saveAs {
		r.input.Width = width - 14
		return sPanelActive.Width(width - 2).Render(r.input.View())
	}
	path := shortenPath(res.outPath, width-14)
	if res.saved {
		label := sBadgeOK.Render("SAVED")
		if len(res.tiles) > 0 {
			label = sBadgeOK.Render(fmt.Sprintf("SAVED %d TILES", len(res.tiles)))
		}
		return label + "  " + sCyan.Render(path) + "  " + sDim.Render("y copies the path")
	}
	label := sBadgeWarn.Render("NOT SAVED")
	return label + "  " + sDim.Render("s saves to ") + sCyan.Render(path) + sDim.Render("  ·  a picks another path")
}

func (r *result) View() string {
	if len(r.res.tiles) > 0 {
		return r.viewMega()
	}
	w, h := r.st.width, r.st.bodyHeight()
	res := r.res
	title := res.op.title(r.st.ascii, "result")
	portrait := r.st.portrait()

	verdict := r.verdictBlock(w - 4)
	saved := r.saveBlock(w - 4)
	note := ""
	if res.note != "" {
		note = sYellow.Render("note: " + res.note)
	}
	bottom := lipgloss.JoinVertical(lipgloss.Left, verdict, "", saved, note)
	chromeH := lipgloss.Height(title) + 1 + lipgloss.Height(bottom) + 1

	var panelW, rows int
	if portrait {
		panelW = w - 4
		rows = (h - chromeH - 8) / 2
	} else {
		panelW = (w - 6) / 2
		rows = h - chromeH - 4
	}
	if rows < 4 {
		rows = 4
	}
	inner := panelW - 4
	r.before.resize(inner, rows)
	r.after.resize(inner, rows)
	beforeImg := lipgloss.Place(inner, rows, lipgloss.Center, lipgloss.Center, r.before.view())
	afterImg := lipgloss.Place(inner, rows, lipgloss.Center, lipgloss.Center, r.after.view())
	bm := res.before
	beforeCap := sMuted.Render(fmt.Sprintf("%d×%d · %s · %s", bm.Width(), bm.Height(), frameShort(bm), ops.HumanBytes(bm.Size)))
	var afterCap string
	if e := res.encoded; e != nil {
		afterCap = sText.Render(fmt.Sprintf("%d×%d · %s · %s", e.Width, e.Height, frameShortN(e.Frames), ops.HumanBytes(int64(len(e.Data)))))
	}
	left := sPanel.Width(inner + 2).Render(lipgloss.JoinVertical(lipgloss.Left, sDim.Render("› before"), beforeImg, beforeCap))
	right := sPanelActive.Width(inner + 2).Render(lipgloss.JoinVertical(lipgloss.Left, sAccent.Render("› after"), afterImg, afterCap))
	var panels string
	if portrait {
		panels = lipgloss.JoinVertical(lipgloss.Left, left, right)
	} else {
		panels = lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
	}
	return lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left, title, "", panels, "", bottom))
}

func (r *result) viewMega() string {
	w, h := r.st.width, r.st.bodyHeight()
	res := r.res
	title := res.op.title(r.st.ascii, fmt.Sprintf("%d×%d grid", res.rows, res.cols))
	saved := r.saveBlock(w - 4)
	allOK := true
	totalBytes := int64(0)
	for _, t := range res.tiles {
		totalBytes += int64(len(t.enc.Data))
		if !ops.CheckSlack(t.enc).Fits {
			allOK = false
		}
	}
	verdict := sBadgeOK.Render(fmt.Sprintf("✓ %d TILES, ALL SLACK READY", len(res.tiles)))
	if !allOK {
		verdict = sBadgeBad.Render("✗ SOME TILES ARE TOO BIG") + " " + sMuted.Render("try fewer tiles or a smaller source")
	}
	info := lipgloss.JoinVertical(lipgloss.Left,
		verdict+"  "+sMuted.Render(ops.HumanBytes(totalBytes)+" total"),
		"",
		saved,
		sDim.Render("Upload each tile as a custom emoji named after its file, then paste the text (p shows it)."),
		sDim.Render("Slack starts each animated tile when it loads, so GIF tiles may drift out of sync; that is Slack, not the tiles."),
	)
	cellW := minI(22, (w-8)/res.cols-2)
	if cellW < 8 {
		cellW = 8
	}
	avail := h - lipgloss.Height(title) - lipgloss.Height(info) - 3
	cellRows := minI(10, avail/res.rows-3)
	if cellRows < 2 {
		cellRows = 2
	}
	inner := cellW - 2
	var rowsOut []string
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
			mark := sGreen.Render("✓")
			if !ops.CheckSlack(t.enc).Fits {
				mark = sRed.Render("✗")
			}
			cap := mark + " " + sDim.Render(ops.HumanBytes(int64(len(t.enc.Data))))
			cells = append(cells, lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cBorder).Render(lipgloss.JoinVertical(lipgloss.Left, img, cap)))
		}
		rowsOut = append(rowsOut, lipgloss.JoinHorizontal(lipgloss.Top, cells...))
	}
	grid := lipgloss.JoinVertical(lipgloss.Left, rowsOut...)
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
func (p *pasteView) Hints() []keyHint {
	return []keyHint{{"y", "copy"}, {"esc", "back"}}
}
func (p *pasteView) Update(msg tea.Msg) (screen, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "esc", "q", "enter":
			return p, pop
		case "y":
			if err := copyText(p.res.pasteText); err != nil {
				return p, toastErr("copy failed: " + err.Error())
			}
			return p, toast("paste text copied")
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
	where := sDim.Render("not saved yet; it is written next to the tiles when you save")
	if p.res.saved {
		where = sDim.Render(p.res.pastePath)
	}
	return lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left,
		sAccent.Render("› paste this into Slack"), where, "", body))
}
