# Triumph Online: implementation plan

A new game based on *Triumph! War 2099* (Anthony Lopes, Darksun Games, 2001), written in Go with Ebitengine.
Single-player comes first, then online play.

## 1. Agreed scope

| Topic | Decision |
|---|---|
| Modes, first release | Campaign, Extermination, Survival, Army vs Army |
| Skirmish | The non-campaign modes offline, on any original level |
| Platforms | Linux and Windows; browser later, but its limits apply from day one |
| Gameplay | Original rules, speeds and damage where recoverable; improvements come later |
| Local multiplayer | Up to 4 players at one computer, in the campaign and skirmishes. Online, one player per computer |
| Online | Nicknames only, public rooms, private rooms with join codes, lobby and match chat |
| Hosting and CI | GitHub, with GitHub Actions added after the first release (M7) |
| Code licence | GPL-3.0; it does not cover the original assets |
| Default server | `vps-c44a76f3.vps.ovh.net:2099`, changeable in settings; anyone can host their own |
| Assets | Committed to this repo with credit to Anthony Lopes; music kept separate so it can be replaced |

Not in the first release: accounts, rankings, playable bugs, a level editor, new maps.

## 2. What we know about the original

Checked against `2099_23.exe`:

- 9 missions, each 1024×768 and one screen: Desert Canyon, Desert Rocks, Flash back, Retake Base, Hold Base, Hanger,
  Inside 1st level, Caves, Crystal Chamber.
- 995 images, 62 sounds and 14 MIDI tracks extract with the existing tools.
- Object names, placements and briefing texts decode.
- Mission logic in all 9 missions splits cleanly into 6,884 rules, using 47 distinct condition codes and 44 action codes.

Not known yet:

- What most of those codes and their parameters mean.
- How floors are stored. Draft renders show them black or as noise.
- Which images belong to which animation and direction, beyond the first frame.

## 3. Architecture

```
             ┌──────────── sim (pure rules, no I/O) ────────────┐
             │                                                  │
 client ── local session (single-player)        server ── rooms ── one sim each
   └────── remote session (online) ── WebSocket ──┘
```

**One rule above all: `sim` knows nothing about graphics, files, clocks or networking.** It takes player inputs and
advances one tick. Single-player runs it in the client and online play runs it on the server.

| Path | Purpose |
|---|---|
| `cmd/triumph` | Game client |
| `cmd/triumph-server` | Headless server; must not import Ebitengine |
| `internal/sim` | Units, weapons, orders, modes, win and loss rules, bots |
| `internal/sim/ai` | Lua scripts: what soldiers and bugs decide |
| `internal/level` | Level format, loading and validation |
| `internal/session` | Common interface over local and remote games |
| `internal/protocol` | Message types, encoding, version number |
| `internal/server` | Lobby, rooms, chat, limits |
| `internal/client` | Rendering, input, audio, screens |
| `assets/` | Sprites, sounds, levels, texts; `assets/music/` is separate |
| `tools/extract` | Python extraction pipeline, based on `triumph-war-2099-re` |

### Libraries

Go 1.27, Ebitengine v2.10, `coder/websocket` v1.8, `gopher-lua` v1.1 and `ebitenui` v0.7 for menus. Versions were
current on 2026-12-28. `ebitenui` is pre-1.0, so it stays behind our own screen code. Chat input is tried out early, in M2.

### Simulation

- Fixed tick at the original's frame rate, read from its application header in M1. Rendering interpolates between ticks.
- A seeded random generator, so a match can be replayed from its inputs in tests.
- Collision mask and pathfinding grid are generated from each level.
- A spatial grid handles nearby-unit queries.

### Networking

- The server decides everything. Clients send inputs only.
- State updates about 20 times a second, sending only what changed, plus full snapshots on join.
- The client predicts its own commander and interpolates everything else.
- Everyone sees the whole map, as in the original, so nothing needs hiding from clients.
- The first message carries a protocol version. A mismatch gives a clear "please update" message.

### Browser rules that apply from the start

- WebSockets only.
- Assets are read through an `fs.FS`, never by direct file path.
- Settings go through a small storage interface: a file on desktop, local storage in the browser.
- No reliance on multiple threads in the client.
- Audio starts only after the first click or key press.
- The browser client leaves out the music, so the game downloads faster. Sound effects stay. Linux and Windows keep both.
- `scripts/check.sh` builds the client for WebAssembly from M0, so breakage shows up early.

## 4. Milestones

Each milestone ends in something that runs.

### M0: Project setup
- `.gitignore` for `WAR2099v23/`, committed before anything else.
- Go module, folder layout, README, credits file.
- GPL-3.0 licence for the code; the original assets are excluded.
- `scripts/check.sh`, run locally until CI exists: formatting, `go vet`, tests, and builds of the Linux and Windows
  clients, the server and the WebAssembly client.

**Done when** the check script passes and an empty window opens on Linux and Windows.

### M1: Extraction
- Bring the extractor into `tools/extract` and add levels, animations, transparency, floors and collision.
- Write a readable dump of the mission rules, naming the 47 conditions and 44 actions.
- Produce a **rules reference** in `docs/original-rules.md`: speeds, health, damage, ranges, fire rates, spawn timing,
  AI behaviour, objectives, merits and difficulty. Each value is marked *decoded*, *measured* or *guessed*.
- Convert MIDI to OGG. Check the SoundFont's licence first, since the result is committed.
- Commit the generated assets, so building the game never needs the original.

**Done when** all 9 levels render like screenshots of the original running under Wine, and the reference covers every
unit and weapon.

### M2: First playable mission
- Core simulation: commander, troops, the 4 orders, bugs, eggs, weapons, grenades, barrels, respawning.
- Client: rendering, keyboard and optional mouse aiming, sound, heads-up display, scalable window.
- Desert Canyon from start to finish.
- Text input prototype for chat.
- **Load test:** several full rooms without graphics, recording CPU and memory per room.

**Done when** Desert Canyon can be won and lost, and the load test shows a safe number of rooms for the VPS.

Desert Canyon already needed tanks, reinforcements, air support, growplants and Advanced Krates, so these are done here
instead of in M3.

**Load test result** (`go run ./cmd/triumph-load`, 4 random players, highest difficulty, on a Ryzen 3 PRO 4450U):

| Rooms | Troop and bug limit | Threads | Average tick | CPU per room | Memory per room |
|---|---|---|---|---|---|
| 20 | 50 | 1 | 0.03 ms | 0.14% of a thread | 67 kB |
| 200 | 50 | 8 | 0.06 ms | 0.29% of a thread | 67 kB |
| 100 | 100 | 8 | 0.07 ms | 0.34% of a thread | 68 kB |

A tick may take 20 ms. At half load, one thread could run about 150 rooms' rules. This leaves out networking, which does
not exist yet and will probably be the real limit. Until M6 measures it on the VPS, plan for 25 rooms per core.

**With the Lua scripts** (added before M6) a tick takes about four times as long:

| Rooms | Troop and bug limit | Threads | Average tick | CPU per room | Memory per room |
|---|---|---|---|---|---|
| 20 | 50 | 1 | 0.12 ms | 0.60% of a thread | 104 kB |
| 200 | 50 | 8 | 0.29 ms | 1.44% of a thread | 91 kB |
| 100 | 100 | 8 | 0.31 ms | 1.53% of a thread | 91 kB |

At half load this is still 33 rooms per thread or more, so the plan of 25 rooms per core holds.

### M3: Campaign
- Remaining mechanics: doors, terminals, reinforcements, air strikes, tanks, cannons, breakable walls, telepads,
  evolver plants, Advanced Krates, ground bots and the crystal.
- All 9 missions with briefings, results, merits, continues, difficulty levels, endings and saved progress.

**Done when** the campaign can be completed from start to finish.

**Result:** the automatic tests win every mission at the lowest difficulty. One simulated player is enough for missions 1–5.
Missions 6 and 8 took three, 7 and 9 four, so a person still has to try those alone. Without any player, the troops of
missions 3, 4, 6, 7 and 8 last about as long as in recordings of the original at difficulty 3.

### M4: Skirmish
- Extermination and Survival on all 9 levels.
- Army vs Army: spawn points, team colours, teams and an AI commander.
- Setup screen: level, mode, difficulty, teams, bots.

**Done when** every mode starts and finishes on every level it supports. Levels that don't suit Army vs Army are
listed as unsupported, not shipped broken.

**Result:** automatic tests with bots finish every mode on every level. Extermination was won everywhere at the lowest
difficulty with three commanders.
- **Unsupported for Army vs Army:** Inside 1st level. Its long corridors keep the armies apart, so about three in four test
  matches ran into sudden death. All others support four armies.
- **Fairness:** the levels were not made for this, so chance decides who starts in which corner.
- The bot in `internal/sim/bot.go` only produces inputs, so M5 can use it for players who lose their connection.

### M5: Online
- Server with lobby, public and private rooms, join codes, ready state and host controls.
- Remote play for all four modes, including co-op campaign.
- Chat in the lobby and in matches, with team chat, muting, length limits and rate limits.
- Disconnects: a bot takes over and the player can rejoin the same slot for a short time.
- Protection: message size limits, input validation, connection and room caps, idle timeouts. A crash in one room
  must not affect others.
- Server address in settings, with a connection test.

**Done when** 4 players on separate machines finish a match in each mode, including with 150 ms of simulated delay and
one player reconnecting.

**Result:** automatic tests let four network clients finish a match in each mode, with 150 ms of delay and one of them
reconnecting. They run on one computer, so a match between people on separate machines still has to be tried.
- **Traffic:** about 5 to 7 kB/s to each player. The server sends 25 frames a second, and only what has changed.
- **Prediction:** the client runs the real movement rules for its own commander. In the test, the server's answer moves it
  by less than 0.1 pixels on average. Everything else is shown at least 60 ms late, so that it moves evenly.
- **Bad connections:** the client confirms every frame, and the server leaves some out while the confirmations are late.
  In a simulation, the picture on a line with 4 kB/s is 0.5 s old on average, and was 9.8 s old without this. After a
  gap, the game catches up at up to three times the speed. The player is told after a second without news, and a
  connection that is silent for 5 seconds is replaced by a new one. `internal/server/network_test.go` measures delay,
  jitter, loss, freezes and slow lines.
- **Shots** come from the server, so they appear after the delay, a little behind a running commander.
- **Campaign:** merits belong to the room and are gone with it. The host can choose any mission to go on from.

### Remarks before the release (done)
- Dying bugs burn away, and tanks, shields, slime, the tractor beam and the mission's result have the original's transitions.
- The help shows the terminal on a wall and the evolver plant fully grown. Longer texts are justified.
- Lua scripts control soldiers and bugs. 53 whole games on all levels and in all modes ran exactly as with the Go code that
  they replace.

### M6: First release
- Server settings through a config file, flags and environment variables.
- TLS with automatic certificates, a systemd unit and a self-hosting guide.
- Deployment to the VPS, Linux and Windows downloads built by a local release script, a version check.

**Done when** a new player can download the game, join the official server and play, and someone else can host a server
using only the guide.

**Result:** the server settings, encryption, the systemd unit, the [hosting guide](hosting.md), the version check and
`scripts/release.sh` are done. The packed Linux game and the Windows game under Wine were tried with the packed server.
In a Debian 12 container, the server was installed by the guide, got its certificate from a local test service
(Pebble), and was played on over encryption, also behind nginx, and through a crash. The server
runs on the VPS as the guide describes, without encryption on port 2099, and two players shared a match there over the
internet. The music stays as it is, although its SoundFont names no licence; [CREDITS.md](../CREDITS.md) says so. The
downloads are on the [releases page](https://github.com/szymor/triumph-online/releases).

- An address without a port is encrypted if it is a name on the internet, and goes to port 443.
- The official server is not encrypted for now. If it gets a certificate later, port 2099 has to stay open for older
  copies of the game.
- The version check only asks the server that the player has chosen, and no one else.

### M7: Automated builds
- GitHub Actions runs the check script on every push and pull request.
- A button on GitHub builds and publishes the Linux, Windows and server downloads of the newest commit, and then removes
  the older releases.

**Done when** the button produces a complete release without other manual steps.

The VPS is updated by hand, as the [hosting guide](hosting.md) says: GitHub has no access to it, and every update ends the
running games.

### M8: Browser version
- The game server hands out the page itself, on its own port, so that the page and the server always fit together.
  `scripts/web.sh` builds it into the server. The download is 11 MB without the music.
- No certificate is needed: a page without encryption may connect to a server without encryption. The game runs without
  the features that browsers keep for encrypted pages.
- A loading screen shows the progress, and says what is wrong if the game cannot run.
- The browser keeps its shortcuts in the menus. During a battle the game gets all keys, and the browser asks before it
  leaves the page. Esc out of full screen opens the menu, a hidden page pauses a local game, and an online game goes on.
- A test plays a match between a real Chromium and the desktop client, also on GitHub.

**Done when** browser and desktop players can share a room.

### After M8
- **Supplies (done):** after the briefing, merits buy things for the next mission. The prices are in
  `internal/campaign/campaign.go`, and the effects in `internal/sim/supplies.go`. Reserve squads come by themselves when fewer
  than five troops are left, and those that were not needed go on to the next mission. Online, the host buys for the room.

### Later
Gameplay improvements, new maps. Domination and Crystal Defence were tried out in pictures and dropped.
Several players at one computer in an online room were dropped too: few would use it, and the server and the rooms would
become much more complicated.

## 5. Testing

- **Rules:** unit tests for each entry in the rules reference.
- **Whole matches:** recorded inputs replayed with a fixed seed, plus bot-only matches on every level and mode to catch
  crashes and matches that never end.
- **Protocol:** round-trip tests and fuzzing of everything the server reads.
- **Network:** automated clients with added delay and dropped connections.
- **Faithfulness:** side-by-side comparison with the original under Wine.

## 6. Main risks

| Risk | Response |
|---|---|
| Some original rules can't be decoded | Measure them in the running original, mark them as guessed, tune by playing |
| Original levels are unbalanced for Army vs Army | Add spawn points per level and drop unsuitable levels |
| Too many units for the VPS or bandwidth | Load test in M2, room caps, sending only changes |
| WebSocket delays on poor connections | Prediction and interpolation; test with simulated delay |
| Music may belong to third parties | Separate folder, game works without it, replace on request |
| Large browser download | Load music on demand, compress assets |

## 7. Needed from the project owner

- **Before M7:** the GitHub repository. Until then, the module path assumes `github.com/szymor/triumph-online`.
- **Before M6:** VPS operating system, CPU, memory and bandwidth, and whether ports 80 and 443 are free.
