# emojtui 🍡

A terminal workbench for Slack custom emoji. Compress, crop, squeeze GIFs,
slice mega emoji, overlay images onto GIFs and remove backgrounds, with live
previews right in the terminal and every result checked against Slack's
limits (128 KB, 128 × 128 px).

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Lip Gloss](https://github.com/charmbracelet/lipgloss) and
[Huh](https://github.com/charmbracelet/huh).

## Install

```
go install github.com/PierreLessard/emojtui/cmd/emojtui@latest
```

## Use

```
emojtui              # open the workbench
emojtui party.gif    # open with a file loaded
```

Pick a tool, tweak it with a live preview, press enter. Nothing is written
until you press `s` on the result screen. `esc` goes back to tweak, `u`
carries the output into another tool.

Supported inputs: PNG, JPEG, GIF, WebP, AVIF.

## Previews

On kitty, Ghostty and WezTerm the previews are real pixels via the kitty
graphics protocol. Elsewhere they fall back to half-block cells in 24-bit
colour. `EMOJTUI_KITTY=1` forces it on (inside tmux you also need
`set -g allow-passthrough on`), `EMOJTUI_KITTY=0` turns it off.

## Build from source

```
mise install
mise run build      # → bin/emojtui
mise run test
```
