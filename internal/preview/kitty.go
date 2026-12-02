package preview

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"math/rand"
	"os"
	"strings"
	"sync"
	"time"
)

// Kitty graphics protocol support using Unicode placeholders: the image is
// transmitted once with a virtual placement, then ordinary text cells
// (U+10EEEE plus row/column diacritics, foreground = image id) tell the
// terminal where to paint it. Because the placeholders are plain text they
// survive Bubble Tea's redraws, resizes and scrolling.
//
// Enabled on kitty, Ghostty and WezTerm, or forced with EMOJTUI_KITTY=1
// (EMOJTUI_KITTY=0 disables).

var (
	kittyOnce    sync.Once
	kittyEnabled bool
	kittyTmux    bool

	kittyMu      sync.Mutex
	kittyIDs     = map[*image.NRGBA]int{}
	kittyAll     []int // every id this process has used, deleted on exit
	kittyLive    []kittyImg // uploaded images, oldest first
	kittyBytes   int        // decoded bytes currently held by the terminal
	// Image ids live in the terminal, not in this process: a previous run's
	// images are still there under the ids it used. Starting from a random
	// 24-bit base keeps placeholders from ever pointing at a stale image.
	kittyNext = 1 + rand.New(rand.NewSource(time.Now().UnixNano()^int64(os.Getpid()))).Intn(1<<24-1<<20)
	kittyPending strings.Builder // escape sequences waiting for the next frame
	kittyGen     int             // bumped whenever the terminal-side cache is wiped
	kittyLimit   = 600           // most images kept at once
	// kittyBudget bounds the decoded bytes we leave in the terminal. Terminals
	// cap image storage (Ghostty at 320 MB, and it drops new images rather than
	// old ones once full), so we evict our oldest images well before that.
	kittyBudget = 96 << 20
)

type kittyImg struct {
	id    int
	bytes int
	img   *image.NRGBA
}

// Kitty reports whether graphics-protocol rendering is active.
func Kitty() bool {
	kittyOnce.Do(func() {
		switch os.Getenv("EMOJTUI_KITTY") {
		case "1", "true", "yes":
			kittyEnabled = true
		case "0", "false", "no":
			return
		default:
			term := strings.ToLower(os.Getenv("TERM"))
			prog := strings.ToLower(os.Getenv("TERM_PROGRAM"))
			kittyEnabled = strings.Contains(term, "kitty") || os.Getenv("KITTY_WINDOW_ID") != "" ||
				strings.Contains(term, "ghostty") || prog == "ghostty" || prog == "wezterm"
			if os.Getenv("TMUX") != "" {
				kittyEnabled = false // needs allow-passthrough; force with EMOJTUI_KITTY=1
			}
		}
		kittyTmux = os.Getenv("TMUX") != ""
	})
	return kittyEnabled
}

// supersample is how many source pixels per cell column we keep when
// fitting images for a kitty terminal (so previews stay sharp).
func supersample() int {
	if Kitty() {
		return 8
	}
	return 1
}

// diacritics index rows and columns, from the kitty spec.
var diacritics = []rune{
	0x0305, 0x030D, 0x030E, 0x0310, 0x0312, 0x033D, 0x033E, 0x033F, 0x0346, 0x034A, 0x034B, 0x034C, 0x0350, 0x0351, 0x0352, 0x0357,
	0x035B, 0x0363, 0x0364, 0x0365, 0x0366, 0x0367, 0x0368, 0x0369, 0x036A, 0x036B, 0x036C, 0x036D, 0x036E, 0x036F, 0x0483, 0x0484,
	0x0485, 0x0486, 0x0487, 0x0592, 0x0593, 0x0594, 0x0595, 0x0597, 0x0598, 0x0599, 0x059C, 0x059D, 0x059E, 0x059F, 0x05A0, 0x05A1,
	0x05A8, 0x05A9, 0x05AB, 0x05AC, 0x05AF, 0x05C4, 0x0610, 0x0611, 0x0612, 0x0613, 0x0614, 0x0615, 0x0616, 0x0617, 0x0657, 0x0658,
	0x0659, 0x065A, 0x065B, 0x065D, 0x065E, 0x06D6, 0x06D7, 0x06D8, 0x06D9, 0x06DA, 0x06DB, 0x06DC, 0x06DF, 0x06E0, 0x06E1, 0x06E2,
	0x06E4, 0x06E7, 0x06E8, 0x06EB, 0x06EC, 0x0730, 0x0732, 0x0733, 0x0735, 0x0736, 0x073A, 0x073D, 0x073F, 0x0740, 0x0741, 0x0743,
	0x0745, 0x0747, 0x0749, 0x074A, 0x07EB, 0x07EC, 0x07ED, 0x07EE, 0x07EF, 0x07F0, 0x07F1, 0x07F3, 0x0816, 0x0817, 0x0818, 0x0819,
	0x081B, 0x081C, 0x081D, 0x081E, 0x081F, 0x0820, 0x0821, 0x0822, 0x0823, 0x0825, 0x0826, 0x0827, 0x0829, 0x082A, 0x082B, 0x082C,
	0x082D, 0x0951, 0x0953, 0x0954, 0x0F82, 0x0F83, 0x0F86, 0x0F87, 0x135D, 0x135E, 0x135F, 0x17DD, 0x193A, 0x1A17, 0x1A75, 0x1A76,
	0x1A77, 0x1A78, 0x1A79, 0x1A7A, 0x1A7B, 0x1A7C, 0x1B6B, 0x1B6D, 0x1B6E, 0x1B6F, 0x1B70, 0x1B71, 0x1B72, 0x1B73, 0x1CD0, 0x1CD1,
	0x1CD2, 0x1CDA, 0x1CDB, 0x1CE0, 0x1DC0, 0x1DC1, 0x1DC3, 0x1DC4, 0x1DC5, 0x1DC6, 0x1DC7, 0x1DC8, 0x1DC9, 0x1DCB, 0x1DCC, 0x1DD1,
	0x1DD2, 0x1DD3, 0x1DD4, 0x1DD5, 0x1DD6, 0x1DD7, 0x1DD8, 0x1DD9, 0x1DDA, 0x1DDB, 0x1DDC, 0x1DDD, 0x1DDE, 0x1DDF, 0x1DE0, 0x1DE1,
	0x1DE2, 0x1DE3, 0x1DE4, 0x1DE5, 0x1DE6, 0x1DFE, 0x20D0, 0x20D1, 0x20D4, 0x20D5, 0x20D6, 0x20D7, 0x20DB, 0x20DC, 0x20E1, 0x20E7,
	0x20E9, 0x20F0, 0x2CEF, 0x2CF0, 0x2CF1, 0x2DE0, 0x2DE1, 0x2DE2, 0x2DE3, 0x2DE4, 0x2DE5, 0x2DE6, 0x2DE7, 0x2DE8, 0x2DE9, 0x2DEA,
	0x2DEB, 0x2DEC, 0x2DED, 0x2DEE, 0x2DEF, 0x2DF0, 0x2DF1, 0x2DF2, 0x2DF3, 0x2DF4, 0x2DF5, 0x2DF6, 0x2DF7, 0x2DF8, 0x2DF9, 0x2DFA,
	0x2DFB, 0x2DFC, 0x2DFD, 0x2DFE, 0x2DFF, 0xA66F, 0xA67C, 0xA67D, 0xA6F0, 0xA6F1, 0xA802, 0xA806, 0xA80B, 0xA8E0, 0xA8E1, 0xA8E2,
	0xA8E3, 0xA8E4, 0xA8E5, 0xA8E6, 0xA8E7, 0xA8E8, 0xA8E9, 0xA8EA, 0xA8EB, 0xA8EC, 0xA8ED, 0xA8EE, 0xA8EF, 0xA8F0, 0xA8F1, 0xAAB0,
	0xAAB2, 0xAAB3, 0xAAB7, 0xAAB8, 0xAABE, 0xAABF, 0xAAC1, 0xFE20, 0xFE21, 0xFE22, 0xFE23, 0xFE24, 0xFE25, 0xFE26, 0x10A0F, 0x10A38,
	0x1D185, 0x1D186, 0x1D187, 0x1D188, 0x1D189, 0x1D1AA, 0x1D1AB, 0x1D1AC, 0x1D1AD, 0x1D242, 0x1D243, 0x1D244,
}

// kittyWrite queues an escape sequence. Sequences are never written to the
// terminal directly: Bubble Tea owns the output stream, and writing to
// /dev/tty concurrently interleaves bytes with the frame being rendered
// (which shows up as base64 garbage on screen). Flush returns the queue so
// the app can prepend it to the next frame.
func kittyWrite(s string) {
	if kittyTmux {
		s = "\x1bPtmux;" + strings.ReplaceAll(s, "\x1b", "\x1b\x1b") + "\x1b\\"
	}
	kittyPending.WriteString(s)
}

// Flush returns the queued graphics-protocol sequences and clears the
// queue. Call it from the root View and emit the result at the very start
// of the frame; the sequences are zero-width so layout is unaffected.
func Flush() string {
	kittyMu.Lock()
	defer kittyMu.Unlock()
	s := kittyPending.String()
	kittyPending.Reset()
	return s
}

// kittyUpload transmits img (once) and creates a virtual placement of
// cols×rows cells. Returns the image id.
func kittyUpload(img *image.NRGBA, cols, rows int) int {
	kittyMu.Lock()
	defer kittyMu.Unlock()
	if id, ok := kittyIDs[img]; ok {
		return id
	}
	n := img.Rect.Dx() * img.Rect.Dy() * 4
	evicted := false
	// Evict in bulk, down to half the budget: each eviction round invalidates
	// cached placeholders (Gen), so rounds should be rare.
	target := kittyBudget
	if kittyBytes+n > kittyBudget || len(kittyLive) >= kittyLimit {
		target = kittyBudget / 2
	}
	for len(kittyLive) > 0 && (kittyBytes+n > target || len(kittyLive) >= kittyLimit) {
		old := kittyLive[0]
		kittyLive = kittyLive[1:]
		kittyBytes -= old.bytes
		delete(kittyIDs, old.img)
		kittyWrite(fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", old.id))
		evicted = true
	}
	if evicted {
		kittyGen++ // cached placeholders may point at evicted images
	}
	id := kittyNext
	kittyNext++
	if kittyNext >= 1<<24 {
		kittyNext = 1
	}
	kittyIDs[img] = id
	kittyAll = append(kittyAll, id)
	kittyLive = append(kittyLive, kittyImg{id: id, bytes: n, img: img})
	kittyBytes += n

	var buf bytes.Buffer
	png.Encode(&buf, img)
	data := base64.StdEncoding.EncodeToString(buf.Bytes())
	const chunk = 4096
	first := true
	for len(data) > 0 {
		n := chunk
		if n > len(data) {
			n = len(data)
		}
		more := 1
		if n == len(data) {
			more = 0
		}
		var ctrl string
		if first {
			ctrl = fmt.Sprintf("a=T,f=100,i=%d,U=1,c=%d,r=%d,q=2,m=%d", id, cols, rows, more)
			first = false
		} else {
			ctrl = fmt.Sprintf("m=%d", more)
		}
		kittyWrite("\x1b_G" + ctrl + ";" + data[:n] + "\x1b\\")
		data = data[n:]
	}
	return id
}

// kittyCells renders the placeholder grid for an uploaded image.
func kittyCells(id, cols, rows int) string {
	var sb strings.Builder
	r, g, b := (id>>16)&255, (id>>8)&255, id&255
	for row := 0; row < rows; row++ {
		sb.WriteString(fmt.Sprintf("\x1b[38;2;%d;%d;%dm", r, g, b))
		for col := 0; col < cols; col++ {
			sb.WriteRune(0x10EEEE)
			if row < len(diacritics) && col < len(diacritics) {
				sb.WriteRune(diacritics[row])
				sb.WriteRune(diacritics[col])
			}
		}
		sb.WriteString("\x1b[39m")
		if row < rows-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// withChecker composites img over a checkerboard (kitty shows real
// transparency, which hides the difference between "transparent" and
// "same colour as the terminal background").
func withChecker(img *image.NRGBA) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(b)
	sq := 8
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			i := img.PixOffset(x, y)
			a := int(img.Pix[i+3])
			bg := CheckA
			if ((x/sq)+(y/sq))%2 == 1 {
				bg = CheckB
			}
			o := out.PixOffset(x, y)
			out.Pix[o] = uint8((int(img.Pix[i])*a + int(bg.R)*(255-a)) / 255)
			out.Pix[o+1] = uint8((int(img.Pix[i+1])*a + int(bg.G)*(255-a)) / 255)
			out.Pix[o+2] = uint8((int(img.Pix[i+2])*a + int(bg.B)*(255-a)) / 255)
			out.Pix[o+3] = 255
		}
	}
	return out
}

// Cleanup deletes every image this process uploaded. Call it after the
// Bubble Tea program has exited, when nothing else is writing to the tty.
func Cleanup() {
	if !Kitty() {
		return
	}
	kittyMu.Lock()
	defer kittyMu.Unlock()
	var sb strings.Builder
	for _, id := range kittyAll {
		sb.WriteString(fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id))
	}
	kittyAll = nil
	kittyIDs = map[*image.NRGBA]int{}
	kittyLive, kittyBytes = nil, 0
	out := sb.String()
	if kittyTmux {
		out = "\x1bPtmux;" + strings.ReplaceAll(out, "\x1b", "\x1b\x1b") + "\x1b\\"
	}
	if f, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0); err == nil {
		f.WriteString(out)
		f.Close()
	}
}

// Gen identifies the current set of images the terminal holds. Anything that
// caches rendered cells must drop its cache when Gen changes, because the
// placeholders it holds point at images that no longer exist.
func Gen() int {
	kittyMu.Lock()
	defer kittyMu.Unlock()
	return kittyGen
}

// KittyCellsForTest exposes the placeholder renderer to tests.
func KittyCellsForTest(id, cols, rows int) string { return kittyCells(id, cols, rows) }
