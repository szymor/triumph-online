# Plan and decisions

What was decided, what is done and what is still open. [Development](development.md) describes how the game is built.

## Decisions

| Topic | Decision |
|---|---|
| Rules | The original's rules, speeds and damage where they could be found out. [Differences](original-rules.md#differences-in-triumph-online) are listed |
| Modes | Campaign, Extermination, Survival, Army vs Army |
| Platforms | Linux, Windows, and browsers without the music |
| Program | Go with Ebitengine. Lua scripts for soldiers and bugs |
| Local multiplayer | Up to 4 players at one computer. Online, one player per computer |
| Online | Nicknames only, public rooms, private rooms with codes, chat in the lobby and in matches |
| Default server | `vps-c44a76f3.vps.ovh.net:2099`, without encryption. It can be changed in the options, and anyone can host their own. Port 2099 has to stay open for older copies of the game |
| Releases | By a button on GitHub. Only the newest one is kept, and servers are updated by hand |
| Licence | GPL-3.0 for the code. The original's assets are in this repository, with credit to Anthony Lopes |

## Done

| Milestone | Result |
|---|---|
| M0: Project setup | Repository, licence and check script |
| M1: Extraction | Graphics, sounds, music, levels and rules of the original |
| M2: First playable mission | Desert Canyon |
| M3: Campaign | Nine missions with briefings, merits, retries, endings and saved progress |
| M4: Skirmish | Three modes with bots |
| M5: Online | Lobby, rooms, chat, prediction, coming back after a lost connection |
| M6: First release | Downloads, server settings, encryption, hosting guide |
| M7: Automated builds | Checks and releases on GitHub |
| M8: Browser version | Handed out by every game server |
| Afterwards | Local multiplayer, driving tanks and manning cannons, supplies, new screens, balanced sound |

## Still to be tried by people

- An online match between players in separate homes. The tests ran from one computer, also over the internet.
- The campaign alone. The simulated players won missions 1 to 5 alone at the lowest difficulty, but needed three for missions 6
  and 8, and four for 7 and 9.
- The prices of the supplies.
- A real gamepad, and Firefox.

## Later

Gameplay improvements and new maps, without a fixed plan.

**Dropped:** Domination and Crystal Defence, which were tried out in pictures, and several players at one computer in an online
room: few would use it, and the server and the rooms would become much more complicated.

**Not planned:** accounts, rankings, playable bugs, a level editor.
