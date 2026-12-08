<p align="center"><img src="assets/logo.svg" alt="emojtui" width="560"></p>

# emojtui 🍡

A terminal workbench for Slack custom emoji. Compress, crop, squeeze GIFs,
slice mega emoji, overlay images onto GIFs, rotate and spin, and remove
backgrounds, with live previews right in the terminal and every result
checked against Slack's limits (128 KB, 128 × 128 px).

<img width="1915" height="1046" alt="image" src="https://github.com/user-attachments/assets/792c77ce-8a1d-4227-9d1b-287f7cf530d5" />

<img width="1914" height="1047" alt="image" src="https://github.com/user-attachments/assets/4d1f46e2-ffaf-41ab-b974-a6a3afdf0184" />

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

### Rotation

`e` / `r` turn things anticlockwise / clockwise (`t` changes the step, `0`
sets it upright). In **Overlay** the angle is part of the keyframe, so an
overlay can move, grow and spin between keys on a GIF (keys at 0° and 720°
spin it twice). The **Rotate** tool turns the whole image: `s` adds whole
spins per loop (a still becomes a looping GIF, `n` sets its frame count),
`k` keyframes the angle per frame on a GIF, and `f` grows the canvas
instead of clipping the corners.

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
