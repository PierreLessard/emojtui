package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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
	{opCompress, "Compress", "📦", "[c]", "Fit under Slack's 128 KB / 128 px limit, losing as little as possible.", cPink, false},
	{opCrop, "Crop", "🔲", "[x]", "Interactive crop with live preview: square lock, nudge, auto-trim.", cCyan, false},
	{opSqueeze, "GIF Squeeze", "🎬", "[g]", "Shrink GIFs: palette, frame dropping, speed and dithering.", cYellow, true},
	{opMega, "Mega Emoji", "🧩", "[m]", "Slice into a grid of tiles, plus the text to paste in Slack.", cGreen, false},
	{opOverlay, "Overlay", "🎨", "[o]", "Stamp an image onto a still or GIF, on all frames or some.", cBlue, false},
	{opRemoveBG, "Remove Background", "🪄", "[b]", "Make a solid backdrop transparent, tuned live.", cViolet, false},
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

// startOp opens the first screen of an operation. If no file is loaded it
// opens the browser first and resumes afterwards.
func startOp(st *state, id opID) tea.Cmd {
	if id == opOpen {
		return push(newBrowser(st, opNone))
	}
	if st.media == nil {
		return push(newBrowser(st, id))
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
		return push(newOverlayForm(st))
	case opRemoveBG:
		return push(newBGTuner(st))
	}
	return nil
}
