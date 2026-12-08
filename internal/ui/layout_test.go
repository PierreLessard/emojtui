package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/emojtui/internal/ops"
)

func testMedia(w, h, frames int) *ops.Media {
	m := &ops.Media{Format: "png", Path: "/tmp/x/test.png", Size: 12345}
	for i := 0; i < frames; i++ {
		f := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				f.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), uint8(i * 40), 255})
			}
		}
		m.Frames = append(m.Frames, f)
		m.Delays = append(m.Delays, 5)
	}
	if frames > 1 {
		m.Format = "gif"
	}
	return m
}

// checkFits asserts no rendered line is wider than the state width and the
// view is not taller than the body.
func checkFits(t *testing.T, name string, st *state, view string) {
	t.Helper()
	lines := strings.Split(strings.TrimRight(view, "\n"), "\n")
	for i, l := range lines {
		if w := lipgloss.Width(l); w > st.width {
			t.Errorf("%s: line %d is %d wide (> %d)", name, i, w, st.width)
		}
	}
	// below 100 columns the app clips height instead of reflowing
	if len(lines) > st.bodyHeight() && st.width >= 100 {
		t.Errorf("%s: %d lines (> body %d)", name, len(lines), st.bodyHeight())
	}
}

func TestScreensFit(t *testing.T) {
	for _, size := range [][2]int{{150, 42}, {100, 30}, {80, 24}, {100, 70}, {120, 100}} {
		for _, frames := range []int{1, 6} {
			st := &state{width: size[0], height: size[1], media: testMedia(900, 600, frames)}
			name := func(s string) string {
				return s + "@" + lipgloss.NewStyle().Render(itoa(size[0])) + "x" + itoa(size[1])
			}
			h := newHome(st)
			h.Init()
			checkFits(t, name("home"), st, h.View())

			c := newCropper(st)
			checkFits(t, name("crop"), st, c.View())

			b := newBGTuner(st)
			checkFits(t, name("bg"), st, b.View())

			over := testMedia(100, 100, 1)
			p := newPlacer(st, over, ops.OverlayOptions{ScalePct: 50, Opacity: 100, FrameTo: -1})
			checkFits(t, name("placer"), st, p.View())

			ro := newRotator(st)
			ro.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
			ro.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
			ro.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
			checkFits(t, name("rotate"), st, ro.View())

			enc, _ := ops.Encode(ops.Fit(st.media, 128))
			r := newResult(st, &jobResult{op: opByID(opCompress), before: st.media, after: ops.Fit(st.media, 128), encoded: enc, outPath: "/tmp/x/test-compressed.png"})
			checkFits(t, name("result"), st, r.View())

			f := newCompressForm(st).(*formScreen)
			f.Init()
			checkFits(t, name("form"), st, f.View())

			br := newBrowser(st, "open", func(*ops.Media) tea.Cmd { return nil })
			br.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			checkFits(t, name("browse"), st, br.View())
		}
	}
}

func itoa(n int) string { return fmt.Sprint(n) }

// TestNoOrphanRows catches half-block rows that wrapped inside a panel: a
// wrapped row leaves a line holding only a couple of block glyphs.
func TestNoOrphanRows(t *testing.T) {
	st := &state{width: 150, height: 42, media: testMedia(900, 600, 1)}
	enc, _ := ops.Encode(ops.Fit(st.media, 128))
	r := newResult(st, &jobResult{op: opByID(opCompress), before: st.media, after: ops.Fit(st.media, 128), encoded: enc, outPath: "/tmp/x/out.png"})
	app := &App{st: st, stack: []screen{newHome(st), r}, ready: true}
	for name, view := range map[string]string{"screen": r.View(), "app": app.View()} {
		for i, l := range strings.Split(view, "\n") {
			for _, seg := range strings.Split(ansiStrip(l), "│") {
				seg = strings.TrimSpace(seg)
				if n := strings.Count(seg, "▀"); n > 0 && n < 6 && len([]rune(seg)) == n {
					t.Errorf("%s: line %d has a wrapped block row: %q", name, i, seg)
				}
			}
		}
	}
}

func ansiStrip(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == 0x1b:
			in = true
		case in && r == 'm':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func TestKittyPlaceholderWidth(t *testing.T) {
	// placeholder rows must measure exactly `cols` cells or panels wrap
	for _, cols := range []int{1, 10, 57} {
		s := kittyCellsForTest(7, cols, 2)
		for _, l := range strings.Split(s, "\n") {
			if w := lipgloss.Width(l); w != cols {
				t.Fatalf("placeholder row measures %d, want %d", w, cols)
			}
		}
	}
}
