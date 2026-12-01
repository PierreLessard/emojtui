package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/moji-private/internal/ops"
)

type entry struct {
	name  string
	path  string
	dir   bool
	size  int64
	image bool
}

// browser is a file picker with a live image preview.
type browser struct {
	st      *state
	then    opID
	dir     string
	entries []entry
	cur     int
	top     int
	hidden  bool
	typing  bool
	input   textinput.Model
	prev    *previewer
	pmedia  *ops.Media
	ppath   string
	perr    string
	seq     int
	loading bool
}

type browseDebounceMsg struct{ seq int }
type browsePreviewMsg struct {
	seq   int
	path  string
	media *ops.Media
	err   error
}

func newBrowser(st *state, then opID) *browser {
	ti := textinput.New()
	ti.Prompt = sPink.Render("path ")
	ti.Placeholder = "~/Downloads/party.gif"
	ti.CharLimit = 512
	b := &browser{st: st, then: then, input: ti, prev: newPreviewer(nil)}
	start, _ := os.Getwd()
	if st.media != nil {
		start = filepath.Dir(st.media.Path)
	}
	b.setDir(start)
	return b
}

func (b *browser) Title() string { return "open" }

func (b *browser) Init() tea.Cmd { return b.debounce() }

func (b *browser) Hints() []keyHint {
	if b.typing {
		return []keyHint{{"⏎", "go"}, {"esc", "cancel"}}
	}
	return []keyHint{{"↑↓", "move"}, {"⏎", "open"}, {"←", "parent"}, {"/", "type path"}, {"~", "home"}, {".", "hidden"}, {"esc", "back"}}
}

func (b *browser) setDir(dir string) {
	dir, _ = filepath.Abs(dir)
	ents, err := os.ReadDir(dir)
	if err != nil {
		b.perr = err.Error()
		return
	}
	b.dir = dir
	b.entries = nil
	b.cur, b.top = 0, 0
	for _, e := range ents {
		name := e.Name()
		if !b.hidden && strings.HasPrefix(name, ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		isDir := e.IsDir()
		if info.Mode()&os.ModeSymlink != 0 {
			if st, err := os.Stat(filepath.Join(dir, name)); err == nil {
				isDir = st.IsDir()
			}
		}
		if !isDir && !ops.SupportedExt(name) {
			continue
		}
		b.entries = append(b.entries, entry{name: name, path: filepath.Join(dir, name), dir: isDir, size: info.Size(), image: !isDir})
	}
	sort.Slice(b.entries, func(i, j int) bool {
		if b.entries[i].dir != b.entries[j].dir {
			return b.entries[i].dir
		}
		return strings.ToLower(b.entries[i].name) < strings.ToLower(b.entries[j].name)
	})
}

func (b *browser) debounce() tea.Cmd {
	b.seq++
	seq := b.seq
	return tea.Tick(70*time.Millisecond, func(time.Time) tea.Msg { return browseDebounceMsg{seq} })
}

func (b *browser) loadPreview(seq int, path string) tea.Cmd {
	return func() tea.Msg {
		if st, err := os.Stat(path); err == nil && st.Size() > 40<<20 {
			return browsePreviewMsg{seq: seq, path: path, err: fmt.Errorf("too large to preview (%s)", ops.HumanBytes(st.Size()))}
		}
		m, err := ops.Load(path)
		return browsePreviewMsg{seq: seq, path: path, media: m, err: err}
	}
}

func (b *browser) selected() *entry {
	if b.cur < 0 || b.cur >= len(b.entries) {
		return nil
	}
	return &b.entries[b.cur]
}

func (b *browser) open(path string) tea.Cmd {
	// Reuse the preview if it is the same file, otherwise load.
	if b.pmedia != nil && b.ppath == path {
		m := b.pmedia
		return func() tea.Msg { return mediaLoadedMsg{media: m, then: b.then} }
	}
	return func() tea.Msg {
		m, err := ops.Load(path)
		if err != nil {
			return toastMsg{text: err.Error(), bad: true}
		}
		return mediaLoadedMsg{media: m, then: b.then}
	}
}

func (b *browser) Update(msg tea.Msg) (screen, tea.Cmd) {
	if cmd := b.prev.update(msg); cmd != nil {
		return b, cmd
	}
	switch m := msg.(type) {
	case browseDebounceMsg:
		if m.seq != b.seq {
			return b, nil
		}
		e := b.selected()
		if e == nil || !e.image {
			b.pmedia, b.ppath, b.perr = nil, "", ""
			return b, b.prev.set(nil)
		}
		if e.path == b.ppath {
			return b, nil
		}
		b.loading = true
		return b, b.loadPreview(m.seq, e.path)
	case browsePreviewMsg:
		if m.seq != b.seq {
			return b, nil
		}
		b.loading = false
		b.ppath = m.path
		if m.err != nil {
			b.pmedia, b.perr = nil, m.err.Error()
			return b, b.prev.set(nil)
		}
		b.pmedia, b.perr = m.media, ""
		return b, b.prev.set(m.media)
	case tea.KeyMsg:
		if b.typing {
			switch m.String() {
			case "esc":
				b.typing = false
				b.input.Blur()
				return b, nil
			case "enter":
				p := expandHome(strings.TrimSpace(b.input.Value()))
				b.typing = false
				b.input.Blur()
				if p == "" {
					return b, nil
				}
				st, err := os.Stat(p)
				if err != nil {
					return b, toastErr(err.Error())
				}
				if st.IsDir() {
					b.setDir(p)
					return b, b.debounce()
				}
				return b, b.open(p)
			}
			var cmd tea.Cmd
			b.input, cmd = b.input.Update(msg)
			return b, cmd
		}
		switch m.String() {
		case "esc", "q":
			return b, pop
		case "up", "k":
			if b.cur > 0 {
				b.cur--
			}
			return b, b.debounce()
		case "down", "j":
			if b.cur < len(b.entries)-1 {
				b.cur++
			}
			return b, b.debounce()
		case "pgup":
			b.cur = maxI(0, b.cur-10)
			return b, b.debounce()
		case "pgdown":
			b.cur = minI(len(b.entries)-1, b.cur+10)
			return b, b.debounce()
		case "home", "g":
			b.cur = 0
			return b, b.debounce()
		case "end", "G":
			b.cur = maxI(0, len(b.entries)-1)
			return b, b.debounce()
		case "left", "backspace", "h":
			b.setDir(filepath.Dir(b.dir))
			return b, b.debounce()
		case "~":
			home, _ := os.UserHomeDir()
			b.setDir(home)
			return b, b.debounce()
		case ".":
			b.hidden = !b.hidden
			b.setDir(b.dir)
			return b, b.debounce()
		case "/":
			b.typing = true
			b.input.SetValue("")
			return b, b.input.Focus()
		case "enter", "right", "l":
			e := b.selected()
			if e == nil {
				return b, nil
			}
			if e.dir {
				b.setDir(e.path)
				return b, b.debounce()
			}
			return b, b.open(e.path)
		}
	}
	return b, nil
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[1:])
	}
	return p
}

func (b *browser) View() string {
	w, h := b.st.width, b.st.bodyHeight()
	listW := w * 5 / 9
	if listW > 64 {
		listW = 64
	}
	prevW := w - listW - 3
	title := sAccent.Render("open a file")
	if b.then != opNone {
		title += sDim.Render("  for ") + sText.Render(opByID(b.then).name)
	}
	dirLine := sCyan.Render(shortenPath(b.dir, listW-4))
	if b.typing {
		b.input.Width = listW - 10
		dirLine = b.input.View()
	}
	listH := h - 7
	if listH < 3 {
		listH = 3
	}
	// keep cursor in view
	if b.cur < b.top {
		b.top = b.cur
	}
	if b.cur >= b.top+listH {
		b.top = b.cur - listH + 1
	}
	var lines []string
	for i := b.top; i < len(b.entries) && i < b.top+listH; i++ {
		e := b.entries[i]
		name := e.name
		var right string
		if e.dir {
			name = sCyan.Render(name + "/")
		} else {
			right = sDim.Render(ops.HumanBytes(e.size))
			name = sText.Render(name)
		}
		cursor := "  "
		if i == b.cur {
			cursor = sPink.Render("▌ ")
			if !e.dir {
				name = sBold.Render(e.name)
			}
		}
		avail := listW - 4 - 2 - lipgloss.Width(right) - 1
		if lipgloss.Width(name) > avail {
			name = lipgloss.NewStyle().MaxWidth(avail).Render(name)
		}
		pad := avail - lipgloss.Width(name)
		if pad < 1 {
			pad = 1
		}
		lines = append(lines, cursor+name+strings.Repeat(" ", pad)+right)
	}
	if len(b.entries) == 0 {
		lines = append(lines, sDim.Render("  no images here"))
	}
	for len(lines) < listH {
		lines = append(lines, "")
	}
	list := sPanelActive.Width(listW - 2).Render(lipgloss.JoinVertical(lipgloss.Left, dirLine, "", strings.Join(lines, "\n")))

	// preview panel
	pInner := prevW - 4
	var pbody string
	switch {
	case b.pmedia != nil:
		rows := listH - 4
		b.prev.resize(pInner, rows)
		img := lipgloss.Place(pInner, rows, lipgloss.Center, lipgloss.Center, b.prev.view())
		m := b.pmedia
		info := kv([][2]string{
			{"size", fmt.Sprintf("%d×%d px", m.Width(), m.Height())},
			{"file", ops.HumanBytes(m.Size) + " " + strings.ToUpper(m.Format)},
			{"frames", frameInfo(m)},
		})
		pbody = lipgloss.JoinVertical(lipgloss.Left, img, "", info, slackVerdictLine(m))
	case b.loading:
		pbody = lipgloss.Place(pInner, listH, lipgloss.Center, lipgloss.Center, sDim.Render("loading…"))
	case b.perr != "":
		pbody = lipgloss.Place(pInner, listH, lipgloss.Center, lipgloss.Center, sRed.Render(b.perr))
	default:
		pbody = lipgloss.Place(pInner, listH, lipgloss.Center, lipgloss.Center, sDim.Render("move over an image to preview it"))
	}
	pv := sPanel.Width(pInner + 2).Render(lipgloss.JoinVertical(lipgloss.Left, sMuted.Render("preview"), "", pbody))
	body := lipgloss.JoinHorizontal(lipgloss.Top, list, " ", pv)
	return lipgloss.NewStyle().Padding(0, 1).Render(lipgloss.JoinVertical(lipgloss.Left, title, "", body))
}

func shortenPath(p string, max int) string {
	home, _ := os.UserHomeDir()
	if home != "" && strings.HasPrefix(p, home) {
		p = "~" + p[len(home):]
	}
	for len(p) > max && strings.Contains(p[1:], "/") {
		i := strings.Index(p[1:], "/")
		p = "…" + p[i+1:]
	}
	return p
}
