// Package ui is the Bubble Tea front end of emojtui.
package ui

import (
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/emojtui-private/internal/ops"
	"github.com/PierreLessard/emojtui-private/internal/preview"
)

// Version is set from main.
var Version = "dev"

// state is shared by every screen.
type state struct {
	media   *ops.Media
	unsaved *ops.Encoded // the loaded media's bytes if it only exists in memory (see home's s key)
	width   int
	height int
	ascii  bool // EMOJTUI_ASCII=1: avoid emoji glyphs in the chrome
}

// bodyHeight is the height screens may use (window minus footer).
func (st *state) bodyHeight() int { return st.height - 2 }

// portrait reports whether the window is tall rather than wide (a vertical
// monitor, or a narrow split). Cells are about 2:1, so a landscape window
// has roughly twice as many columns as rows.
func (st *state) portrait() bool {
	return st.width < st.height*2
}

// screen is one full-window view. Screens return navigation via messages.
type screen interface {
	Init() tea.Cmd
	Update(tea.Msg) (screen, tea.Cmd)
	View() string
	Hints() []keyHint
	Title() string
}

// Navigation messages.
type (
	pushMsg    struct{ s screen }
	replaceMsg struct{ s screen }
	popMsg     struct{}
	homeMsg    struct{}
	toastMsg   struct {
		text string
		bad  bool
	}
	toastClearMsg struct{ id int }
	// mediaLoadedMsg replaces the working file; `then` is run afterwards.
	mediaLoadedMsg struct {
		media   *ops.Media
		then    opID
		unsaved *ops.Encoded // set when media came from a tool's output that was never written to disk
	}
)

func push(s screen) tea.Cmd    { return func() tea.Msg { return pushMsg{s} } }
func replace(s screen) tea.Cmd { return func() tea.Msg { return replaceMsg{s} } }
func pop() tea.Msg             { return popMsg{} }
func goHome() tea.Msg          { return homeMsg{} }
func toast(t string) tea.Cmd   { return func() tea.Msg { return toastMsg{text: t} } }
func toastErr(t string) tea.Cmd {
	return func() tea.Msg { return toastMsg{text: t, bad: true} }
}

// App is the root model.
type App struct {
	st      *state
	stack   []screen
	toast   string
	toastOK bool
	toastID int
	ready   bool
}

// New builds the app, optionally preloading a file.
func New(path string) *App {
	st := &state{ascii: os.Getenv("EMOJTUI_ASCII") == "1"}
	a := &App{st: st}
	home := newHome(st)
	a.stack = []screen{home}
	if path != "" {
		if m, err := ops.Load(path); err == nil {
			st.media = m
		} else {
			a.toast, a.toastOK = err.Error(), false
		}
	}
	return a
}

func (a *App) top() screen { return a.stack[len(a.stack)-1] }

// Init implements tea.Model.
func (a *App) Init() tea.Cmd {
	return tea.Batch(a.top().Init(), tea.SetWindowTitle("emojtui"))
}

// Update implements tea.Model.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.st.width, a.st.height = msg.Width, msg.Height
		a.ready = true
		var cmds []tea.Cmd
		for i, s := range a.stack {
			ns, cmd := s.Update(msg)
			a.stack[i] = ns
			cmds = append(cmds, cmd)
		}
		return a, tea.Batch(cmds...)
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return a, tea.Quit
		}
	case pushMsg:
		a.stack = append(a.stack, msg.s)
		return a, msg.s.Init()
	case replaceMsg:
		a.stack[len(a.stack)-1] = msg.s
		return a, msg.s.Init()
	case popMsg:
		if len(a.stack) > 1 {
			a.stack = a.stack[:len(a.stack)-1]
		}
		return a, a.top().Init()
	case homeMsg:
		a.stack = a.stack[:1]
		return a, a.top().Init()
	case toastMsg:
		a.toast, a.toastOK = msg.text, !msg.bad
		a.toastID++
		id := a.toastID
		return a, tea.Tick(3*time.Second, func(time.Time) tea.Msg { return toastClearMsg{id} })
	case toastClearMsg:
		if msg.id == a.toastID {
			a.toast = ""
		}
		return a, nil
	case mediaLoadedMsg:
		a.st.media = msg.media
		a.st.unsaved = msg.unsaved
		a.stack = a.stack[:1]
		cmds := []tea.Cmd{a.top().Init()}
		if msg.then != opNone {
			cmds = append(cmds, startOp(a.st, msg.then))
		}
		return a, tea.Batch(cmds...)
	}
	s, cmd := a.top().Update(msg)
	a.stack[len(a.stack)-1] = s
	return a, cmd
}

// View implements tea.Model.
func (a *App) View() string {
	if !a.ready {
		return ""
	}
	w, h := a.st.width, a.st.height
	if w < 60 || h < 16 {
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center,
			sMuted.Render("emojtui needs a bigger terminal (60×16 minimum)"))
	}
	body := a.top().View()
	footer := a.footer()
	bodyH := h - lipgloss.Height(footer)
	body = lipgloss.NewStyle().Width(w).Height(bodyH).MaxHeight(bodyH).Render(body)
	// Kitty image uploads ride along at the start of the frame so they never
	// interleave with the renderer's own writes.
	return preview.Flush() + lipgloss.JoinVertical(lipgloss.Left, body, footer)
}

func (a *App) footer() string {
	w := a.st.width
	left := " " + keybar(a.top().Hints(), w-2)
	if a.toast != "" {
		t := sBadgeInfo.Render(a.toast)
		if !a.toastOK {
			t = sBadgeBad.Render(a.toast)
		}
		gap := w - lipgloss.Width(left) - lipgloss.Width(t) - 1
		if gap < 1 {
			left = " " + t
		} else {
			left += strings.Repeat(" ", gap) + t
		}
	}
	return hr(w) + "\n" + left
}

// Run starts the program.
func Run(path string) error {
	p := tea.NewProgram(New(path), tea.WithAltScreen())
	_, err := p.Run()
	preview.Cleanup() // free the images this run left in the terminal
	return err
}
