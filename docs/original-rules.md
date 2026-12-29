# Rules of the original game

How *Triumph! War 2099* (version 2.3) behaves. The new game follows these rules, apart from the
[differences](#differences-in-triumph-online) at the end.

The rules come from the event scripts in the original executable. [`original-rules/`](original-rules) holds a readable
copy of every script. For a detail that is missing here, look there.

Each section says how sure we are:

- **Decoded**: read directly from the game's data.
- **Measured**: seen in a recording of the original running under Wine.
- **Guessed**: a reasonable assumption. Check it before relying on it.

## Time and movement

| Rule | Value | Source |
| --- | --- | --- |
| Tick rate | 50 per second | Measured: an animation that changes every 5 ticks changed every 0.1003 s |
| Speed | `speed / 8` pixels per tick | Measured: Commander (speed 9) 56 px/s, Air Support (speed 30) 188 px/s. The formula gives 56.25 and 187.5 |
| Directions | 32. 0 is right, 8 up, 16 left, 24 down | Decoded |
| Turning | one direction (11.25°) per turn, the shorter way round | Decoded from the extension that does it |
| Diagonal speed | same as straight | Guessed |
| Animation speed | percent of one image per tick | Decoded and measured |

Units turn as often as their rules say, usually every 0.1 s. A half turn then takes 1.6 s.

**Timers** (decoded from the engine at `4368a9`, and the respawn measured): "every" is a countdown that belongs to one event.
It only runs while the conditions written before it hold, pauses otherwise, and starts again when it fires. So an event
that begins with its timer follows the mission's clock, while "button 1 held, every 0.25 s" counts only the time for
which the button is held. All units share the timer of an event. The dumped scripts show the order of the conditions.

Our respawn is simpler in one way: the original has one event, and so one countdown, for each way to still have an army
(troops, or only a Troop Carrier, and so on). If that changed during the wait, another countdown took over. Ours always takes 10 s.

Levels are 1024×768 and do not scroll. The status bar covers the top 32 rows.

### Speeds (decoded)

| Object | Speed | px/s | Notes |
| --- | --- | --- | --- |
| Commander | 9 | 56 | 15 with the "secret" cheat. Starts and stops with acceleration 50 |
| Troop | 7 | 44 | |
| Krate Bug | 9 | 56 | |
| Advanced Krate | 5 | 31 | |
| Tank | 3 | 19 | |
| Ground bot | 12 | 75 | |
| Alien shadow (a jumping bug) | 9 | 56 | |
| Air Support | 30 | 188 | |
| Troop Carrier | 5–60 | 31–375 | Follows a path set by the level and pauses in the middle |
| Bullet | 71 | 444 | |
| Plasma ball | 62 (63 from cannons) | 388 | Deceleration 0 |
| Plasma spark | 45 | 281 | Deceleration 45 |
| Flame | 54 | 338 | Deceleration 45. Each flame turns up to one direction either way at random |
| Thrown grenade | 40 | 250 | Deceleration 18 |
| Alien spit | 35 | 219 | |

### Slowing down and range

A deceleration value is looked up in a table inside the program (decoded, at file offset 0x39E58). That the table gives
256ths of a speed unit per tick is a **guess**. Smoke in a recording slows down in roughly this way, but too few pixels
to prove the exact numbers.

| Shot | Speed lost per tick | Lasts | Range |
| --- | --- | --- | --- |
| Flame | 2.50 | 0.43 s | 73 px |
| Plasma spark | 2.50 | 0.36 s | 51 px |
| Thrown grenade | 0.44 | 1.83 s | 229 px |

Flames and sparks disappear when they stop, and grenades explode (decoded). Bullets, plasma balls and spit fly until they
hit something or leave the level.

## Commander (decoded)

- Dies from one bite or one alien spit.
- Comes back 10 s after death at the player's spawn point, as long as one troop, Troop Carrier, Air Support or manned
  cannon is left. Measured: 10.0 to 10.2 s in three deaths at different times.
- Appears with a spawn shield. The shield destroys spit and bites, and does 5 damage to Krates and 50 to Advanced Krates.
- Carries one gun at a time and up to 8 grenades. Starts with 1 grenade.
- Bounces off walls, units, eggs, drums and canisters.

| Weapon | Fires every | Damage |
| --- | --- | --- |
| Auto gun | 0.25 s | 1 |
| Plasma gun | 0.25 s | 1. The ball leaves a spark when it dies, which can hit again |
| Flame gun | 0.18 s | 1 |
| Grenade (both buttons) | 0.33 s | 4 explosions of 2 each |
| SMAC suit | 0.33 s | 1, in addition to the gun |

**SMAC suit**: armour lying in missions 7–9. It takes 3 hits before breaking. If the commander dies in it, it stays on the
ground.

### Orders

Button 2 opens a bubble, then a direction picks the order. It reaches the troops that overlap the circle around the
commander.

| Direction | Order | Effect |
| --- | --- | --- |
| Up | Attack | Keep moving, prefer bugs and eggs |
| Down | Defend | Stop and fire faster |
| Left | Normal | Wander and fight at random |
| Right | Follow | Follow this commander, stop when touching them |

## Troops (decoded)

- Die from one bite or one alien spit.
- Every 2 s each troop rolls `a` = 0–29 and `b` = 0–14.
  - `a` 0–4: start moving, unless defending. When attacking, anything below 10 starts moving.
  - `a` 25 or more: stop, unless following.
  - `a` 6–10: fire.
  - `b` 0–5: turn toward a Krate. 11–12: an egg. 13–14: the level's objective marker.
  - When attacking, `b` 0–10 and 13–14 turn toward a Krate instead.
- They turn every 0.1 s.
- All of them turn toward the same Krate: the newest one. The same goes for eggs and tanks, and for Krates that turn
  toward troops. This is **inferred**. It fits three recordings of an idle Desert Canyon better than the other choices
  tried, such as spreading the targets. Troops alive after 20, 40, 60 and 80 s: about 17, 11, 6 and 2 in the recordings,
  and 19, 10, 5 and 2.5 in our rules.

| Weapon | Fires every | When defending |
| --- | --- | --- |
| Auto gun | 0.4 s | 0.2 s |
| Plasma gun | 0.35 s | 0.25 s |
| Flame gun | 0.25 s | 0.2 s |

## Vehicles and support (decoded)

| Unit | Health | Behaviour |
| --- | --- | --- |
| Tank | 10 | Rolls like a troop. Fires a bullet every 0.2 s while `a` is 11–15. Targets Krates (`b` 0–10), eggs (11–12), objective (13–14). Big explosion when destroyed |
| Ground bot | 7 | Same as the tank. Replaces it indoors |
| Cannon | 3 | Works once a **following** troop touches it, which uses up the troop. Plasma every 0.15 s while `a` is 6–10. A bite does 2, spit 1. The gunner dies, and the cannon can be manned again |
| Troop Carrier | – | Drops one troop per second while stopped. Kills bugs it drives over |
| Air Support | – | Crosses the level. Drops a troop every 1 s unless it is over a backdrop object, a bullet every 0.33 s and a grenade every 1 s |
| Zipline | – | Replaces Air Support indoors. Lasts 10 s and lands a troop with a grenade every 1 s |

## Bugs (decoded)

### Krate Bug

- Health is 2–6, by difficulty.
- Every 2 s it rolls `a` = 0–19, and every 0.1 s `b` = 0–29.
  - `a` 0–5: start moving. 15 or more: stop.
  - `a` 6–9: turn toward commander 1–4. Coming near one sets this.
  - `a` 10: turn toward a tank. 11: a troop (every 0.05 s). 13: a growplant.
  - `a` 6 or 10–13, with `b` 0–2: spit.
- Touching a commander starts a bite if `b` is 0–20, touching a troop if `b` is 0–10. While it stays on a troop it tries
  again every 3 s. The bite is a short lunge that starts at speed 30.
- A hit stuns it for as long as its "falling" animation lasts.
- When it eats a growplant it becomes an Evolving Bug, then an Advanced Krate.
- In missions 7–9 a Krate with `a` = 15 can jump. It becomes a shadow that hunts troops and commanders, and lands on them.
  At most 10 shadows at once in missions 7 and 8, 4 in mission 9.

### Advanced Krate

- Health is 20–80, by difficulty. Moves and attacks like a Krate.
- While `a` is 15 or more it releases Krates, up to the character limit.
- Releases a Krate every 0.33 s while dying.

### Egg

- Health 50.
- Every 0.5 s it has a 4 in 100 chance of hatching a Krate, up to the character limit.

## Damage to things (decoded)

| Object | Health | Notes |
| --- | --- | --- |
| Small canister | 5 | A grenade explosion does 5. Makes 4 grenade explosions |
| Large drum | 10 | A grenade explosion does 5. Burns with an explosion every 0.1 s, then leaves a fire from mission 4 on |
| Chemical tank | 7 | A grenade explosion does 5. Leaves slime |
| Fire, slime | – | 1 damage to bugs every 0.4 s |
| Door | none in 3–4, 15 in 5, 5 in 6–9 | Only bugs damage doors |
| Breakable wall, glass | 5 | Only bugs damage them. The walls of mission 4 never break |
| Crystal | 7 | Only bugs damage it |

A big explosion does 10 to eggs and Advanced Krates, and kills Krates.

A floor or another backdrop that is not solid removes the wall it is drawn over. The Caves are one solid rock with floors on
top.

Doors open and close with button 1 while the circle around the commander touches them. Locked doors first need their
terminal. Bullets, flames and plasma stop at closed doors, walls and glass.

## Pickups (decoded)

An invisible object bounces around the level. Every second it rolls 0–99 in mission 1 and 0–149 in the others.

| Roll | Drops | Unless there are already more than |
| --- | --- | --- |
| 0–5 | Ground reinforcements | 5 |
| 6–8 | Aerial reinforcements | 4 |
| 9 | Ground support | 1 |
| 11–12 | Auto gun | 3 |
| 13–14 | Plasma gun | 3 |
| 15–16 | Flame gun | 3 |
| 17–21 | Grenade | 7 |
| 22 to 22–27 (by difficulty) | Growplant | 3 |

- Reinforcements and support appear only while there are at least 5 troops fewer than the character limit.
- **BLITZ!** needs a value of 11 or less that is always 20, so it never appears on its own.
- Only commanders pick up support. Troops can pick up guns.

| Pickup | What it brings |
| --- | --- |
| Ground reinforcements | Missions 1–6: Troop Carrier. Missions 7–9: 5 troops beamed in |
| Aerial reinforcements | Missions 1–5: Air Support. Missions 6–9: zipline |
| Ground support | Missions 1–5: tank. Mission 6: nothing. Missions 7–9: ground bot |

Growplants are only dropped in missions 1–3. The later ones have none or start with some.

## Winning and losing (decoded)

A mission is won when no eggs, Krates, Advanced Krates or jumping bugs are left, plus the extra goals below. It is lost
when no commander, troop, Troop Carrier, Air Support or manned cannon is left. The banner stays for about 10 s.

| # | Mission | Earliest win | Extra goals and features |
| --- | --- | --- | --- |
| 1 | Desert Canyon | 35 s | – |
| 2 | Desert Rocks | 35 s | – |
| 3 | Flash back | 35 s | Use the terminal in the second building. The first building's terminal unlocks it |
| 4 | Retake Base | 35 s | A terminal unlocks the base |
| 5 | Hold Base | 30 s | Alarm at 22 s. From 25 s a Krate arrives every 0.25 s, up to the character limit, until 200 have died. Cannons |
| 6 | Hanger | – | Eggs, telepads |
| 7 | Inside 1st level | – | Use all 8 terminals. Jumping bugs, chemical tanks, ground bots |
| 8 | Caves | – | Use the terminal |
| 9 | Crystal Chamber | – | See below |

**Crystal Chamber**: Krates arrive every 0.25 s from 30 s on, until 150 have died. Advanced Krates then arrive every 0.5 s,
until 50 have died. Once 150 and 40 have died and both terminals are used, a beam lifts the crystal out. The mission is
won when the crystal is gone and the bugs are dead, and lost if the crystal breaks.

### Merits

- A mission gives `4 × bugs killed − troops lost − commanders lost`.
- An Advanced Krate already counts as a kill once it has taken as much damage as a Krate can.
- Merits add up over the campaign.
- After a failure, 100 merits buy another try. With fewer, the campaign ends.

## Options (decoded)

| Option | Range | Default |
| --- | --- | --- |
| Difficulty | 1–5 | 3 |
| Craze o' meter | 10–50 | 25 |
| Players | 1–4 | 1 |

| Difficulty | Krate health | Advanced Krate health | Highest growplant roll | Eggs removed |
| --- | --- | --- | --- | --- |
| 1 | 2 | 20 | 22 | "medium" and "easy" |
| 2 | 3 | 40 | 23 | "easy" |
| 3 | 4 | 50 | 24 | "medium" |
| 4 | 5 | 65 | 25 | none |
| 5 | 6 | 80 | 27 | none |

"Medium" and "easy" are invisible markers in the levels. Any egg under a marker is removed at the difficulties shown.
In Retake Base, the Advanced Krate is also removed at difficulties 1–3.

The **character limit** caps troops and bugs. The missions' own counter goes from 25 to 100 and starts at 50. The craze
o' meter sets it. That it carries over into the missions, and stays at least 25, is a **guess**.

The game also contains a "cheeze end" screen for easy or cheated wins. No rule leads to it, so players never see it.

## Controls (decoded)

The keys that the program starts with. The options offer other sets, and joysticks.

| | Move | Button 1 | Button 2 |
| --- | --- | --- | --- |
| Player 1 | W A S D | V | B |
| Player 2 | O K L ; | Enter | Shift |
| Player 3 | Arrows | Numpad * | Numpad − |
| Player 4 | W A S D | C | V |

Button 1 fires, opens doors and uses terminals. Button 2 gives orders. Both together throw grenades.

## Appearing and disappearing (decoded)

Besides their animations, some objects have a transition of Multimedia Fusion's own. A unit that fades out no longer takes
part in the game.

| Object | Transition |
| --- | --- |
| Krate, Advanced Krate, jumping Krate | Burns away in 0.45 s: the last picture turns red in the first half and transparent in the second (measured) |
| Tank, ground bot | Turn transparent in 1.01 s, under the explosion (measured) |
| Slime | Turns transparent in 1.13 s |
| Shield | Zooms away in 0.56 s. That it shrinks to its centre is a **guess** |
| Dust of a broken wall or glass | Three puffs. From mission 5 on, they fly in random directions and are gone when they stop, after 0.18 s (measured). Before, they stay where they are |
| Tractor beam | Opens from its middle in 2 s and closes in 2 s |
| Mission Complete, Mission Failed | Appear in squares of 8 pixels in 1.01 s and vanish in 2 s (measured) |

The original also opens and closes whole screens from the middle. A briefing closes in 0.34 s and a level opens in 4.06 s.
The mission's music starts when the level begins to open, but nothing moves and no other sound is heard until it is open
(measured in mission 1).

## Differences in Triumph Online

- **Screen:** the picture is 1366×768 (16:9). The battlefield keeps its 1024×768 in the middle, and the status bar moved to
  panels at its sides, so that the top 32 rows of a level can be seen. All menus and texts are laid out anew. The endings
  show the middle of the original's scenes, or fill the sides with stars.
- **Transitions:** a new intro replaces the opening of levels. It takes just as long, with only the music playing, and shows
  the level's name and goals. Space, Enter, Esc or a click skips it. Online games and all other screens start at once.
- **Instructions:** the texts are the original's, with corrected language. The controls and the new modes have texts of their own.
- **Briefings:** the texts are the original's, but not in capitals. A map shows the level with the units that are there at the
  start.
- **Result of a mission:** a new finale replaces the original's lettering, which stayed for 12 s including its transition.
  The last moments run in slow motion, and the result stays until the player presses Space, Enter or a mouse button. Online
  games have neither, because all players share the same battle: their results follow after 7 s.
- **Merits:** the original counts several deaths at the same moment as one. We count each of them.
- **Loudness:** the original plays its sounds as they are. We play the loud ones more quietly, so that they fit the music.
- **Supplies:** the original spends merits only on another try. Here they also buy grenades, troops, armour, a plasma gun, a
  tank and reserve squads before a mission. Who buys nothing plays by the original's rules.
- **SMAC suit:** it takes every kind of hit for its commander.
- **Broken walls:** their dust always disappears. In mission 3 of the original, nothing removes it. The walls of Retake Base
  hold in the campaign, as in the original, but can break in skirmishes.
- **Doors:** a door does not close on a unit. In the original the unit gets stuck.
- **Arrivals:** troops from a zipline, bugs that arrive during a siege and jumping bugs never land inside a wall, where
  nobody could reach them.
- **Endings:** difficulties 1 and 2 show the unused "cheeze end", which asks the player to try a harder level. From 3 on, the
  full ending is shown. The credits name the remake's author too, and leave out the links to websites that are gone and the
  announcement of another game.
- **Craze o' meter:** starts at 50, as the missions' own counter does.
- **Next try:** the briefing is shown again before a mission is repeated. The original starts it at once.
- **Commander and units:** ground bots and Troop Carriers block commanders, as tanks do. In the original commanders walk
  through them. A moving carrier pushes commanders aside. The soldiers of a commander's own team step aside, and small bugs
  slow a commander down to 70 % of the usual speed. Commanders never block each other. If something moves onto a commander,
  the only way is away from it.
- **Riding:** commanders can man an empty cannon and drive a tank of their own team. The order button gets them in and out.
  A driven tank moves at speed 6 instead of 3 and fires a bullet every 0.2 s. It takes 10 hits, and when it is destroyed,
  the commander gets out alive and nothing hurts them for 1 s. A manned cannon fires every 0.15 s, takes 3 damage, and its
  commander dies with it. No orders, grenades, doors or terminals from inside. Bots do not use machines.
- **Commander and walls:** a commander slides along walls. How the original handles this has not been checked, so it is a
  **guess**. So is the way units bounce.
