# Development

How to build the game, check it and publish it, and how it is put together.

## Building

You need Go 1.27 or newer. On Linux you also need a C compiler and the X11, OpenGL and ALSA development files.

```bash
go run ./cmd/triumph
```

To start at a later mission, for testing (nothing is saved):

```bash
go run ./cmd/triumph -mission 7
```

The browser version is part of the server. To try it, build both and open <http://localhost:2099>:

```bash
./scripts/web.sh
go run ./cmd/triumph-server
```

To see how many full rooms this computer can run at once, without graphics:

```bash
go run ./cmd/triumph-load
```

## Checks

Before committing, run all checks and build every platform into `build/`. This also needs Python 3 with numpy and Pillow, and
Chromium or Chrome:

```bash
./scripts/check.sh
```

GitHub runs the same checks on every push to `master` and on every pull request. `./scripts/check.sh rules` runs only one part;
the script lists them all.

- **Rules:** tests of the single rules, and whole games that bots play on every level and in every mode.
- **Network:** clients with added delay, jitter and lost connections finish matches in every mode.
- **Protocol:** everything that the server reads is also tested with random data.
- **Browser:** a real Chromium plays a match against the desktop client.

## Releases

Versions have no numbers: each one is a commit, named by the first seven characters of its hash. A release has the tag
`build-` and this hash.

To publish the newest commit of `master`, open [Release](https://github.com/szymor/triumph-online/actions/workflows/release.yml)
on GitHub and press "Run workflow". If all checks pass, this makes the release and removes the older ones. Servers are updated by
hand, as [Hosting a server](hosting.md) says.

To build the downloads of the current commit into `build/release/` without publishing them:

```bash
./scripts/release.sh
```

## Structure

```
             ┌──────────── sim (pure rules, no I/O) ────────────┐
             │                                                  │
 client ── local session (this computer)        server ── rooms ── one sim each
   └────── remote session (online) ── WebSocket ──┘
```

**One rule above all: `sim` knows nothing about graphics, files, clocks or networking.** It takes the players' inputs and
advances one tick. Local games run it in the client, and online games run it on the server.

| Path | Purpose |
|---|---|
| `cmd/triumph`, `cmd/triumph-server`, `cmd/triumph-load` | The game, the server and the load test. The server must not import Ebitengine |
| `internal/sim` | Units, weapons, orders, modes, winning and losing, bots that command |
| [`internal/sim/ai`](../internal/sim/ai) | Lua scripts: what soldiers and bugs decide |
| `internal/campaign` | Missions, merits and the prices of supplies |
| `internal/level` | Loads the levels, images and objects |
| `internal/session` | One interface for local and remote games |
| `internal/protocol` | The messages, their encoding and the version number |
| `internal/server` | Lobby, rooms, chat and limits |
| `internal/client` | Screens, drawing, input and sound |
| `internal/storage` | Saved files: a folder on the desktop, local storage in the browser |
| `internal/web` | The page of the browser version, which the server hands out |
| `internal/release` | The version of a program |
| [`assets/`](../assets) | Graphics, sounds, levels and texts from the original, and their formats |
| [`tools/extract`](../tools/extract) | Exports the assets from the original game, which is not included here |
| [`deploy/`](../deploy) | Settings and service file for a server |

### Rules

- The game runs at 50 ticks a second, like the original. Drawing interpolates between ticks.
- All chance comes from one seed, so the same inputs give the same game.
- [Rules of the original game](original-rules.md) says how the original behaves and where we differ. The
  [skirmish rules](skirmish-rules.md) are new.

### Network

- The server decides everything, and clients only send inputs. It sends 25 frames a second with only what has changed, about 5 to
  7 kB/s to each player.
- The client predicts its own commander with the real rules for movement. Everything else is shown at least 60 ms late, so
  that it moves evenly. Shots come from the server, so they appear after the delay.
- The client confirms every frame, and the server leaves some out while the confirmations are late. After a gap, the game
  catches up at up to three times the speed.
- A connection that is silent for 5 seconds is replaced by a new one. A bot plays meanwhile, for up to a minute.
- Everybody sees the whole map, so nothing has to be hidden from clients.
- A client and a server work together if they have the same protocol number.

### Browser

- The page comes from the game server itself, so both always fit together. The download is 11 MB without the music.
- Everything must work without threads, without direct access to files, and with WebSockets as the only connection.
- It needs no encryption, so features that browsers keep for encrypted pages are not used.

### Load

`triumph-load` with 4 random players in every room, at the highest difficulty, on a Ryzen 3 PRO 4450U. A tick may take 20 ms.

| Rooms | Limit for troops and bugs | Threads | Average tick | Processor per room | Memory per room |
|---|---|---|---|---|---|
| 20 | 50 | 1 | 0.12 ms | 0.60% of a thread | 104 kB |
| 200 | 50 | 8 | 0.29 ms | 1.44% of a thread | 91 kB |
| 100 | 100 | 8 | 0.31 ms | 1.53% of a thread | 91 kB |

This is without networking. With half of the time left free, a thread runs 33 rooms or more.
