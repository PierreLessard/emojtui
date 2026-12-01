// moji is a terminal workbench for Slack custom emoji.
package main

import (
	"fmt"
	"os"

	"github.com/PierreLessard/moji-private/internal/ui"
)

var version = "dev"

func main() {
	ui.Version = version
	path := ""
	for _, a := range os.Args[1:] {
		switch a {
		case "-h", "--help", "help":
			usage()
			return
		case "-v", "--version", "version":
			fmt.Println("moji", version)
			return
		default:
			path = a
		}
	}
	if path != "" {
		if _, err := os.Stat(path); err != nil {
			fmt.Fprintln(os.Stderr, "moji:", err)
			os.Exit(1)
		}
	}
	if err := ui.Run(path); err != nil {
		fmt.Fprintln(os.Stderr, "moji:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`moji — a mochi-soft workbench for slack emoji

usage:
  moji            open the workbench
  moji <image>    open with a PNG, JPEG, WebP or GIF loaded

tools: compress · crop · gif squeeze · mega emoji · overlay · remove background

env:
  MOJI_ASCII=1    use plain glyphs instead of emoji in the interface
`)
}
