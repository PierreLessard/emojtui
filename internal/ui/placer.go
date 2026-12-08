package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/emojtui/internal/ops"
	"github.com/PierreLessard/emojtui/internal/preview"
)

// placer positions, scales and rotates an overlay on the base
// interactively. On an animated base it can also keyframe the overlay:
// press k on a frame to pin the current pose (angle included) there, step to another frame, move it, and the overlay
// glides between the pins. Once the first key exists every move pins the
// frame being viewed, so the flow is just move · next · move · next.
type placer struct {
	st      *state
	base    *ops.Media // the timeline being drawn on (a still becomes a GIF under an animated overlay)
	over    *ops.Media
	o       ops.OverlayOptions
	frame   int
	step    int
	rotStep int // degrees per r / e press
	playing bool
	tickID  int
}

type placerTickMsg struct{ id int }

func newPlacer(st *state, over *ops.Media, o ops.OverlayOptions) *placer {
	return &placer{st: st, base: ops.OverlayTimeline(st.media, over, o.Animate), over: over, o: o, frame: o.FrameFrom, step: 4, rotStep: 15}
}

func (p *placer) Title() string { return "overlay" }
func (p *placer) Init() tea.Cmd { return nil }
func (p *placer) Hints() []keyHint {
	h := []keyHint{{"←↑↓→", "move"}, {"+/-", "scale"}, {"e/r", "rotate"}, {"o", "opacity"}, {"c", "centre"}, {"[ ]", "step"}}
	if p.base.Animated() {
		h = append(h, keyHint{", .", "frame"}, keyHint{"space", "play"}, keyHint{"k", "keyframe"})
		if p.tracking() {
			h = append(h, keyHint{"x", "drop key"})
		}
	}
	return append(h, keyHint{"⏎", "apply"}, keyHint{"esc", "back"})
}

func (p *placer) tracking() bool { return len(p.o.Keys) > 0 }

func (p *placer) lastFrame() int {
	if p.o.FrameTo < 0 || p.o.FrameTo >= len(p.base.Frames) {
		return len(p.base.Frames) - 1
	}
	return p.o.FrameTo
}

// pose is the overlay's position and scale on the frame being viewed.
func (p *placer) pose() ops.Pose { return p.o.PoseAt(p.frame) }

// setPose applies an edit to the frame being viewed: globally when not
// tracking, otherwise as a keyframe on this frame.
func (p *placer) setPose(ps ops.Pose) {
	if p.tracking() {
		p.o.SetKey(ps.Key(p.frame))
		return
	}
	p.o.SetPose(ps)
}

var rotSteps = []int{1, 5, 15, 45, 90}

func (p *placer) tick() tea.Cmd {
	d := 10
	if p.frame < len(p.base.Delays) {
		d = p.base.Delays[p.frame]
	}
	if d < 2 {
		d = 2
	}
	id := p.tickID
	return tea.Tick(time.Duration(d)*10*time.Millisecond, func(time.Time) tea.Msg { return placerTickMsg{id} })
}

func (p *placer) Update(msg tea.Msg) (screen, tea.Cmd) {
	if t, ok := msg.(placerTickMsg); ok {
		if !p.playing || t.id != p.tickID {
			return p, nil
		}
		p.frame = (p.frame + 1) % len(p.base.Frames)
		return p, p.tick()
	}
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return p, nil
	}
	s := p.step
	ps := p.pose()
	switch k.String() {
	case "esc", "q":
		return p, pop
	case "left", "h":
		ps.X -= s
		p.setPose(ps)
	case "right", "l":
		ps.X += s
		p.setPose(ps)
	case "k":
		return p, p.keyframe()
	case "up":
		ps.Y -= s
		p.setPose(ps)
	case "down", "j":
		ps.Y += s
		p.setPose(ps)
	case "r":
		ps.Angle += p.rotStep
		p.setPose(ps)
	case "e":
		ps.Angle -= p.rotStep
		p.setPose(ps)
	case "0":
		ps.Angle = 0
		p.setPose(ps)
	case "t":
		next := rotSteps[0]
		for _, v := range rotSteps {
			if v > p.rotStep {
				next = v
				break
			}
		}
		p.rotStep = next
		return p, toast(fmt.Sprintf("rotate step %d°", next))
	case "+", "=":
		ps.ScalePct = minI(800, ps.ScalePct+maxI(1, ps.ScalePct/10))
		p.setPose(ps)
	case "-", "_":
		ps.ScalePct = maxI(1, ps.ScalePct-maxI(1, ps.ScalePct/10))
		p.setPose(ps)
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
		w, h := ops.OverlaySize(p.over, ps.ScalePct)
		ps.X, ps.Y = (p.base.Width()-w)/2, (p.base.Height()-h)/2
		p.setPose(ps)
	case "[":
		if p.step > 1 {
			p.step /= 2
		}
	case "]":
		if p.step < 64 {
			p.step *= 2
		}
	case ",":
		p.playing = false
		if p.frame > 0 {
			p.frame--
		}
	case ".":
		p.playing = false
		if p.frame < len(p.base.Frames)-1 {
			p.frame++
		}
	case " ":
		if !p.base.Animated() {
			return p, nil
		}
		p.playing = !p.playing
		p.tickID++
		if p.playing {
			return p, p.tick()
		}
	case "x":
		if !p.tracking() {
			return p, nil
		}
		if _, ok := p.o.KeyAt(p.frame); !ok {
			return p, toast("no key on this frame")
		}
		p.o.DropKey(p.frame)
		if !p.tracking() {
			p.o.SetPose(ps)
			return p, toast("tracking off · overlay is fixed again")
		}
		return p, toast(fmt.Sprintf("key dropped · %d left", len(p.o.Keys)))
	case "K":
		if p.tracking() {
			p.o.Keys = nil
			p.o.SetPose(ps)
			return p, toast("all keys cleared")
		}
	case "enter":
		return p, p.apply()
	}
	return p, nil
}

// keyframe pins the current pose to the frame being viewed.
func (p *placer) keyframe() tea.Cmd {
	if !p.base.Animated() {
		return toast("keyframes need an animated base")
	}
	ps := p.pose()
	first := !p.tracking()
	p.o.SetKey(ps.Key(p.frame))
	if first {
		return toast("keyframe set · step frames with , . and move; each move pins that frame")
	}
	return toast(fmt.Sprintf("keyframe %d of %d pinned at frame %d", keyIndex(p.o, p.frame)+1, len(p.o.Keys), p.frame+1))
}

func keyIndex(o ops.OverlayOptions, frame int) int {
	for i, k := range o.Keys {
		if k.Frame == frame {
			return i
		}
	}
	return -1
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

// timeline draws the frames as a strip: keys as ◆, the viewed frame as ●,
// frames outside the affected range dimmed.
func (p *placer) timeline(width int) string {
	n := len(p.base.Frames)
	if n < 2 || width < 8 {
		return ""
	}
	cols := minI(width, n)
	cells := make([]string, cols)
	for c := 0; c < cols; c++ {
		lo := c * n / cols
		hi := (c+1)*n/cols - 1
		ch, style := "─", sDim
		if lo >= p.o.FrameFrom && lo <= p.lastFrame() {
			style = lipgloss.NewStyle().Foreground(cBlue)
		}
		for _, k := range p.o.Keys {
			if k.Frame >= lo && k.Frame <= hi {
				ch, style = "◆", lipgloss.NewStyle().Foreground(cPink).Bold(true)
			}
		}
		if p.frame >= lo && p.frame <= hi {
			ch, style = "●", lipgloss.NewStyle().Foreground(cViolet).Bold(true)
		}
		cells[c] = style.Render(ch)
	}
	return strings.Join(cells, "")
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
		rows = h - 17
	}
	if rows < 4 {
		rows = 4
	}
	base := p.base.Frames[p.frame]
	inRange := p.frame >= p.o.FrameFrom && p.frame <= p.lastFrame()
	ps := p.pose()
	var img *image.NRGBA
	if inRange {
		of := 0
		if p.o.Animate {
			of = p.frame - p.o.FrameFrom
		}
		o := p.o
		o.SetPose(ps)
		img = ops.Stamp(base, p.over, of, o)
	} else {
		img = base
	}
	main := lipgloss.Place(mainW, rows, lipgloss.Center, lipgloss.Center, preview.Render(img, mainW, rows, true))

	ow, oh := ops.OverlaySize(p.over, ps.ScalePct)
	animated := p.base.Animated()
	frameLine := "still"
	if animated {
		frameLine = fmt.Sprintf("%d / %d", p.frame+1, len(p.base.Frames))
		if p.playing {
			frameLine += " " + sPink.Render("▶")
		}
		if !inRange {
			frameLine += " " + sDim.Render("(not affected)")
		}
	}
	rangeLine := "all"
	if p.o.FrameFrom != 0 || p.lastFrame() != len(p.base.Frames)-1 {
		rangeLine = fmt.Sprintf("%d – %d", p.o.FrameFrom+1, p.lastFrame()+1)
	}
	thumbRows := minI(8, rows/3)
	thumbW := sideW - 4
	if portrait {
		thumbW, thumbRows = 24, 8
	}
	thumb := lipgloss.Place(thumbW, thumbRows, lipgloss.Center, lipgloss.Center, preview.Render(p.over.First(), thumbW, thumbRows, true))
	pairs := [][2]string{
		{"overlay", filepath.Base(p.over.Path)},
		{"size", fmt.Sprintf("%d × %d px (%d%%)", ow, oh, ps.ScalePct)},
		{"position", fmt.Sprintf("%d, %d", ps.X, ps.Y)},
		{"rotation", angleLabel(ps.Angle)},
		{"opacity", fmt.Sprintf("%d%%", p.o.Opacity)},
		{"frames", rangeLine},
		{"viewing", frameLine},
		{"step", fmt.Sprintf("%d px · %d°", p.step, p.rotStep)},
	}
	if animated {
		track := sDim.Render("off · k pins this frame")
		if p.tracking() {
			if i := keyIndex(p.o, p.frame); i >= 0 {
				track = sPink.Render("◆") + fmt.Sprintf(" key %d of %d on this frame", i+1, len(p.o.Keys))
			} else {
				track = fmt.Sprintf("%d keys · tweened here", len(p.o.Keys))
			}
		}
		pairs = append(pairs, [2]string{"tracking", track})
	}
	info := kv(pairs)
	var side string
	if portrait {
		side = sPanel.Width(sideW - 2).Render(lipgloss.JoinHorizontal(lipgloss.Top, thumb, "  ", lipgloss.JoinVertical(lipgloss.Left, gradient("› overlay", "#9CC7E8", "#C9A7EB"), info)))
	} else {
		parts := []string{gradient("› overlay", "#9CC7E8", "#C9A7EB"), thumb, "", info}
		if tl := p.timeline(sideW - 4); tl != "" {
			parts = append(parts, "", tl)
		}
		side = sPanel.Width(sideW - 2).Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
	}
	hint := "place it, then press enter"
	if animated {
		hint = "place it · k keyframes it per frame · enter applies"
	}
	title := opByID(opOverlay).title(p.st.ascii, hint)
	body := lipgloss.JoinHorizontal(lipgloss.Top, sPanelActive.Render(main), " ", side)
	if portrait {
		body = lipgloss.JoinVertical(lipgloss.Left, sPanelActive.Render(main), side)
	}
	return lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left, title, "", body))
}

// angleLabel shows an angle, counting whole turns when there are any
// (keyframed spins go past 360°).
func angleLabel(a int) string {
	s := fmt.Sprintf("%d°", a)
	switch t := a / 360; {
	case t == 1 || t == -1:
		s += sDim.Render(fmt.Sprintf(" (%+d turn)", t))
	case t != 0:
		s += sDim.Render(fmt.Sprintf(" (%+d turns)", t))
	}
	return s
}
