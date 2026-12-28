# Triumph Online

A top-down game of armies against alien bugs, a remake of *Triumph! War 2099*.
You lead a squad of AI troops through a campaign, skirmishes and online matches.

**Status:** early development. The campaign, skirmishes and online play work. There is no official server yet, so online
games need your own (see below). The browser version has no music.
See the [implementation plan](docs/implementation-plan.md).

## About

| | Original | Remake |
|---|---|---|
| **Name** | *Triumph! War 2099* | Triumph Online |
| **Author** | Anthony Lopes, Darksun Games | Szymon Morawski |
| **Year** | 2001 | in development |

In the original, one to four commanders shared a computer and led an army of AI troops through nine missions against the
Kratte, a race of alien bugs. Anthony Lopes made its graphics, sounds, code and levels, all with Clickteam's Click & Create.

The remake is a new program in Go. It follows the original's rules, uses its graphics, sounds, music and levels, and adds
skirmishes, online play, bots and new screens. It is an unofficial fan project, not affiliated with or endorsed by the
original's author. See [CREDITS.md](CREDITS.md).

## Controls

| Key | Action |
|---|---|
| W A S D or arrows | Move |
| V | Fire, open and close doors, use computer terminals |
| G, or V and B together | Throw a grenade |
| B, then a direction | Order nearby troops: up attack, left normal, down defend, right follow |
| M | Aim with the mouse: left button fires, right button gives orders, both throw a grenade |
| Enter | Chat. Tab switches between everyone and your team. T opens the chat in the lobby and in rooms |
| Esc, N, F11, F3 | Pause (online games go on), mute, full screen, frame rate and delay |

The menus work with the arrow keys and Enter, or with the mouse. "How to play" in the title menu explains every unit and
pickup.

Progress is saved before each mission, in `triumph-online` in your settings folder (`~/.config` on Linux, `%AppData%` on
Windows). A lost mission can be tried again for 100 merits. Without enough merits, the campaign is over.

### Skirmish

A single game on any of the nine levels, with up to three bots as allies or rivals:

- **Extermination:** destroy every bug and egg.
- **Survival:** hold out against waves of bugs that keep growing. The best wave is kept for each level and difficulty.
- **Army vs Army:** up to four commanders with their own armies, alone or in teams, and no bugs. Not available on Inside
  1st level.

### Online

Up to four players share a room, which is either public or needs its code. The host chooses the mode (the campaign too),
the level and the bots. Bots also take over for players who lose their connection. They have a minute to come back.
`/mute` and a name hides what somebody writes.

To host games, run the server and let the others enter your address under Options, Server. It listens on TCP port 2099:

```bash
go run ./cmd/triumph-server
```

`-help` lists its limits. Connections are not encrypted yet; that comes with the first release.

## Building

You need Go 1.27 or newer. On Linux you also need a C compiler and the X11, OpenGL and ALSA development files.

```bash
go run ./cmd/triumph
```

To start at a later mission, for testing (nothing is saved):

```bash
go run ./cmd/triumph -mission 7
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
- [`docs/skirmish-rules.md`](docs/skirmish-rules.md): the rules of the skirmish modes
- [`internal/sim/ai/`](internal/sim/ai): the Lua scripts that decide what soldiers and bugs do
- [`tools/extract/`](tools/extract): the exporter. It needs the original game, which is not included here

## Licence

The code is licensed under the [GNU GPL, version 3](LICENSE). Assets from the original game are not covered by it; see
[CREDITS.md](CREDITS.md).
