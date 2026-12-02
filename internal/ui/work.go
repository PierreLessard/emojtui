package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/emojtui-private/internal/ops"
)

// tileOut is one mega-emoji tile.
type tileOut struct {
	name  string
	path  string
	enc   *ops.Encoded
	media *ops.Media
}

// jobResult is what every operation produces. Nothing is written to disk
// until the result screen saves it.
type jobResult struct {
	op      opDef
	before  *ops.Media
	after   *ops.Media
	encoded *ops.Encoded
	outPath string // proposed path (a folder for mega)
	steps   []ops.Step
	note    string
	saved   bool

	// mega emoji extras
	tiles     []tileOut
	pasteText string
	pastePath string
	rows      int
	cols      int
}

type job func(report func(ops.Step)) (*jobResult, error)

type workStepMsg struct {
	id   int
	step ops.Step
}
type workDoneMsg struct {
	id  int
	res *jobResult
	err error
}

var workSeq int

// work runs a job in the background and shows progress, then swaps itself
// for the result screen (so "back" from the result returns to the tool).
type work struct {
	st      *state
	op      opDef
	job     job
	id      int
	spin    spinner.Model
	steps   []ops.Step
	ch      chan tea.Msg
	started time.Time
	done    bool
	err     error
}

func newWork(st *state, op opDef, j job) *work {
	workSeq++
	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot))
	sp.Style = lipgloss.NewStyle().Foreground(op.color)
	return &work{st: st, op: op, job: j, id: workSeq, spin: sp, ch: make(chan tea.Msg, 64)}
}

func (w *work) Title() string { return w.op.name }
func (w *work) Hints() []keyHint {
	return []keyHint{{"esc", "cancel"}}
}

func (w *work) Init() tea.Cmd {
	if w.started.IsZero() {
		w.started = time.Now()
		id, ch, j := w.id, w.ch, w.job
		go func() {
			res, err := j(func(s ops.Step) { ch <- workStepMsg{id, s} })
			ch <- workDoneMsg{id, res, err}
		}()
	}
	return tea.Batch(w.spin.Tick, w.wait())
}

func (w *work) wait() tea.Cmd {
	ch := w.ch
	return func() tea.Msg { return <-ch }
}

func (w *work) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch m := msg.(type) {
	case tea.KeyMsg:
		if m.String() == "esc" || m.String() == "q" {
			w.id = -1 // ignore late results
			return w, pop
		}
	case spinner.TickMsg:
		var cmd tea.Cmd
		w.spin, cmd = w.spin.Update(m)
		return w, cmd
	case workStepMsg:
		if m.id != w.id {
			return w, nil
		}
		w.steps = append(w.steps, m.step)
		return w, w.wait()
	case workDoneMsg:
		if m.id != w.id {
			return w, nil
		}
		w.done = true
		if m.err != nil && m.res == nil {
			w.err = m.err
			return w, toastErr(m.err.Error())
		}
		if m.err != nil {
			m.res.note = m.err.Error()
		}
		if m.res.steps == nil {
			m.res.steps = w.steps
		}
		return w, replace(newResult(w.st, m.res))
	}
	return w, nil
}

func (w *work) View() string {
	width, height := w.st.width, w.st.bodyHeight()
	title := w.op.title(w.st.ascii, "")
	status := w.spin.View() + " " + sText.Render("working…") + sDim.Render(fmt.Sprintf("  %.1fs", time.Since(w.started).Seconds()))
	if w.err != nil {
		status = sRed.Render("✗ "+w.err.Error()) + "  " + sDim.Render("esc to go back")
	}
	maxLines := height - 8
	if maxLines < 3 {
		maxLines = 3
	}
	start := 0
	if len(w.steps) > maxLines {
		start = len(w.steps) - maxLines
	}
	var lines []string
	for i := start; i < len(w.steps); i++ {
		s := w.steps[i]
		mark := sRed.Render("✗")
		size := sMuted.Render(ops.HumanBytes(s.Bytes))
		if s.OK {
			mark = sGreen.Render("✓")
			size = sGreen.Render(ops.HumanBytes(s.Bytes))
		}
		label := sText.Render(s.Label)
		if i == len(w.steps)-1 && !w.done {
			label = sBold.Render(s.Label)
		}
		lines = append(lines, fmt.Sprintf("%s %s %s %s", mark, label, sDim.Render("→"), size))
	}
	if len(lines) == 0 {
		lines = append(lines, sDim.Render("preparing…"))
	}
	gauge := ""
	if len(w.steps) > 0 {
		gauge = budgetGauge(w.steps[len(w.steps)-1].Bytes, ops.SlackMaxBytes, minI(width-6, 60))
	}
	body := lipgloss.JoinVertical(lipgloss.Left, title, "", status, "", strings.Join(lines, "\n"), "", gauge)
	return lipgloss.NewStyle().Padding(1, 2).Width(width).Height(height).Render(body)
}

// budgetGauge draws a bar of current bytes against the Slack budget.
func budgetGauge(cur, budget int64, width int) string {
	if width < 10 {
		return ""
	}
	frac := float64(cur) / float64(budget)
	over := frac > 1
	if frac > 1 {
		frac = 1
	}
	filled := int(frac * float64(width))
	col := "#A8D5A2"
	if over {
		col = "#E07A8A"
	} else if frac > 0.85 {
		col = "#F2DDA4"
	}
	bar := lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Render(strings.Repeat("█", filled)) +
		sDim.Render(strings.Repeat("░", width-filled))
	label := sMuted.Render(fmt.Sprintf(" %s / %s", ops.HumanBytes(cur), ops.HumanBytes(budget)))
	return bar + label
}
