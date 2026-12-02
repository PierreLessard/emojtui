package ui

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
)

// Palette: mochi. Sakura, ube, matcha, kinako and azuki on a dark ink plate.
var (
	cPink   = lipgloss.Color("#F4A6C6")
	cViolet = lipgloss.Color("#C9A7EB")
	cCyan   = lipgloss.Color("#A6D8F0")
	cGreen  = lipgloss.Color("#A8D5A2")
	cYellow = lipgloss.Color("#F2DDA4")
	cRed    = lipgloss.Color("#E07A8A")
	cBlue   = lipgloss.Color("#9CC7E8")
	cText   = lipgloss.Color("#F3EEF4")
	cMuted  = lipgloss.Color("#CFC6DA")
	cDim    = lipgloss.Color("#A399B3")
	cBorder = lipgloss.Color("#6E6488")
	cInk    = lipgloss.Color("#1E1A25")
	cPanel  = lipgloss.Color("#2A2433")
)

var (
	sText   = lipgloss.NewStyle().Foreground(cText)
	sMuted  = lipgloss.NewStyle().Foreground(cMuted)
	sDim    = lipgloss.NewStyle().Foreground(cDim)
	sBold   = lipgloss.NewStyle().Foreground(cText).Bold(true)
	sAccent = lipgloss.NewStyle().Foreground(cViolet).Bold(true)
	sPink   = lipgloss.NewStyle().Foreground(cPink).Bold(true)
	sCyan   = lipgloss.NewStyle().Foreground(cCyan)
	sGreen  = lipgloss.NewStyle().Foreground(cGreen).Bold(true)
	sYellow = lipgloss.NewStyle().Foreground(cYellow)
	sRed    = lipgloss.NewStyle().Foreground(cRed).Bold(true)

	sPanel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cBorder).
		Padding(0, 1)
	sPanelActive = sPanel.BorderForeground(cViolet)

	sKey  = lipgloss.NewStyle().Foreground(cInk).Background(cViolet).Bold(true).Padding(0, 1)
	sKeyD = lipgloss.NewStyle().Foreground(cMuted)

	sBadgeOK   = lipgloss.NewStyle().Foreground(cInk).Background(cGreen).Bold(true).Padding(0, 1)
	sBadgeBad  = lipgloss.NewStyle().Foreground(cText).Background(cRed).Bold(true).Padding(0, 1)
	sBadgeInfo = lipgloss.NewStyle().Foreground(cInk).Background(cCyan).Bold(true).Padding(0, 1)
	sBadgeWarn = lipgloss.NewStyle().Foreground(cInk).Background(cYellow).Bold(true).Padding(0, 1)
	sChip      = lipgloss.NewStyle().Foreground(cText).Background(cPanel).Padding(0, 1)
)

// hexToRGB parses "#RRGGBB".
func hexToRGB(h string) (int, int, int) {
	var r, g, b int
	fmt.Sscanf(strings.TrimPrefix(h, "#"), "%02x%02x%02x", &r, &g, &b)
	return r, g, b
}

// gradient colours each rune of s along the given colour stops.
func gradient(s string, stops ...string) string {
	runes := []rune(s)
	if len(runes) == 0 || len(stops) == 0 {
		return s
	}
	if len(stops) == 1 {
		return lipgloss.NewStyle().Foreground(lipgloss.Color(stops[0])).Render(s)
	}
	var sb strings.Builder
	n := len(runes)
	for i, r := range runes {
		if r == ' ' || r == '\n' {
			sb.WriteRune(r)
			continue
		}
		t := float64(i) / float64(maxI(n-1, 1)) * float64(len(stops)-1)
		k := int(t)
		if k >= len(stops)-1 {
			k = len(stops) - 2
		}
		f := t - float64(k)
		r1, g1, b1 := hexToRGB(stops[k])
		r2, g2, b2 := hexToRGB(stops[k+1])
		c := fmt.Sprintf("#%02x%02x%02x", lerp(r1, r2, f), lerp(g1, g2, f), lerp(b1, b2, f))
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render(string(r)))
	}
	return sb.String()
}

// gradientLines applies the same horizontal gradient to multiple lines.
func gradientLines(lines []string, stops ...string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = gradient(l, stops...)
	}
	return strings.Join(out, "\n")
}

func lerp(a, b int, f float64) int { return int(float64(a) + (float64(b)-float64(a))*f + 0.5) }

func maxI(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minI(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// banner is the emojtui wordmark.
var bannerLines = []string{
	"                     ▄    ▄          ▄",
	"█▀▀█  █▀▄▀█  █▀▀█    █  ▀█▀  █  █  █",
	"▀▄▄▄  █ ▀ █  █▄▄█  ▄▄█   █▄  ▀▄▄█  █",
}

func banner() string {
	return gradientLines(bannerLines, "#F4A6C6", "#C9A7EB", "#A8D5A2")
}

// swatch renders a colour as a small coloured block.
func swatch(c color.NRGBA) string {
	hex := fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Render("██") + " " + sMuted.Render(hex)
}

// keyHint is one entry of the footer key bar.
type keyHint struct{ key, desc string }

func keybar(hints []keyHint, width int) string {
	var parts []string
	for i, h := range hints {
		// keys drift from sakura to ube across the bar
		t := float64(i) / float64(maxI(len(hints)-1, 1))
		r1, g1, b1 := hexToRGB("#F4A6C6")
		r2, g2, b2 := hexToRGB("#C9A7EB")
		col := lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", lerp(r1, r2, t), lerp(g1, g2, t), lerp(b1, b2, t)))
		parts = append(parts, sKey.Background(col).Render(h.key)+" "+sKeyD.Render(h.desc))
	}
	s := strings.Join(parts, "  ")
	if width > 0 && lipgloss.Width(s) > width {
		// drop from the end until it fits
		for len(parts) > 1 && lipgloss.Width(strings.Join(parts, "  ")) > width {
			parts = parts[:len(parts)-1]
		}
		s = strings.Join(parts, "  ")
	}
	return s
}

// hr draws a dim horizontal rule.
func hr(width int) string {
	if width < 1 {
		return ""
	}
	return sDim.Render(strings.Repeat("─", width))
}

// kv renders a key/value table with aligned keys.
func kv(rows [][2]string) string {
	w := 0
	for _, r := range rows {
		w = maxI(w, lipgloss.Width(r[0]))
	}
	var lines []string
	for _, r := range rows {
		lines = append(lines, sMuted.Render(padRight(r[0], w))+"  "+sText.Render(r[1]))
	}
	return strings.Join(lines, "\n")
}

func padRight(s string, w int) string {
	for lipgloss.Width(s) < w {
		s += " "
	}
	return s
}

// formTheme builds a huh theme on the emojtui palette.
func formTheme() *huh.Theme {
	t := huh.ThemeBase()
	t.Focused.Base = t.Focused.Base.BorderForeground(cViolet)
	t.Focused.Title = t.Focused.Title.Foreground(cViolet).Bold(true)
	t.Focused.Description = t.Focused.Description.Foreground(cMuted)
	t.Focused.ErrorIndicator = t.Focused.ErrorIndicator.Foreground(cRed)
	t.Focused.ErrorMessage = t.Focused.ErrorMessage.Foreground(cRed)
	t.Focused.SelectSelector = t.Focused.SelectSelector.Foreground(cPink)
	t.Focused.NextIndicator = t.Focused.NextIndicator.Foreground(cPink)
	t.Focused.PrevIndicator = t.Focused.PrevIndicator.Foreground(cPink)
	t.Focused.Option = t.Focused.Option.Foreground(cText)
	t.Focused.SelectedOption = t.Focused.SelectedOption.Foreground(cGreen)
	t.Focused.SelectedPrefix = t.Focused.SelectedPrefix.Foreground(cGreen)
	t.Focused.UnselectedOption = t.Focused.UnselectedOption.Foreground(cText)
	t.Focused.UnselectedPrefix = t.Focused.UnselectedPrefix.Foreground(cDim)
	t.Focused.FocusedButton = t.Focused.FocusedButton.Foreground(cInk).Background(cViolet).Bold(true)
	t.Focused.BlurredButton = t.Focused.BlurredButton.Foreground(cText).Background(cBorder)
	t.Focused.TextInput.Cursor = t.Focused.TextInput.Cursor.Foreground(cPink)
	t.Focused.TextInput.Placeholder = t.Focused.TextInput.Placeholder.Foreground(cDim)
	t.Focused.TextInput.Prompt = t.Focused.TextInput.Prompt.Foreground(cPink)
	t.Focused.TextInput.Text = t.Focused.TextInput.Text.Foreground(cText)
	t.Focused.Directory = t.Focused.Directory.Foreground(cCyan)
	t.Focused.File = t.Focused.File.Foreground(cText)
	t.Focused.NoteTitle = t.Focused.NoteTitle.Foreground(cViolet).Bold(true)

	t.Blurred = t.Focused
	t.Blurred.Base = t.Blurred.Base.BorderStyle(lipgloss.HiddenBorder())
	t.Blurred.Title = t.Blurred.Title.Foreground(cMuted).Bold(false)
	t.Blurred.NextIndicator = t.Blurred.NextIndicator.Foreground(lipgloss.NoColor{})
	t.Blurred.PrevIndicator = t.Blurred.PrevIndicator.Foreground(lipgloss.NoColor{})
	t.Help.ShortKey = t.Help.ShortKey.Foreground(cMuted)
	t.Help.ShortDesc = t.Help.ShortDesc.Foreground(cDim)
	t.Help.ShortSeparator = t.Help.ShortSeparator.Foreground(cDim)
	return t
}
