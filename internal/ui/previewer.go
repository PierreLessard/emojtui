package ui

import (
	"image"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/PierreLessard/emojtui-private/internal/ops"
	"github.com/PierreLessard/emojtui-private/internal/preview"
)

var previewSeq int

// previewer displays a Media in a box, animating GIFs.
type previewer struct {
	media   *ops.Media
	frame   int
	id      int
	playing bool
	checker bool
	cols    int
	rows    int
	cache   map[int]string // rendered frames at current size
	gen     int            // preview.Gen() the cache was built for
}

type frameTickMsg struct{ id int }

func newPreviewer(m *ops.Media) *previewer {
	previewSeq++
	return &previewer{media: m, id: previewSeq, checker: true, cache: map[int]string{}}
}

// set swaps the media and restarts playback.
func (p *previewer) set(m *ops.Media) tea.Cmd {
	previewSeq++
	p.id = previewSeq
	p.media = m
	p.frame = 0
	p.cache = map[int]string{}
	return p.play()
}

func (p *previewer) play() tea.Cmd {
	if p.media == nil || !p.media.Animated() {
		p.playing = false
		return nil
	}
	p.playing = true
	return p.tick()
}

func (p *previewer) tick() tea.Cmd {
	d := 10
	if p.frame < len(p.media.Delays) {
		d = p.media.Delays[p.frame]
	}
	if d < 2 {
		d = 2
	}
	id := p.id
	return tea.Tick(time.Duration(d)*10*time.Millisecond, func(time.Time) tea.Msg { return frameTickMsg{id} })
}

// update advances animation on its own tick messages.
func (p *previewer) update(msg tea.Msg) tea.Cmd {
	if t, ok := msg.(frameTickMsg); ok && t.id == p.id && p.playing && p.media != nil {
		p.frame = (p.frame + 1) % len(p.media.Frames)
		return p.tick()
	}
	return nil
}

// resize sets the box size in cells.
func (p *previewer) resize(cols, rows int) {
	if cols != p.cols || rows != p.rows {
		p.cols, p.rows = cols, rows
		p.cache = map[int]string{}
	}
}

// view renders the current frame fitted into the box.
func (p *previewer) view() string {
	if p.media == nil || p.cols < 1 || p.rows < 1 {
		return ""
	}
	if g := preview.Gen(); g != p.gen {
		p.gen = g
		p.cache = map[int]string{}
	}
	if s, ok := p.cache[p.frame]; ok {
		return s
	}
	f := p.media.Frames[p.frame]
	s := preview.Render(f, p.cols, p.rows, p.checker)
	p.cache[p.frame] = s
	return s
}

// previewStill renders the first frame of m into cols×rows.
func previewStill(m *ops.Media, cols, rows int) string {
	if m == nil || cols < 1 || rows < 1 {
		return ""
	}
	return preview.Render(m.First(), cols, rows, true)
}

// current returns the frame being displayed.
func (p *previewer) current() *image.NRGBA {
	if p.media == nil {
		return nil
	}
	return p.media.Frames[p.frame]
}
