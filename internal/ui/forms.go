package ui

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"

	"github.com/PierreLessard/moji-private/internal/ops"
)

// formScreen hosts a huh form on the left and the live preview on the right.
type formScreen struct {
	st     *state
	op     opDef
	form   *huh.Form
	prev   *previewer
	onDone func() tea.Cmd
	intro  string
}

func newFormScreen(st *state, op opDef, intro string, form *huh.Form, onDone func() tea.Cmd) *formScreen {
	form = form.WithTheme(formTheme()).WithShowHelp(false)
	return &formScreen{st: st, op: op, form: form, prev: newPreviewer(st.media), onDone: onDone, intro: intro}
}

func (f *formScreen) Title() string { return f.op.name }
func (f *formScreen) Hints() []keyHint {
	return []keyHint{{"↑↓/tab", "fields"}, {"←→/space", "change"}, {"⏎", "next"}, {"esc", "back"}}
}

func (f *formScreen) formWidth() int {
	w := f.st.width
	if w >= 100 {
		return w - f.previewWidth() - 6
	}
	return w - 4
}

func (f *formScreen) previewWidth() int {
	if f.st.width < 100 {
		return 0
	}
	return minI(44, f.st.width/3)
}

func (f *formScreen) Init() tea.Cmd {
	f.form = f.form.WithWidth(f.formWidth())
	return tea.Batch(f.form.Init(), f.prev.play())
}

func (f *formScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	if cmd := f.prev.update(msg); cmd != nil {
		return f, cmd
	}
	if k, ok := msg.(tea.KeyMsg); ok && k.String() == "esc" {
		return f, pop
	}
	if _, ok := msg.(tea.WindowSizeMsg); ok {
		f.form = f.form.WithWidth(f.formWidth())
	}
	model, cmd := f.form.Update(msg)
	if fm, ok := model.(*huh.Form); ok {
		f.form = fm
	}
	switch f.form.State {
	case huh.StateCompleted:
		return f, f.onDone()
	case huh.StateAborted:
		return f, pop
	}
	return f, cmd
}

func (f *formScreen) View() string {
	w, h := f.st.width, f.st.bodyHeight()
	title := f.op.badge(f.st.ascii) + "  " + lipgloss.NewStyle().Foreground(f.op.color).Bold(true).Render(f.op.name)
	if f.intro != "" {
		title += "\n" + sMuted.Width(w-4).Render(f.intro)
	}
	left := lipgloss.NewStyle().Width(f.formWidth()).Render(f.form.View())
	body := left
	if pw := f.previewWidth(); pw > 0 && f.st.media != nil {
		inner := pw - 4
		rows := h - 10
		if rows < 4 {
			rows = 4
		}
		f.prev.resize(inner, rows)
		img := lipgloss.Place(inner, rows, lipgloss.Center, lipgloss.Center, f.prev.view())
		m := f.st.media
		cap := sMuted.Render(filepath.Base(m.Path)) + "\n" +
			sDim.Render(fmt.Sprintf("%d×%d · %s · %s", m.Width(), m.Height(), strings.ToUpper(m.Format), ops.HumanBytes(m.Size)))
		if m.Animated() {
			cap += "\n" + sDim.Render(frameInfo(m))
		}
		panel := sPanel.Width(inner + 2).Render(lipgloss.JoinVertical(lipgloss.Left, img, "", cap))
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, " ", panel)
	}
	_ = w
	return lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left, title, "", body))
}

// ---------- Compress ----------

func newCompressForm(st *state) screen {
	op := opByID(opCompress)
	var (
		budget int64 = ops.SlackMaxBytes
		format       = "auto"
		shrink       = true
		dither       = false
	)
	intro := "Finds the best-looking encoding that fits the budget. Nothing is touched until it has to be."
	if st.media.Animated() {
		intro = "Animated input: this runs the GIF ladder (palette → frame drop → downscale)."
	}
	form := huh.NewForm(huh.NewGroup(
		huh.NewSelect[int64]().Title("Size budget").
			Options(
				huh.NewOption("128 KB · Slack emoji", int64(ops.SlackMaxBytes)),
				huh.NewOption("64 KB · extra safe", int64(64*1024)),
				huh.NewOption("256 KB", int64(256*1024)),
				huh.NewOption("1 MB", int64(1024*1024)),
			).Value(&budget),
		huh.NewSelect[string]().Title("Format").Description("auto keeps transparency; JPEG only for opaque photos").
			Options(huh.NewOption("auto", "auto"), huh.NewOption("PNG", "png"), huh.NewOption("JPEG", "jpeg")).Value(&format),
		huh.NewConfirm().Title("Allow shrinking below 128 px if needed?").Affirmative("Yes").Negative("No").Value(&shrink),
		huh.NewConfirm().Title("Dither when reducing colours?").Description("smoother gradients, slightly larger files").Affirmative("Yes").Negative("No").Value(&dither),
	))
	return newFormScreen(st, op, intro, form, func() tea.Cmd {
		media := st.media
		return push(newWork(st, op, func(report func(ops.Step)) (*jobResult, error) {
			res, err := ops.Compress(media, ops.CompressOptions{Budget: budget, Format: format, NoShrink: !shrink, Dither: dither}, report)
			if res == nil || res.Encoded == nil {
				return nil, err
			}
			out := ops.OutputPath(media.Path, "compressed", res.Encoded.Ext())
			if werr := ops.WriteFile(out, res.Encoded.Data); werr != nil {
				return nil, werr
			}
			return &jobResult{op: op, before: media, after: res.Media, encoded: res.Encoded, outPath: out, steps: res.Steps}, err
		}))
	})
}

// ---------- GIF Squeeze ----------

func newSqueezeForm(st *state) screen {
	op := opByID(opSqueeze)
	var (
		colors       = 256
		speed        = 100
		drop         = true
		shrink       = true
		dither       = false
		budget int64 = ops.SlackMaxBytes
	)
	form := huh.NewForm(huh.NewGroup(
		huh.NewSelect[int]().Title("Palette ceiling").Description("fewer colours → smaller file").
			Options(huh.NewOption("256 colours", 256), huh.NewOption("128", 128), huh.NewOption("64", 64), huh.NewOption("32", 32)).Value(&colors),
		huh.NewSelect[int]().Title("Playback speed").
			Options(huh.NewOption("as is", 100), huh.NewOption("1.25×", 125), huh.NewOption("1.5×", 150), huh.NewOption("2×", 200), huh.NewOption("0.75×", 75), huh.NewOption("0.5×", 50)).Value(&speed),
		huh.NewSelect[int64]().Title("Size budget").
			Options(huh.NewOption("128 KB · Slack emoji", int64(ops.SlackMaxBytes)), huh.NewOption("64 KB", int64(64*1024)), huh.NewOption("256 KB", int64(256*1024))).Value(&budget),
		huh.NewConfirm().Title("Drop frames if needed?").Description("keeps timing, halves frame count").Affirmative("Yes").Negative("No").Value(&drop),
		huh.NewConfirm().Title("Downscale if needed?").Affirmative("Yes").Negative("No").Value(&shrink),
		huh.NewConfirm().Title("Dither?").Affirmative("Yes").Negative("No").Value(&dither),
	))
	intro := fmt.Sprintf("%d frames · %.1fs · inter-frame diffing is always on.", len(st.media.Frames), float64(st.media.Duration())/1000)
	return newFormScreen(st, op, intro, form, func() tea.Cmd {
		media := st.media
		return push(newWork(st, op, func(report func(ops.Step)) (*jobResult, error) {
			res, err := ops.Compress(media, ops.CompressOptions{Budget: budget, Format: "gif", MaxColors: colors, Speed: speed, NoDrop: !drop, NoShrink: !shrink, Dither: dither}, report)
			if res == nil || res.Encoded == nil {
				return nil, err
			}
			out := ops.OutputPath(media.Path, "squeezed", ".gif")
			if werr := ops.WriteFile(out, res.Encoded.Data); werr != nil {
				return nil, werr
			}
			return &jobResult{op: op, before: media, after: res.Media, encoded: res.Encoded, outPath: out, steps: res.Steps}, err
		}))
	})
}

// ---------- Mega emoji ----------

var slugRe = regexp.MustCompile(`^[a-z0-9_+-]+$`)

func slugify(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ' || r == '.':
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "mega"
	}
	return out
}

func intField(title, desc string, v *string, lo, hi int) *huh.Input {
	return huh.NewInput().Title(title).Description(desc).Value(v).Validate(func(s string) error {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < lo || n > hi {
			return fmt.Errorf("enter a number from %d to %d", lo, hi)
		}
		return nil
	})
}

func newMegaForm(st *state) screen {
	op := opByID(opMega)
	base := strings.TrimSuffix(filepath.Base(st.media.Path), filepath.Ext(st.media.Path))
	var (
		name     = slugify(base)
		rows     = "2"
		cols     = "2"
		square   = true
		compress = true
	)
	form := huh.NewForm(huh.NewGroup(
		huh.NewInput().Title("Emoji name").Description("tiles become :name-row-col:").Value(&name).Validate(func(s string) error {
			if !slugRe.MatchString(s) {
				return errors.New("lowercase letters, digits, - and _ only")
			}
			return nil
		}),
		intField("Rows", "", &rows, 1, 10),
		intField("Columns", "", &cols, 1, 10),
		huh.NewConfirm().Title("Square tiles?").Description("pads the canvas so the grid lines up in Slack").Affirmative("Yes").Negative("No").Value(&square),
		huh.NewConfirm().Title("Compress every tile to Slack size?").Affirmative("Yes").Negative("No").Value(&compress),
	))
	return newFormScreen(st, op, "Slices the image into a grid. Each tile is saved as its own emoji, with the paste text alongside.", form, func() tea.Cmd {
		media := st.media
		r, _ := strconv.Atoi(strings.TrimSpace(rows))
		c, _ := strconv.Atoi(strings.TrimSpace(cols))
		return push(newWork(st, op, func(report func(ops.Step)) (*jobResult, error) {
			tiles := ops.Split(media, r, c, square)
			dir := filepath.Join(filepath.Dir(media.Path), name)
			res := &jobResult{op: op, before: media, rows: r, cols: c}
			var firstErr error
			for _, t := range tiles {
				tname := ops.TileName(name, t.Row, t.Col)
				var enc *ops.Encoded
				var after = t.Media
				if compress {
					cr, err := ops.Compress(t.Media, ops.CompressOptions{}, func(s ops.Step) {
						s.Label = tname + " · " + s.Label
						report(s)
					})
					if cr == nil || cr.Encoded == nil {
						return nil, err
					}
					if err != nil && firstErr == nil {
						firstErr = err
					}
					enc, after = cr.Encoded, cr.Media
				} else {
					e, err := ops.Encode(t.Media)
					if err != nil {
						return nil, err
					}
					enc = e
					report(ops.Step{Label: tname, Bytes: int64(len(e.Data)), OK: ops.CheckSlack(e).Fits})
				}
				path := filepath.Join(dir, tname+enc.Ext())
				if err := ops.WriteFile(path, enc.Data); err != nil {
					return nil, err
				}
				res.tiles = append(res.tiles, tileOut{name: tname, path: path, enc: enc, media: after})
			}
			res.pasteText = ops.PasteText(name, r, c)
			res.pastePath = filepath.Join(dir, name+".txt")
			if err := ops.WriteFile(res.pastePath, []byte(res.pasteText)); err != nil {
				return nil, err
			}
			return res, firstErr
		}))
	})
}

// ---------- Overlay ----------

func newOverlayForm(st *state) screen {
	op := opByID(opOverlay)
	media := st.media
	var (
		path    string
		frames  = "all"
		from    = "1"
		to      = strconv.Itoa(len(media.Frames))
		opacity = "100"
		animate = true
	)
	picker := huh.NewFilePicker().Title("Overlay image").Description("PNG with transparency works best; GIFs animate too").
		CurrentDirectory(filepath.Dir(media.Path)).AllowedTypes([]string{".png", ".gif", ".jpg", ".jpeg", ".webp"}).
		ShowSize(true).Height(8).Picking(true).Value(&path).Validate(func(s string) error {
		if s == "" {
			return errors.New("pick a file")
		}
		return nil
	})
	fields := []huh.Field{picker}
	if media.Animated() {
		fields = append(fields,
			huh.NewSelect[string]().Title("Which frames?").
				Options(huh.NewOption("all frames", "all"), huh.NewOption("a range", "range")).Value(&frames),
			huh.NewConfirm().Title("If the overlay is a GIF, play it?").Affirmative("Yes").Negative("No").Value(&animate),
		)
	}
	fields = append(fields, intField("Opacity %", "", &opacity, 1, 100))
	groups := []*huh.Group{huh.NewGroup(fields...)}
	if media.Animated() {
		n := len(media.Frames)
		groups = append(groups, huh.NewGroup(
			intField("From frame", fmt.Sprintf("1 to %d", n), &from, 1, n),
			intField("To frame", fmt.Sprintf("1 to %d", n), &to, 1, n),
		).WithHideFunc(func() bool { return frames != "range" }))
	}
	form := huh.NewForm(groups...)
	return newFormScreen(st, op, "Stamp an image on top, then place it interactively.", form, func() tea.Cmd {
		return func() tea.Msg {
			over, err := ops.Load(path)
			if err != nil {
				return toastMsg{text: err.Error(), bad: true}
			}
			o := ops.OverlayOptions{ScalePct: 100, Opacity: atoi(opacity, 100), FrameFrom: 0, FrameTo: -1, Animate: animate}
			if frames == "range" {
				o.FrameFrom = atoi(from, 1) - 1
				o.FrameTo = atoi(to, len(media.Frames)) - 1
				if o.FrameTo < o.FrameFrom {
					o.FrameFrom, o.FrameTo = o.FrameTo, o.FrameFrom
				}
			}
			// start at a sensible size: a third of the base, centred
			target := maxI(8, media.Width()/3)
			o.ScalePct = maxI(1, target*100/maxI(1, over.Width()))
			w, h := ops.OverlaySize(over, o.ScalePct)
			o.X, o.Y = (media.Width()-w)/2, (media.Height()-h)/2
			return pushMsg{newPlacer(st, over, o)}
		}
	})
}

func atoi(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}
