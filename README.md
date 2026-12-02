# emojtui 🍡

A terminal workbench for Slack custom emoji, built with
[Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Lip Gloss](https://github.com/charmbracelet/lipgloss) and
[Huh](https://github.com/charmbracelet/huh).

Images are previewed right in the terminal (half-block rendering, 24-bit
colour, animated GIFs play), every tool shows a before/after, and every
result is checked against Slack's limits: **128 KB** and **128 × 128 px**.

```
go install github.com/PierreLessard/emojtui-private/cmd/emojtui@latest   # GOPRIVATE=github.com/PierreLessard/*

emojtui              # open the workbench
emojtui party.gif    # open with a file loaded
```

## Tools

| Tool | What it does |
| --- | --- |
| **Compress** | Walks a quality ladder (full-colour PNG → paletted PNG → JPEG for opaque images → smaller sizes) and stops at the first encoding under budget. |
| **Crop** | Interactive crop on a live preview. Nudge, resize, square lock, centre, auto-trim to content. Works on GIFs too. |
| **GIF Squeeze** | Global palette, inter-frame diffing with bounding-box cropping, optional frame dropping (timing preserved), speed change, dithering. |
| **Mega Emoji** | Slices an image into an R×C grid, pads so tiles are square, compresses each tile, and writes the `:name-r-c:` text to paste in Slack. |
| **Overlay** | Stamps a PNG (or an animated GIF) onto a still or GIF. Place and scale it interactively; limit it to a frame range. On a GIF, press `k` to keyframe the pose on a frame, step frames with `,` `.` and move it again: the overlay glides between keys. `space` plays it back. |
| **Remove Background** | Chroma-key with live tuning: flood from the edges (keeps enclosed areas) or everywhere, tolerance, soft edges, auto-trim. Key colour auto-detected, typed as hex, or sampled from a block of the image. A block eraser handles the rest by hand, per frame or on every frame of a GIF. |

Outputs default to a name next to the input (`name-compressed.png`,
`name-cropped.gif`, `name-nobg.png`, ...); existing files are never
overwritten. Supported inputs: PNG, JPEG, GIF, WebP, AVIF.

## Build

```
mise install
mise run build      # → bin/emojtui
mise run test
```

## Previews

On kitty, Ghostty and WezTerm the previews use the kitty graphics protocol
(real pixels). Everywhere else they fall back to half-block cells with 24-bit
colour. Force it with `EMOJTUI_KITTY=1` (needed inside tmux, together with
`set -g allow-passthrough on`) or turn it off with `EMOJTUI_KITTY=0`.

Set `EMOJTUI_ASCII=1` if your terminal does not render emoji at a stable width.

## Saving

Nothing is written until you press `s` on a result screen (`a` picks another
path). `esc` goes back to the tool with your settings intact, `u` carries the
output into another tool, `y` copies the saved path.

## Layout

```
cmd/emojtui/main.go     entry point
internal/ops         pure image operations (load, encode, quantize, compress, crop, split, overlay, remove-bg)
internal/preview     terminal half-block renderer
internal/ui          Bubble Tea screens: home, browser, forms, cropper, placer, bg tuner, work, result
hack/samples         generates sample images for trying things out
```
