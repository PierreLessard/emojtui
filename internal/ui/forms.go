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

	"github.com/PierreLessard/emojtui-private/internal/ops"
)

// formScreen hosts a huh form with the live preview beside (or above) it.
type formScreen struct {
	st     *state
	op     opDef
	form   *huh.Form
	prev   *previewer
	onDone func() tea.Cmd
	intro  string
	extra  *ops.Media // a second image to show (overlay)
	build  func() *huh.Form
}

// newFormScreen takes a factory rather than a form: a huh form that has been
// submitted is finished for good (it renders nothing and ignores input), so
// when the user comes back from the result screen to tweak settings the form
// is rebuilt. The field values live in variables captured by the factory's
// closure, so the rebuilt form shows the same choices.
func newFormScreen(st *state, op opDef, intro string, build func() *huh.Form, onDone func() tea.Cmd) *formScreen {
	f := &formScreen{st: st, op: op, build: build, prev: newPreviewer(st.media), onDone: onDone, intro: intro}
	f.fresh()
	return f
}

func (f *formScreen) fresh() {
	f.form = f.build().WithTheme(formTheme()).WithShowHelp(false)
}

func (f *formScreen) Title() string { return f.op.name }
func (f *formScreen) Hints() []keyHint {
	return []keyHint{{"↑↓/tab", "fields"}, {"←→", "change"}, {"⏎", "next"}, {"esc", "back"}}
}

// geometry: form area and preview area.
func (f *formScreen) geometry() (formW, formH, prevW, prevH int) {
	w, h := f.st.width, f.st.bodyHeight()
	if f.st.portrait() {
		prevW = w - 4
		prevH = minI(h*40/100, 22)
		formW = w - 4
		formH = h - prevH - 7
		return
	}
	prevW = minI(w*45/100, 70)
	formW = w - prevW - 6
	formH = h - 4
	prevH = h - 4
	return
}

func (f *formScreen) resize() {
	fw, fh, _, _ := f.geometry()
	f.form = f.form.WithWidth(fw).WithHeight(maxI(8, fh))
}

func (f *formScreen) Init() tea.Cmd {
	if f.form.State != huh.StateNormal {
		f.fresh()
	}
	f.resize()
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
		f.resize()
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
	w := f.st.width
	fw, _, pw, ph := f.geometry()
	title := f.op.title(f.st.ascii, "")
	if f.intro != "" {
		title += "\n" + sMuted.Width(w-4).Render(f.intro)
	}
	formView := lipgloss.NewStyle().Width(fw).Render(f.form.View())
	panel := f.previewPanel(pw, ph)
	var body string
	if f.st.portrait() {
		body = lipgloss.JoinVertical(lipgloss.Left, panel, "", formView)
	} else {
		body = lipgloss.JoinHorizontal(lipgloss.Top, formView, " ", panel)
	}
	return lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left, title, "", body))
}

func (f *formScreen) previewPanel(width, height int) string {
	inner := width - 4
	m := f.st.media
	cap := sMuted.Render(filepath.Base(m.Path)) + "\n" +
		sDim.Render(fmt.Sprintf("%d×%d · %s · %s", m.Width(), m.Height(), strings.ToUpper(m.Format), ops.HumanBytes(m.Size)))
	if m.Animated() {
		cap += "\n" + sDim.Render(frameInfo(m))
	}
	rows := height - 2 - lipgloss.Height(cap) - 1
	if f.extra != nil {
		rows -= 7
	}
	if rows < 3 {
		rows = 3
	}
	f.prev.resize(inner, rows)
	img := lipgloss.Place(inner, rows, lipgloss.Center, lipgloss.Center, f.prev.view())
	parts := []string{img, "", cap}
	if f.extra != nil {
		thumb := lipgloss.Place(inner, 5, lipgloss.Center, lipgloss.Center, previewStill(f.extra, inner, 5))
		parts = append(parts, "", sMuted.Render("overlay: "+filepath.Base(f.extra.Path)), thumb)
	}
	return sPanel.Width(inner + 2).Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
}

// yesNo is a left-aligned yes/no chooser (huh's Confirm centres its
// buttons, which looks ragged in a column of fields).
func yesNo(title, desc string, v *bool) *huh.Select[bool] {
	return huh.NewSelect[bool]().Title(title).Description(desc).
		Options(huh.NewOption("yes", true), huh.NewOption("no", false)).Value(v)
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
		intro = "Animated input: this runs the GIF ladder (palette → frame drop → downscale). GIF Squeeze has more knobs."
	}
	build := func() *huh.Form {
		return huh.NewForm(huh.NewGroup(
		huh.NewSelect[int64]().Title("Size budget").
			Options(
				huh.NewOption("128 KB · Slack emoji", int64(ops.SlackMaxBytes)),
				huh.NewOption("64 KB · extra safe", int64(64*1024)),
				huh.NewOption("256 KB", int64(256*1024)),
				huh.NewOption("1 MB", int64(1024*1024)),
			).Value(&budget),
		huh.NewSelect[string]().Title("Format").Description("auto keeps transparency; JPEG only for opaque photos").
			Options(huh.NewOption("auto", "auto"), huh.NewOption("PNG", "png"), huh.NewOption("JPEG", "jpeg")).Value(&format),
		yesNo("Allow shrinking below 128 px if needed?", "", &shrink),
		yesNo("Dither when reducing colours?", "smoother gradients, slightly larger files", &dither),
	))
	}
	return newFormScreen(st, op, intro, build, func() tea.Cmd {
		media := st.media
		return push(newWork(st, op, func(report func(ops.Step)) (*jobResult, error) {
			res, err := ops.Compress(media, ops.CompressOptions{Budget: budget, Format: format, NoShrink: !shrink, Dither: dither}, report)
			if res == nil || res.Encoded == nil {
				return nil, err
			}
			return &jobResult{op: op, before: media, after: res.Media, encoded: res.Encoded,
				outPath: ops.OutputPath(media.Path, "compressed", res.Encoded.Ext()), steps: res.Steps}, err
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
	build := func() *huh.Form {
		return huh.NewForm(huh.NewGroup(
		huh.NewSelect[int]().Title("Palette ceiling").Description("fewer colours → smaller file").
			Options(huh.NewOption("256 colours", 256), huh.NewOption("128", 128), huh.NewOption("64", 64), huh.NewOption("32", 32)).Value(&colors),
		huh.NewSelect[int]().Title("Playback speed").
			Options(huh.NewOption("as is", 100), huh.NewOption("1.25×", 125), huh.NewOption("1.5×", 150), huh.NewOption("2×", 200), huh.NewOption("0.75×", 75), huh.NewOption("0.5×", 50)).Value(&speed),
		huh.NewSelect[int64]().Title("Size budget").
			Options(huh.NewOption("128 KB · Slack emoji", int64(ops.SlackMaxBytes)), huh.NewOption("64 KB", int64(64*1024)), huh.NewOption("256 KB", int64(256*1024))).Value(&budget),
		yesNo("Drop frames if needed?", "keeps timing, halves frame count", &drop),
		yesNo("Downscale if needed?", "", &shrink),
		yesNo("Dither?", "", &dither),
	))
	}
	intro := fmt.Sprintf("%d frames · %.1fs · inter-frame diffing is always on.", len(st.media.Frames), float64(st.media.Duration())/1000)
	return newFormScreen(st, op, intro, build, func() tea.Cmd {
		media := st.media
		return push(newWork(st, op, func(report func(ops.Step)) (*jobResult, error) {
			res, err := ops.Compress(media, ops.CompressOptions{Budget: budget, Format: "gif", MaxColors: colors, Speed: speed, NoDrop: !drop, NoShrink: !shrink, Dither: dither}, report)
			if res == nil || res.Encoded == nil {
				return nil, err
			}
			return &jobResult{op: op, before: media, after: res.Media, encoded: res.Encoded,
				outPath: ops.OutputPath(media.Path, "squeezed", ".gif"), steps: res.Steps}, err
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
	build := func() *huh.Form {
		return huh.NewForm(huh.NewGroup(
		huh.NewInput().Title("Emoji name").Description("tiles become :name-row-col:").Value(&name).Validate(func(s string) error {
			if !slugRe.MatchString(s) {
				return errors.New("lowercase letters, digits, - and _ only")
			}
			return nil
		}),
		intField("Rows", "", &rows, 1, 10),
		intField("Columns", "", &cols, 1, 10),
		yesNo("Square tiles?", "pads the canvas so the grid lines up in Slack", &square),
		yesNo("Compress every tile to Slack size?", "", &compress),
	))
	}
	return newFormScreen(st, op, "Slices the image into a grid. Each tile becomes its own emoji; the paste text is written alongside.", build, func() tea.Cmd {
		media := st.media
		r, _ := strconv.Atoi(strings.TrimSpace(rows))
		c, _ := strconv.Atoi(strings.TrimSpace(cols))
		return push(newWork(st, op, func(report func(ops.Step)) (*jobResult, error) {
			tiles := ops.Split(media, r, c, square)
			dir := filepath.Join(filepath.Dir(media.Path), name)
			res := &jobResult{op: op, before: media, rows: r, cols: c, outPath: dir}
			var firstErr error
			for _, t := range tiles {
				tname := ops.TileName(name, t.Row, t.Col)
				var enc *ops.Encoded
				after := t.Media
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
				res.tiles = append(res.tiles, tileOut{name: tname, path: filepath.Join(dir, tname+enc.Ext()), enc: enc, media: after})
			}
			res.pasteText = ops.PasteText(name, r, c)
			res.pastePath = filepath.Join(dir, name+".txt")
			return res, firstErr
		}))
	})
}

// ---------- Overlay ----------

// newOverlayForm asks how to apply an already-picked overlay image.
func newOverlayForm(st *state, over *ops.Media) screen {
	op := opByID(opOverlay)
	media := st.media
	var (
		frames  = "all"
		from    = "1"
		to      = strconv.Itoa(len(media.Frames))
		opacity = "100"
		animate = true
	)
	var fields []huh.Field
	if media.Animated() {
		fields = append(fields,
			huh.NewSelect[string]().Title("Which frames of the base?").
				Options(huh.NewOption("all frames", "all"), huh.NewOption("a range", "range")).Value(&frames))
	}
	if over.Animated() {
		fields = append(fields, yesNo("Play the overlay's animation?", fmt.Sprintf("the overlay has %d frames", len(over.Frames)), &animate))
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
	build := func() *huh.Form { return huh.NewForm(groups...) }
	kind := "still"
	if over.Animated() {
		kind = fmt.Sprintf("GIF, %d frames", len(over.Frames))
	}
	fs := newFormScreen(st, op, fmt.Sprintf("Overlay: %s (%d×%d, %s). Next you place it on the image.", filepath.Base(over.Path), over.Width(), over.Height(), kind), build, func() tea.Cmd {
		o := ops.OverlayOptions{ScalePct: 100, Opacity: atoi(opacity, 100), FrameFrom: 0, FrameTo: -1, Animate: animate}
		if frames == "range" {
			o.FrameFrom = atoi(from, 1) - 1
			o.FrameTo = atoi(to, len(media.Frames)) - 1
			if o.FrameTo < o.FrameFrom {
				o.FrameFrom, o.FrameTo = o.FrameTo, o.FrameFrom
			}
		}
		target := maxI(8, media.Width()/3)
		o.ScalePct = maxI(1, target*100/maxI(1, over.Width()))
		w, h := ops.OverlaySize(over, o.ScalePct)
		o.X, o.Y = (media.Width()-w)/2, (media.Height()-h)/2
		return push(newPlacer(st, over, o))
	})
	fs.extra = over
	return fs
}

func atoi(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}
