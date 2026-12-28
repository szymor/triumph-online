# Triumph Online

A top-down game of armies against alien bugs, based on *Triumph! War 2099* by Anthony Lopes (Darksun Games, 2001).
You lead a squad of AI troops through a campaign, skirmishes and, later, online matches.

**Status:** early development. The first mission, Desert Canyon, can be played alone. The browser version has no music.
See the [implementation plan](docs/implementation-plan.md).

## Controls

| Key | Action |
|---|---|
| W A S D or arrows | Move |
| V | Fire |
| G, or V and B together | Throw a grenade |
| B, then a direction | Order nearby troops: up attack, left normal, down defend, right follow |
| M | Aim with the mouse: left button fires, right button gives orders, both throw a grenade |
| Enter | Chat (only on your own screen for now) |
| Esc, N, F11, F3 | Pause, mute, full screen, frame rate |

## Building

You need Go 1.27 or newer. On Linux you also need a C compiler and the X11, OpenGL and ALSA development files.

```bash
go run ./cmd/triumph
```

```bash
go run ./cmd/triumph-server
```

To see how many full rooms this computer can run at once, without graphics:

```bash
go run ./cmd/triumph-load
```

Before committing, run all checks and build every platform into `build/`. This also needs Python 3 with numpy and Pillow:

```bash
./scripts/check.sh
```

## Where things are

- [`assets/`](assets): graphics, sounds and levels exported from the original, and their file formats
- [`docs/implementation-plan.md`](docs/implementation-plan.md): what is built and what comes next
- [`docs/original-rules.md`](docs/original-rules.md): how the original game behaves
- [`tools/extract/`](tools/extract): the exporter. It needs the original game, which is not included here

## Licence

The code is licensed under the [GNU GPL, version 3](LICENSE). Assets from the original game are not covered by it; see
[CREDITS.md](CREDITS.md).
