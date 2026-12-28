# How soldiers and bugs think

These Lua scripts decide what troops, tanks, ground bots, gunners, Krates, Advanced Krates, jumping
Krates and eggs do. They follow the original game's rules, see
[original-rules.md](../../../docs/original-rules.md). The bots that play commanders are not here but in
`internal/sim/bot.go`, because they use the same buttons as a person.

The scripts are built into the game and the server, so build again after a change. In an online game
only the server's scripts matter. A mistake, such as a misspelled name, stops the game with the file
and the line.

| File | Contents |
|---|---|
| `common.lua` | what the others share |
| `soldiers.lua` | `troops`, `vehicles` (tanks and ground bots), `cannons` |
| `bugs.lua` | `krates_think`, `krates_attack`, `krates_jump`, `shadows`, `advanced_think`, `advanced_attack`, `advanced_breed`, `eggs` |

The game calls each of these functions once per tick, 50 times a second, with a list of all the units
that it controls. Movement, hits, damage and death stay in Go.

## Functions

| Function | Meaning |
|---|---|
| `every(ms)` | whether a timer with this interval fires in this tick. It starts with the mission and never stops |
| `during(rule, ms)`, `during(rule, ms, n)` | the same for a timer that pauses. Ask only when all other conditions of the rule hold: the timer runs in these ticks only. All units share the timer of a rule. `n` tells several timers of one rule apart |
| `random(n)` | a whole number from 0 to n - 1 |
| `seconds()` | the time since the start of the mission |
| `once(rule, now)` | passes a condition on only at the moment it becomes true |
| `say(sound)` | plays a sound from `assets/sounds` |
| `count(kind)`, `newest(kind)` | how many units of a kind there are, and the one that came last, or `nil` |
| `commander(n)` | a living commander, or `nil` |
| `just_touched(units, other)` | the units that touch another one since this tick |
| `touched_troops(units)` | two lists: the units that touch a troop since this tick, and all that touch one |
| `each_order(kind, f)` | calls `f(unit, order, player)` for every unit that hears an order now |

`PLAYERS`, `CAP` (most troops, and most bugs) and `JUMPERS` (most Krates in the air) do not change during a game.

Kinds: `Commander`, `Troop`, `Tank`, `GroundBot`, `Krate`, `Advanced`, `Egg`, `Shadow`, `Growplant`,
`Bullet`, `PlasmaBall`, `PlasmaFlash`, `Spit`, `Splat`.

## Units

| Field | Meaning |
|---|---|
| `mood`, `whim` | the unit's two dice. Scripts can change them |
| `order` | `none`, `normal`, `attack`, `follow` or `defend`. Scripts can change it |
| `player` | who a troop follows. Scripts can only write it, and read `leader`, that player's living commander |
| `manned` | whether a cannon has a gunner |
| `biting`, `outside` | whether a bug is biting, and whether a unit is outside the level |

| Method | Meaning |
|---|---|
| `start()`, `stop()` | walk, stand still |
| `turn_to(unit)`, `turn_to(x, y)` | turn one step, 1/32 of a circle |
| `aim(kind)` | turn one step to the newest bug of a kind. When armies fight each other: to the closest enemy |
| `march()` | turn one step to where the mission leads |
| `fire(auto, plasma, flame)` | fire the gun that a soldier carries, with these milliseconds between shots |
| `shoot(kind)`, `spawn(kind)` | create something at the unit's muzzle, or at its place |
| `bite()`, `jump()`, `hatch()` | start an attack, a jump, or hatching |
| `overlaps(unit)`, `touches(kind)`, `near(commander)` | whether they touch, or a commander's circle reaches the unit |
