package ui

import (
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/emojtui/internal/ops"
	"github.com/PierreLessard/emojtui/internal/preview"
)

// rotator turns the whole image or GIF with a live preview. Every frame can
// get its own angle: spin adds whole turns spread over the loop (a still
// that spins becomes a GIF), and on a GIF k pins the angle to the frame
// being viewed so it tweens between keys, like the overlay placer.
type rotator struct {
	st      *state
	o       ops.RotateOptions
	small   *ops.Media // the media shrunk for fast previews
	frame   int
	rotStep int
	playing bool
	tickID  int
}

type rotatorTickMsg struct{ id int }

var (
	spinCycle   = []int{0, 1, 2, -1, -2}
	spinFrameCs = []int{8, 12, 16, 24, 36}
)

func newRotator(st *state) *rotator {
	r := &rotator{st: st, rotStep: 15, o: ops.RotateOptions{Expand: false, SpinFrames: 12, SpinDelay: 6}}
	// Previews rotate a copy no bigger than 256 px: real pixels are only
	// needed for the final render.
	r.small = ops.Fit(st.media, 256)
	return r
}

func (r *rotator) Title() string { return "rotate" }
func (r *rotator) Init() tea.Cmd {
	if r.timeline().Animated() {
		r.playing = true
		return r.tick()
	}
	return nil
}

func (r *rotator) Hints() []keyHint {
	h := []keyHint{{"e/r", "rotate"}, {"t", "step"}, {"0", "upright"}, {"s", "spin"}, {"f", "fit canvas"}}
	if r.st.media.Animated() {
		h = append(h, keyHint{", .", "frame"}, keyHint{"space", "play"}, keyHint{"k", "keyframe"})
		if len(r.o.Keys) > 0 {
			h = append(h, keyHint{"x", "drop key"})
		}
	} else if r.o.Turns != 0 {
		h = append(h, keyHint{"n", "frames"}, keyHint{"space", "play"})
	}
	return append(h, keyHint{"⏎", "apply"}, keyHint{"esc", "back"})
}

func (r *rotator) timeline() *ops.Media { return ops.RotateTimeline(r.st.media, r.o) }
func (r *rotator) nFrames() int         { return len(r.timeline().Frames) }

func (r *rotator) tick() tea.Cmd {
	d := 10
	if tl := r.timeline(); r.frame < len(tl.Delays) {
		d = tl.Delays[r.frame]
	}
	if d < 2 {
		d = 2
	}
	id := r.tickID
	return tea.Tick(time.Duration(d)*10*time.Millisecond, func(time.Time) tea.Msg { return rotatorTickMsg{id} })
}

// angle edits the frame being viewed: globally without keys, otherwise
// as a key on this frame.
func (r *rotator) setAngle(a int) {
	if len(r.o.Keys) > 0 {
		r.o.SetKey(ops.AngleKey{Frame: r.frame, Angle: a})
		return
	}
	r.o.Angle = a
}

func (r *rotator) baseAngle() int { return int(math.Round(r.o.BaseAngleAt(r.frame))) }

func (r *rotator) restart() tea.Cmd {
	n := r.nFrames()
	if r.frame >= n {
		r.frame = 0
	}
	r.tickID++
	r.playing = n > 1
	if r.playing {
		return r.tick()
	}
	return nil
}

func (r *rotator) Update(msg tea.Msg) (screen, tea.Cmd) {
	if t, ok := msg.(rotatorTickMsg); ok {
		if !r.playing || t.id != r.tickID {
			return r, nil
		}
		r.frame = (r.frame + 1) % r.nFrames()
		return r, r.tick()
	}
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return r, nil
	}
	animated := r.st.media.Animated()
	switch k.String() {
	case "esc", "q":
		return r, pop
	case "r", "right", "l":
		r.setAngle(r.baseAngle() + r.rotStep)
	case "e", "left", "h":
		r.setAngle(r.baseAngle() - r.rotStep)
	case "0":
		r.setAngle(0)
	case "t", "[", "]":
		next := rotSteps[0]
		for _, v := range rotSteps {
			if v > r.rotStep {
				next = v
				break
			}
		}
		r.rotStep = next
	case "s":
		i := 0
		for j, v := range spinCycle {
			if v == r.o.Turns {
				i = j
			}
		}
		r.o.Turns = spinCycle[(i+1)%len(spinCycle)]
		return r, tea.Batch(r.restart(), toast(spinLabel(r.o.Turns)))
	case "n":
		if animated || r.o.Turns == 0 {
			return r, nil
		}
		i := 0
		for j, v := range spinFrameCs {
			if v == r.o.SpinFrames {
				i = j
			}
		}
		r.o.SpinFrames = spinFrameCs[(i+1)%len(spinFrameCs)]
		return r, r.restart()
	case "f":
		r.o.Expand = !r.o.Expand
	case ",":
		r.playing = false
		if r.frame > 0 {
			r.frame--
		}
	case ".":
		r.playing = false
		if r.frame < r.nFrames()-1 {
			r.frame++
		}
	case " ":
		if r.nFrames() < 2 {
			return r, nil
		}
		r.playing = !r.playing
		r.tickID++
		if r.playing {
			return r, r.tick()
		}
	case "k":
		if !animated {
			return r, toast("keyframes need a GIF · s spins a still instead")
		}
		first := len(r.o.Keys) == 0
		r.o.SetKey(ops.AngleKey{Frame: r.frame, Angle: r.baseAngle()})
		if first {
			return r, toast("keyframe set · step frames with , . and rotate; each turn pins that frame")
		}
		return r, toast(fmt.Sprintf("%d keys", len(r.o.Keys)))
	case "x":
		a := r.baseAngle()
		if !r.o.DropKey(r.frame) {
			return r, toast("no key on this frame")
		}
		if len(r.o.Keys) == 0 {
			r.o.Angle = a
			return r, toast("keys gone · one angle for every frame again")
		}
	case "K":
		if len(r.o.Keys) > 0 {
			r.o.Angle = r.baseAngle()
			r.o.Keys = nil
			return r, toast("all keys cleared")
		}
	case "enter":
		return r, r.apply()
	}
	return r, nil
}

func spinLabel(turns int) string {
	switch {
	case turns == 0:
		return "no spin"
	case turns > 0:
		return fmt.Sprintf("spins %d× clockwise per loop", turns)
	default:
		return fmt.Sprintf("spins %d× anticlockwise per loop", -turns)
	}
}

func (r *rotator) apply() tea.Cmd {
	st, o := r.st, r.o
	media := st.media
	op := opByID(opRotate)
	return push(newWork(st, op, func(report func(ops.Step)) (*jobResult, error) {
		out := ops.Rotate(media, o)
		e, err := ops.Encode(out)
		if err != nil {
			return nil, err
		}
		report(ops.Step{Label: fmt.Sprintf("rotate %d×%d · %d frames", out.Width(), out.Height(), len(out.Frames)), Bytes: int64(len(e.Data)), OK: ops.CheckSlack(e).Fits})
		return &jobResult{op: op, before: media, after: out, encoded: e, outPath: ops.OutputPath(media.Path, "rotated", e.Ext())}, nil
	}))
}

// timelineStrip draws the frames with keys as ◆ and the viewed frame as ●.
func (r *rotator) timelineStrip(width int) string {
	n := r.nFrames()
	if n < 2 || width < 8 {
		return ""
	}
	cols := minI(width, n)
	cells := make([]string, cols)
	for c := 0; c < cols; c++ {
		lo, hi := c*n/cols, (c+1)*n/cols-1
		ch, style := "─", lipgloss.NewStyle().Foreground(cBlue)
		for _, k := range r.o.Keys {
			if k.Frame >= lo && k.Frame <= hi {
				ch, style = "◆", lipgloss.NewStyle().Foreground(cPink).Bold(true)
			}
		}
		if r.frame >= lo && r.frame <= hi {
			ch, style = "●", lipgloss.NewStyle().Foreground(cViolet).Bold(true)
		}
		cells[c] = style.Render(ch)
	}
	return strings.Join(cells, "")
}

func (r *rotator) View() string {
	w, h := r.st.width, r.st.bodyHeight()
	portrait := r.st.portrait()
	sideW := minI(38, w/3)
	mainW := w - sideW - 9
	rows := h - 6
	if portrait {
		sideW = w - 4
		mainW = w - 8
		rows = h - 15
	}
	if rows < 4 {
		rows = 4
	}
	n := r.nFrames()
	if r.frame >= n {
		r.frame = 0
	}
	var img *image.NRGBA = ops.RotateFrameAt(r.small, r.o, r.frame)
	main := lipgloss.Place(mainW, rows, lipgloss.Center, lipgloss.Center, preview.Render(img, mainW, rows, true))

	ow, oh := ops.RotateSize(r.st.media, r.o)
	canvas := "keep size · corners clip"
	if r.o.Expand {
		canvas = "grow to fit"
	}
	frameLine := "still"
	if n > 1 {
		frameLine = fmt.Sprintf("%d / %d", r.frame+1, n)
		if r.playing {
			frameLine += " " + sPink.Render("▶")
		}
	}
	pairs := [][2]string{
		{"angle", angleLabel(r.baseAngle())},
		{"this frame", fmt.Sprintf("%.0f°", r.o.AngleAt(r.frame, n))},
		{"step", fmt.Sprintf("%d°", r.rotStep)},
		{"spin", spinLabel(r.o.Turns)},
		{"canvas", canvas},
		{"output", fmt.Sprintf("%d × %d px", ow, oh)},
		{"frame", frameLine},
	}
	if !r.st.media.Animated() && r.o.Turns != 0 {
		pairs = append(pairs, [2]string{"becomes", fmt.Sprintf("GIF · %d frames (n)", n)})
	}
	if r.st.media.Animated() {
		track := sDim.Render("off · k pins this frame")
		if len(r.o.Keys) > 0 {
			if _, on := keyAngle(r.o, r.frame); on {
				track = sPink.Render("◆") + fmt.Sprintf(" key on this frame · %d keys", len(r.o.Keys))
			} else {
				track = fmt.Sprintf("%d keys · tweened here", len(r.o.Keys))
			}
		}
		pairs = append(pairs, [2]string{"keys", track})
	}
	info := kv(pairs)
	head := gradient("› rotate", "#F2DDA4", "#C9A7EB")
	var side string
	if portrait {
		side = sPanel.Width(sideW - 2).Render(lipgloss.JoinVertical(lipgloss.Left, head, info))
	} else {
		parts := []string{head, "", info}
		if tl := r.timelineStrip(sideW - 4); tl != "" {
			parts = append(parts, "", tl)
		}
		side = sPanel.Width(sideW - 2).Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
	}
	hint := "e/r turn it · s spins it · enter applies"
	if r.st.media.Animated() {
		hint = "e/r turn it · k keyframes the angle per frame · enter applies"
	}
	title := opByID(opRotate).title(r.st.ascii, hint)
	body := lipgloss.JoinHorizontal(lipgloss.Top, sPanelActive.Render(main), " ", side)
	if portrait {
		body = lipgloss.JoinVertical(lipgloss.Left, sPanelActive.Render(main), side)
	}
	return lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left, title, "", body))
}

func keyAngle(o ops.RotateOptions, frame int) (int, bool) {
	for _, k := range o.Keys {
		if k.Frame == frame {
			return k.Angle, true
		}
	}
	return 0, false
}
