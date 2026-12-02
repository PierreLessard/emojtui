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

	"github.com/PierreLessard/emojtui-private/internal/ops"
)

type entry struct {
	name  string
	path  string
	dir   bool
	size  int64
	image bool
	mod   time.Time
}

// browser is a file picker: type to filter the current folder live, see a
// preview of the highlighted image, enter to pick.
type browser struct {
	st      *state
	purpose string
	onPick  func(*ops.Media) tea.Cmd
	dir     string
	all     []entry // everything in dir
	entries []entry // after filter
	filter  string
	cur     int
	top     int
	hidden  bool
	typing  bool // path entry mode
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

func newBrowser(st *state, purpose string, onPick func(*ops.Media) tea.Cmd) *browser {
	ti := textinput.New()
	ti.Prompt = sPink.Render("path › ")
	ti.Placeholder = "~/Downloads"
	ti.CharLimit = 512
	b := &browser{st: st, purpose: purpose, onPick: onPick, input: ti, prev: newPreviewer(nil)}
	start, _ := os.Getwd()
	if st.media != nil {
		start = filepath.Dir(st.media.Path)
	}
	b.setDir(start)
	return b
}

func (b *browser) Title() string { return "open" }

func (b *browser) Init() tea.Cmd {
	b.refresh()
	return b.debounce()
}

func (b *browser) Hints() []keyHint {
	if b.typing {
		return []keyHint{{"⏎", "go"}, {"esc", "cancel"}}
	}
	return []keyHint{{"type", "filter"}, {"↑↓", "move"}, {"⏎", "pick"}, {"←", "up a folder"}, {"ctrl+l", "type a path"}, {"ctrl+r", "refresh"}, {"ctrl+h", "hidden"}, {"esc", "back"}}
}

func (b *browser) setDir(dir string) {
	dir, _ = filepath.Abs(dir)
	if _, err := os.ReadDir(dir); err != nil {
		b.perr = err.Error()
		return
	}
	b.dir = dir
	b.filter = ""
	b.cur, b.top = 0, 0
	b.refresh()
}

// refresh re-reads the current directory, keeping the cursor on the same
// file when possible.
func (b *browser) refresh() {
	var keep string
	if e := b.selected(); e != nil {
		keep = e.path
	}
	ents, err := os.ReadDir(b.dir)
	if err != nil {
		b.perr = err.Error()
		return
	}
	b.all = nil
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
			if st, err := os.Stat(filepath.Join(b.dir, name)); err == nil {
				isDir = st.IsDir()
			}
		}
		if !isDir && !ops.SupportedExt(name) {
			continue
		}
		b.all = append(b.all, entry{name: name, path: filepath.Join(b.dir, name), dir: isDir, size: info.Size(), image: !isDir, mod: info.ModTime()})
	}
	sort.Slice(b.all, func(i, j int) bool {
		if b.all[i].dir != b.all[j].dir {
			return b.all[i].dir
		}
		return strings.ToLower(b.all[i].name) < strings.ToLower(b.all[j].name)
	})
	b.applyFilter()
	for i, e := range b.entries {
		if e.path == keep {
			b.cur = i
		}
	}
}

// applyFilter narrows entries to those matching the filter (case-insensitive
// subsequence, so "prk" matches "pierre-parka.png"). Ties go to the newest
// file so the thing you just downloaded is near the top.
func (b *browser) applyFilter() {
	f := strings.ToLower(strings.TrimSpace(b.filter))
	if f == "" {
		b.entries = b.all
	} else {
		b.entries = nil
		type scored struct {
			e     entry
			score int
		}
		var hits []scored
		for _, e := range b.all {
			if s, ok := fuzzyScore(strings.ToLower(e.name), f); ok {
				hits = append(hits, scored{e, s})
			}
		}
		sort.SliceStable(hits, func(i, j int) bool {
			if hits[i].score != hits[j].score {
				return hits[i].score > hits[j].score
			}
			return hits[i].e.mod.After(hits[j].e.mod)
		})
		for _, h := range hits {
			b.entries = append(b.entries, h.e)
		}
		b.cur = 0 // the best match is what you want to see
	}
	if b.cur >= len(b.entries) {
		b.cur = maxI(0, len(b.entries)-1)
	}
	b.top = 0
}

// fuzzyScore matches pattern as a subsequence of s; contiguous and prefix
// matches score higher.
func fuzzyScore(s, pattern string) (int, bool) {
	if strings.Contains(s, pattern) {
		score := 100 - strings.Index(s, pattern)
		if strings.HasPrefix(s, pattern) {
			score += 50
		}
		return score, true
	}
	i, score, run := 0, 0, 0
	for _, r := range s {
		if i < len(pattern) && r == rune(pattern[i]) {
			i++
			run++
			score += run
		} else {
			run = 0
		}
	}
	return score, i == len(pattern)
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

func (b *browser) pick(path string) tea.Cmd {
	if b.pmedia != nil && b.ppath == path {
		return b.onPick(b.pmedia)
	}
	onPick := b.onPick
	return func() tea.Msg {
		m, err := ops.Load(path)
		if err != nil {
			return toastMsg{text: err.Error(), bad: true}
		}
		if cmd := onPick(m); cmd != nil {
			return cmd()
		}
		return nil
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
			// Stale, unless it happens to be the file now under the cursor:
			// then it is exactly what we were about to load anyway.
			if e := b.selected(); e == nil || e.path != m.path {
				return b, nil
			}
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
				return b, b.pick(p)
			}
			var cmd tea.Cmd
			b.input, cmd = b.input.Update(msg)
			return b, cmd
		}
		switch m.String() {
		case "esc":
			if b.filter != "" {
				b.filter = ""
				b.applyFilter()
				return b, b.debounce()
			}
			return b, pop
		case "up":
			if b.cur > 0 {
				b.cur--
			}
			return b, b.debounce()
		case "down":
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
		case "home":
			b.cur = 0
			return b, b.debounce()
		case "end":
			b.cur = maxI(0, len(b.entries)-1)
			return b, b.debounce()
		case "backspace":
			if b.filter != "" {
				b.filter = b.filter[:len(b.filter)-1]
				b.applyFilter()
				return b, b.debounce()
			}
			b.setDir(filepath.Dir(b.dir))
			return b, b.debounce()
		case "left":
			b.setDir(filepath.Dir(b.dir))
			return b, b.debounce()
		case "ctrl+l":
			b.typing = true
			b.input.SetValue(shortenPath(b.dir, 200) + "/")
			b.input.CursorEnd()
			return b, b.input.Focus()
		case "ctrl+r":
			b.refresh()
			return b, tea.Batch(b.debounce(), toast("refreshed"))
		case "ctrl+h":
			b.hidden = !b.hidden
			b.refresh()
			return b, b.debounce()
		case "enter", "right", "tab":
			e := b.selected()
			if e == nil {
				return b, nil
			}
			if e.dir {
				b.setDir(e.path)
				return b, b.debounce()
			}
			if m.String() == "tab" {
				return b, nil
			}
			return b, b.pick(e.path)
		default:
			if m.String() == "~" && b.filter == "" {
				home, _ := os.UserHomeDir()
				b.setDir(home)
				return b, b.debounce()
			}
			if m.Type == tea.KeyRunes && len(m.Runes) > 0 {
				b.filter += string(m.Runes)
				b.applyFilter()
				return b, b.debounce()
			}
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
	portrait := b.st.portrait()

	title := gradient("› "+b.purpose, "#F4A6C6", "#C9A7EB")
	var listW, listH, prevW, prevH int
	if portrait {
		listW, prevW = w-2, w-2
		prevH = (h - 1) * 55 / 100
		listH = h - 1 - prevH - 4 // list panel chrome: 2 borders + 2 header lines
	} else {
		listW = w * 2 / 5
		if listW > 56 {
			listW = 56
		}
		prevW = w - listW - 3
		prevH = h - 1
		listH = prevH - 4
	}
	if listH < 3 {
		listH = 3
	}
	list := b.viewList(listW, listH)
	pv := b.viewPreview(prevW, prevH)
	var body string
	if portrait {
		body = lipgloss.JoinVertical(lipgloss.Left, pv, list)
	} else {
		body = lipgloss.JoinHorizontal(lipgloss.Top, list, " ", pv)
	}
	return lipgloss.NewStyle().Padding(0, 1).Render(lipgloss.JoinVertical(lipgloss.Left, title, body))
}

func (b *browser) viewList(width, listH int) string {
	inner := width - 4
	dirLine := sCyan.Render(shortenPath(b.dir, inner))
	if b.typing {
		b.input.Width = inner - 8
		dirLine = b.input.View()
	}
	filterLine := sDim.Render(fmt.Sprintf("type to filter · %d items", len(b.entries)))
	if b.filter != "" {
		n := len(b.entries)
		word := "matches"
		if n == 1 {
			word = "match"
		}
		filterLine = sPink.Render("› ") + sBold.Render(b.filter) + sDim.Render(fmt.Sprintf("  %d %s", n, word))
	}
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
		avail := inner - 2 - lipgloss.Width(right) - 1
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
		if b.filter != "" {
			lines = append(lines, sDim.Render("  nothing matches"))
		} else {
			lines = append(lines, sDim.Render("  no images here"))
		}
	}
	for len(lines) < listH {
		lines = append(lines, "")
	}
	return sPanelActive.Width(inner + 2).Render(lipgloss.JoinVertical(lipgloss.Left, dirLine, filterLine, strings.Join(lines, "\n")))
}

func (b *browser) viewPreview(width, height int) string {
	inner := width - 4
	bodyH := height - 2
	var pbody string
	switch {
	case b.pmedia != nil:
		m := b.pmedia
		info := kv([][2]string{
			{"size", fmt.Sprintf("%d×%d px", m.Width(), m.Height())},
			{"file", ops.HumanBytes(m.Size) + " " + strings.ToUpper(m.Format)},
			{"frames", frameInfo(m)},
		})
		verdict := slackVerdictLine(m)
		rows := bodyH - 4
		if rows < 2 {
			rows = 2
		}
		b.prev.resize(inner, rows)
		img := lipgloss.Place(inner, rows, lipgloss.Center, lipgloss.Center, b.prev.view())
		pbody = lipgloss.JoinVertical(lipgloss.Left, img, info, verdict)
	case b.loading:
		pbody = lipgloss.Place(inner, bodyH, lipgloss.Center, lipgloss.Center, sDim.Render("loading…"))
	case b.perr != "":
		pbody = lipgloss.Place(inner, bodyH, lipgloss.Center, lipgloss.Center, sRed.Render(b.perr))
	default:
		pbody = lipgloss.Place(inner, bodyH, lipgloss.Center, lipgloss.Center, sDim.Render("move over an image to preview it"))
	}
	return sPanel.Width(inner + 2).Render(pbody)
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
