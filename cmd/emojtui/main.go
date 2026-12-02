// emojtui is a terminal workbench for Slack custom emoji.
package main

import (
	"fmt"
	"os"

	"github.com/PierreLessard/emojtui-private/internal/ui"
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
			fmt.Println("emojtui", version)
			return
		default:
			path = a
		}
	}
	if path != "" {
		if _, err := os.Stat(path); err != nil {
			fmt.Fprintln(os.Stderr, "emojtui:", err)
			os.Exit(1)
		}
	}
	if err := ui.Run(path); err != nil {
		fmt.Fprintln(os.Stderr, "emojtui:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`emojtui — a mochi-soft workbench for slack emoji

usage:
  emojtui            open the workbench
  emojtui <image>    open with a PNG, JPEG, WebP or GIF loaded

tools: compress · crop · gif squeeze · mega emoji · overlay · remove background

env:
  EMOJTUI_ASCII=1    use plain glyphs instead of emoji in the interface
`)
}
