// Command samples writes a few test images for trying emojtui out.
//
//	go run ./hack/samples <dir>
package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"

	"github.com/PierreLessard/emojtui-private/internal/ops"
)

func main() {
	dir := "samples"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	must(os.MkdirAll(dir, 0o755))

	// 1. big still with a white background and a ring (for remove-bg/crop)
	still := image.NewNRGBA(image.Rect(0, 0, 900, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 900; x++ {
			dx, dy := float64(x-450), float64(y-300)
			d := math.Sqrt(dx*dx + dy*dy)
			c := color.NRGBA{255, 255, 255, 255}
			switch {
			case d < 180 && d > 150:
				c = color.NRGBA{255, 106, 193, 255}
			case d <= 150:
				t := d / 150
				c = color.NRGBA{uint8(95 + 100*t), uint8(215 - 120*t), 255, 255}
			}
			if dx*dx+dy*dy < 20*20 && (x/8+y/8)%2 == 0 {
				c = color.NRGBA{255, 255, 255, 255} // enclosed white bits
			}
			still.SetNRGBA(x, y, c)
		}
	}
	write(filepath.Join(dir, "ring.png"), ops.Still(still, "png"))

	// 2. animated gif: bouncing ball over a gradient, 48 frames
	gif := &ops.Media{Format: "gif"}
	n := 48
	for i := 0; i < n; i++ {
		f := image.NewNRGBA(image.Rect(0, 0, 320, 320))
		for y := 0; y < 320; y++ {
			for x := 0; x < 320; x++ {
				f.SetNRGBA(x, y, color.NRGBA{uint8(30 + x/4), uint8(20 + y/5), uint8(90 + (x+y)/6), 255})
			}
		}
		t := float64(i) / float64(n) * 2 * math.Pi
		cx := 160 + 100*math.Cos(t)
		cy := 160 + 100*math.Sin(2*t)
		for y := 0; y < 320; y++ {
			for x := 0; x < 320; x++ {
				dx, dy := float64(x)-cx, float64(y)-cy
				if dx*dx+dy*dy < 40*40 {
					f.SetNRGBA(x, y, color.NRGBA{236, 178, 46, 255})
				}
			}
		}
		gif.Frames = append(gif.Frames, f)
		gif.Delays = append(gif.Delays, 4)
	}
	write(filepath.Join(dir, "bounce.gif"), gif)

	// 3. transparent sticker to overlay
	st := image.NewNRGBA(image.Rect(0, 0, 160, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 160; x++ {
			dx, dy := float64(x-80), float64(y-80)
			if dx*dx+dy*dy < 70*70 {
				st.SetNRGBA(x, y, color.NRGBA{46, 182, 125, 230})
			}
			if math.Abs(dx) < 10 && math.Abs(dy) < 50 || math.Abs(dy) < 10 && math.Abs(dx) < 50 {
				st.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
			}
		}
	}
	write(filepath.Join(dir, "sticker.png"), ops.Still(st, "png"))
	fmt.Println("wrote samples to", dir)
}

func write(path string, m *ops.Media) {
	e, err := ops.Encode(m)
	must(err)
	must(ops.WriteFile(path, e.Data))
	fmt.Printf("  %-14s %d×%d  %s\n", filepath.Base(path), e.Width, e.Height, ops.HumanBytes(int64(len(e.Data))))
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
