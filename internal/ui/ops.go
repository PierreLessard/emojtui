package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/emojtui/internal/ops"
)

type opID int

const (
	opNone opID = iota
	opCompress
	opCrop
	opSqueeze
	opMega
	opOverlay
	opRemoveBG
	opRotate
	opOpen
)

type opDef struct {
	id    opID
	name  string
	icon  string // emoji
	glyph string // ascii fallback
	blurb string
	color lipgloss.Color
	gif   bool // requires an animated input
}

var opDefs = []opDef{
	{opCompress, "Compress", "📦", "[c]", "Stills and GIFs. Fits under Slack's 128 KB / 128 px with the least loss.", cPink, false},
	{opCrop, "Crop", "🔲", "[x]", "Interactive crop with live preview: square lock, nudge, auto-trim.", cCyan, false},
	{opSqueeze, "GIF Squeeze", "🎬", "[g]", "GIFs only. Hands-on knobs: palette, frame dropping, speed, dither.", cYellow, true},
	{opMega, "Mega Emoji", "🧩", "[m]", "Slice into a grid of tiles, plus the text to paste in Slack.", cGreen, false},
	{opOverlay, "Overlay", "🎨", "[o]", "Stamp an image or GIF onto a still or GIF, on all frames or some.", cBlue, false},
	{opRemoveBG, "Remove Background", "🪄", "[b]", "Key out a solid backdrop, erase blocks by hand, tune it live.", cViolet, false},
	{opRotate, "Rotate", "🔄", "[r]", "Turn a still or GIF, spin it, or keyframe the angle per frame.", cYellow, false},
}

func opByID(id opID) opDef {
	for _, o := range opDefs {
		if o.id == id {
			return o
		}
	}
	return opDef{}
}

func (o opDef) badge(ascii bool) string {
	if ascii {
		return lipgloss.NewStyle().Foreground(o.color).Bold(true).Render(o.glyph)
	}
	return o.icon
}

func (o opDef) title(ascii bool, extra string) string {
	s := o.badge(ascii) + "  " + gradient("› "+o.name, string(o.color), "#C9A7EB")
	if extra != "" {
		s += sDim.Render("  " + extra)
	}
	return s
}

// startOp opens the first screen of an operation. If no file is loaded it
// opens the browser first and resumes afterwards.
func startOp(st *state, id opID) tea.Cmd {
	if id == opOpen || st.media == nil {
		then := id
		if then == opOpen {
			then = opNone
		}
		return push(newBrowser(st, "open a file", func(m *ops.Media) tea.Cmd {
			return func() tea.Msg { return mediaLoadedMsg{media: m, then: then} }
		}))
	}
	def := opByID(id)
	if def.gif && !st.media.Animated() {
		return toastErr("GIF Squeeze needs an animated GIF; use Compress for stills")
	}
	switch id {
	case opCompress:
		return push(newCompressForm(st))
	case opCrop:
		return push(newCropper(st))
	case opSqueeze:
		return push(newSqueezeForm(st))
	case opMega:
		return push(newMegaForm(st))
	case opOverlay:
		return push(newBrowser(st, "pick the overlay image", func(over *ops.Media) tea.Cmd {
			return replace(newOverlayForm(st, over))
		}))
	case opRemoveBG:
		return push(newBGTuner(st))
	case opRotate:
		return push(newRotator(st))
	}
	return nil
}
