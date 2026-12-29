# Skirmish rules

The original only has the campaign. These rules are new. Everything not listed here works as in the
[campaign](original-rules.md). The code is in `internal/sim/modes.go`.

## All modes

- One to four commanders. Bots can play any of them except the first.
- The missions' own goals do not count: terminals, arriving bugs and the crystal.

## Extermination

- Won when no bug and no egg is left. Lost like a mission.
- Locked doors still need their terminal.
- Hold Base and Crystal Chamber have almost no bugs of their own. They get 6 eggs plus 2 per difficulty step, at random
  places at least 250 pixels from the commanders.

## Survival

- The level's own bugs, eggs and growplants are gone, and all doors start open. Bugs can break every door.
- Each side starts with about 12 troops, or with the level's own if there are more.
- A wave begins 8 s after the last bug has died, or 60 s after the previous wave.
- Wave *n* brings `6 + 2 × difficulty + 4n` Krates and `(n + difficulty − 4) ÷ 2` Advanced Krates.
- **Outdoors** (missions 1–5), each wave walks in from one side of the level that chance decides. No bug jumps.
- **Indoors** (missions 6–9), they drop from above. Krates also jump, at most 10 at once.
- When fewer than 5 troops are left, or none has died for 30 s, bugs that walk track the troops down. This way nobody can
  hide for ever. Troops that get stuck in a wall are put back on open ground.
- Every third wave, Krates need one more hit. The limit for Krates at one time grows by 5 per wave.
- It ends when the army is gone. The result is the number of the wave.

## Army vs Army

- Not on Inside 1st level: its long corridors keep the armies apart, so most matches ran into sudden death.
- No bugs, eggs, growplants or trucks. All doors start open and unlocked.
- Each commander starts with 8 troops at a corner of the level. Chance decides which corner. Teammates get neighbouring ones.
- **Health in hits:** troops 4, commanders 6. A suit takes 3 more. Tanks, ground bots and cannons are as in the campaign.
- A grenade explosion does 2. Friends cannot be hurt, but exploding barrels hurt everybody.
- **Army limit:** the chosen army size for each team, but at most 100 troops on the level in all.
- **Reserves:** two squads of 5 for each commander. Every 10 s, one arrives if the team has fewer than 4 troops.
- A commander comes back 10 s after death while the team has troops or reserves.
- Reinforcements arrive at the base of the commander who picked them up. Aircraft fly from that side to the other.
- A team without commanders, troops, reserves, aircraft and manned cannons is out. The last team wins.
- **Sudden death** after 8 minutes: no reserves, no reinforcement pickups, and nobody comes back.
- After 12 minutes the largest army wins. If two are equally large, it is a draw.
- **Difficulty** is how fast and how precisely bots aim.
