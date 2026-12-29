# Triumph Online

Lead an army against the Kratte, a race of alien bugs. Your troops fight by themselves. You give the orders, bring in
reinforcements and try to stay alive.

Triumph Online is a remake of *Triumph! War 2099* from 2001, for Linux, Windows and the browser. It is free, and its code is open.

![The title screen](docs/screenshots/title.jpg)

- **Campaign:** the nine missions of the original, alone or with up to three others.
- **Skirmish:** single games on the original's levels, with bots as allies or rivals.
- **Online:** rooms for up to four players, with chat. You need no account, only a name.
- **One computer, four players:** share the keyboard, the mouse and gamepads.

## Play

1. Download the game for Linux or Windows from the [releases](https://github.com/szymor/triumph-online/releases).
2. Unpack it and start `triumph`, or `triumph.exe` on Windows.

Windows may warn about an unknown publisher, because the program is not signed.

Every game server also has a browser version, which needs no download and has no music. Open the server's address in a
current Chrome, Edge or Firefox.

"How to play" in the title menu explains every unit and pickup.

## Controls

| Key | Action |
|---|---|
| W A S D | Move |
| V | Fire, open and close doors, use computer terminals |
| B, then a direction | Order nearby troops: up attack, left normal, down defend, right follow |
| V and B together | Throw a grenade |
| B next to a tank or a free cannon | Get in, and out again. Inside, you drive or aim, and fire |
| M | Turn the mouse on or off. You aim at the pointer: the left button fires, the right one gives orders, both throw a grenade |
| Enter | Chat. Tab switches between everyone and your team. In the lobby and in rooms, T opens the chat |
| Esc | Pause. Online games go on |
| N, F11, F3 | Mute, full screen, frame rate and delay |

The menus work with the arrow keys and Enter, the mouse, or a gamepad.

### Several players at one computer

Up to four people can play the campaign and skirmishes on one screen. "Players and controls" in the options sets how many
there are and who uses the keyboard, the mouse or a gamepad. You can change all keys and buttons there. They start as:

| Player | Move | Fire | Orders |
|---|---|---|---|
| 1 | W A S D | V | B |
| 2 | O K L ; | Enter | Right Shift |
| 3 | Arrows | Numpad * | Numpad - |
| 4 | Gamepad: left stick or D-pad | Right trigger | Left trigger |

The right stick of a gamepad aims. Many keyboards miss keys when several players hold some at once, but gamepads do not.

## Campaign

![Hold Base, the fifth mission: the bugs besiege the base](docs/screenshots/hold-base.jpg)

Each mission begins with a briefing. You win when all bugs and eggs are gone and the mission's own goals are met. If you
die, you come back after 10 seconds, as long as some of your army is left.

![The briefing of the third mission](docs/screenshots/briefing.jpg)

Killed bugs earn merits, and lost soldiers cost some. Merits buy supplies for the next mission, such as grenades, a squad or
a tank. They also pay for another try after a defeat, which costs 100. Without enough merits, the campaign is over.

The game saves your progress before each mission, in the folder `triumph-online` in `~/.config` on Linux and in `%AppData%` on
Windows.

![Crystal Chamber, the last mission](docs/screenshots/crystal-chamber.jpg)

## Skirmish

- **Extermination:** destroy every bug and every egg.
- **Survival:** hold out against waves of bugs that keep growing. The game remembers your best wave for each level and
  difficulty.
- **Army vs Army:** up to four commanders lead their own armies, alone or in teams. There are no bugs. Every level but Inside
  1st level has it.

![Army vs Army: two teams fight around a base](docs/screenshots/army-vs-army.jpg)

The [skirmish rules](docs/skirmish-rules.md) have all the numbers.

## Online

Join a public room, or enter the code of a private one. You can also open your own: the host chooses the mode, the level and
the bots, and can play the campaign with the others too. There is one player at each computer.

If you lose your connection, a bot plays for you, and you have a minute to come back. `/mute` and a name hides what somebody
writes.

You can also play on a server of your own, at home or on the internet: see [Hosting a server](docs/hosting.md). Players
choose the server in the options.

## About

*Triumph! War 2099* was made by Anthony Lopes of Darksun Games, who created its graphics, sounds, code and levels. This
remake by Szymon Morawski is a new program. It follows the original's rules and uses its graphics, sounds, music and levels. It
is an unofficial fan project, not affiliated with or endorsed by the original's author.

The code is licensed under the [GNU GPL, version 3](LICENSE). The original's assets are not covered by it; see
[CREDITS.md](CREDITS.md).

To build the game or change it, start with [Development](docs/development.md).
