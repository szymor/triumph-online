# Assets

Everything here was exported from *Triumph! War 2099* by `tools/extract/export.py`. To run it again you need the original
game:

    python3 tools/extract/export.py ORIGINAL.exe assets docs/original-rules --soundfont FILE.sf2

Building the game does not need the original.

| Files | Contents |
| --- | --- |
| `sprites-N.png` | All images, packed together. Transparent where the original drew nothing. |
| `images.json` | Image number → `[page, x, y, width, height, hotspot x, hotspot y, action point x, action point y]`. |
| `objects.json` | Units, items, counters and texts: animations, movement, opacity. |
| `levels/` | The nine missions. |
| `screens/` | Title, options, briefings and endings, in the same format. |
| `screens/granade.png`, `screens/smallship.png` | Two pictures for the endings, from files next to the original game. The background colour was made transparent. |
| `help.txt` | The instructions, with the original's language mistakes corrected by hand. The uncorrected ones are in `objects.json`. |
| `ui/background.png` | The title's picture without the original's lettering. Added by hand, not extracted. |
| `ui/logo.svg`, `ui/logo.png`, `ui/logo-small.png` | The logo of Triumph Online, drawn by `tools/logo/logo.py`. The game uses the PNG files. |
| `sounds/`, `music/` | OGG Vorbis. The sounds are as loud as in the original, and the game evens them out. Every music track has -20 LUFS. |
| `midi/` | The original music. Not part of the built game. |

## Objects

- `fadeIn` and `fadeOut` say how an object appears and disappears, besides its animations: the `effect` and
  its length in `ms`.
  - `fade` turns transparent, `burn` turns red and then transparent, `zoom` shrinks, `mosaic` vanishes in small squares and
    `door` closes from the sides. `fadeIn` runs the same way backwards.

## Levels

- `backdrops` are drawn first, in order. Their `x`, `y` is the top left corner.
  - A backdrop has either an `image` or a `colour`. With a `size`, the image is repeated to fill it and cut off at the edge.
  - `solid` means units cannot pass: `box` blocks the whole rectangle, `shape` only the visible pixels.
- `objects` are drawn on top. Their `x`, `y` is where the image's hotspot goes. An
  object marked `template` is not in the level at the start. The rules create it later.
- A backdrop that is not solid clears the walls below it. Caves is one solid rock with floors drawn over it.
- `blend: "or"` combines the bits of the colour with the picture behind it.

## Objects

- Animations are listed by name, then by direction. Direction 0 is right, 8 is up, 16 is left and 24 is down.
- An animation's `speed` is `[slowest, fastest]` in percent of one image per tick. There are 50 ticks per second.
- `repeat` 0 means for ever. When repeating, it goes back to image `backTo`.
- A movement's `speed` is in eighths of a pixel per tick. `directions` is a bit mask of the possible starting directions.
- The `steps` of a path are `[speed, x, y, pause]`.
