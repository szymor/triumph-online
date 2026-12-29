# Triumph Online

A top-down game of armies against alien bugs, a remake of *Triumph! War 2099*.
You lead a squad of AI troops through a campaign, skirmishes and online matches.

**Status:** early development. The campaign, skirmishes and online play work. The game uses the official server unless you
choose another one; its connections are not encrypted yet. A server also hands out a browser version, which has no music.
See the [implementation plan](docs/implementation-plan.md).

**Download** the game for Linux or Windows from the [releases](https://github.com/szymor/triumph-online/releases), unpack it
and start `triumph` or `triumph.exe`. Windows may warn about an unknown publisher, because the program is not signed.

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

These are the first keys of player 1:

| Key | Action |
|---|---|
| W A S D or arrows | Move |
| V | Fire, open and close doors, use computer terminals |
| V and B together | Throw a grenade |
| B, then a direction | Order nearby troops: up attack, left normal, down defend, right follow |
| B next to a tank or a free cannon | Get in, and out again. Inside you drive or aim, and fire |
| M | Turn the mouse on or off. The commander aims at the pointer: left button fires, right button gives orders, both throw a grenade |
| Enter | Chat. Tab switches between everyone and your team. T opens the chat in the lobby and in rooms |
| Esc, N, F11, F3 | Pause (online games go on), mute, full screen, frame rate and delay |

### Several players at one computer

Up to four people can play the campaign and skirmishes together on one screen. "Players and controls" in the options
sets how many, and who uses the keyboard, the mouse (one player) or a gamepad. All keys and buttons can be changed there.

| Player | Move | Fire | Orders |
|---|---|---|---|
| 1 | W A S D | V | B |
| 2 | O K L ; | Enter | Right Shift |
| 3 | Arrows | Numpad * | Numpad - |
| 4 | Gamepad: left stick or D-pad | Right trigger | Left trigger |

Fire and orders together throw a grenade.

The right stick of a gamepad aims, which can be turned off. Many keyboards miss keys when several players hold some at once;
gamepads do not. In online games, there is one player at each computer.

The menus work with the arrow keys and Enter, with the mouse, or with a gamepad. "How to play" in the title menu explains every unit and
pickup.

Progress is saved before each mission, in `triumph-online` in your settings folder (`~/.config` on Linux, `%AppData%` on
Windows). Merits buy supplies before a mission, such as troops or a tank.
A lost mission can be tried again for 100 merits. Without enough merits, the campaign is over.

### Skirmish

A single game on any of the nine levels, with up to four commanders: people at this computer, and bots as allies or rivals:

- **Extermination:** destroy every bug and egg.
- **Survival:** hold out against waves of bugs that keep growing. The best wave is kept for each level and difficulty.
- **Army vs Army:** up to four commanders with their own armies, alone or in teams, and no bugs. Not available on Inside
  1st level.

### Online

Up to four players share a room, which is either public or needs its code. The host chooses the mode (the campaign too),
the level and the bots. Bots also take over for players who lose their connection. They have a minute to come back.
`/mute` and a name hides what somebody writes.

Anyone can host a server, at home for friends or on the internet with encryption: see [Hosting a server](docs/hosting.md).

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

The browser version is part of the server. To try it, build both and open <http://localhost:2099>:

```bash
./scripts/web.sh
go run ./cmd/triumph-server
```

Before committing, run all checks and build every platform into `build/`. This also needs Python 3 with numpy and Pillow, and
Chromium or Chrome:

```bash
./scripts/check.sh
```

GitHub runs the same checks on every push to `master` and on every pull request. `./scripts/check.sh rules` runs only one part;
the script lists them all.

To build the downloads of the current commit into `build/release/`:

```bash
./scripts/release.sh
```

Versions have no numbers: each one is a commit, named by the first seven characters of its hash. A release has the tag
`build-` and this hash.

To publish the newest commit of `master`, open [Release](https://github.com/szymor/triumph-online/actions/workflows/release.yml)
on GitHub and press "Run workflow". If all checks pass, this makes the release and removes the older ones.

## Where things are

- [`assets/`](assets): graphics, sounds and levels exported from the original, and their file formats
- [`docs/hosting.md`](docs/hosting.md): how to run a server, and [`deploy/`](deploy) the files for it
- [`docs/implementation-plan.md`](docs/implementation-plan.md): what is built and what comes next
- [`docs/original-rules.md`](docs/original-rules.md): how the original game behaves
- [`docs/skirmish-rules.md`](docs/skirmish-rules.md): the rules of the skirmish modes
- [`internal/sim/ai/`](internal/sim/ai): the Lua scripts that decide what soldiers and bugs do
- [`tools/extract/`](tools/extract): the exporter. It needs the original game, which is not included here

## Licence

The code is licensed under the [GNU GPL, version 3](LICENSE). Assets from the original game are not covered by it; see
[CREDITS.md](CREDITS.md).
