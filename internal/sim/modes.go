package sim

import "slices"

// This file holds what the original does not have: the skirmish modes.

// Mode is a set of goals.
type Mode uint8

const (
	Campaign      Mode = iota
	Extermination      // destroy every bug and egg
	Survival           // hold out against waves that grow
	Versus             // destroy the other teams' armies
)

const (
	soldierHealth   = 4 // hits, when armies fight each other
	commanderHealth = 6
	squad           = 8 // troops that each player starts with against other armies
	reserves        = 2 // squads of five that come later, when an army has almost no troops left

	// To make sure that a match between armies ends, nobody comes back and nothing new arrives after a
	// while. Later, the largest army wins.
	suddenDeath = 8 * 60 * TicksPerSecond
	timeLimit   = 12 * 60 * TicksPerSecond

	wavePause = 8 * TicksPerSecond
	waveTime  = 60 * TicksPerSecond // the next wave does not wait any longer than this
)

// Stats counts a team's fights with other teams.
type Stats struct{ Kills, TroopsLost, CommandersLost int }

// Bases returns how many armies fit into a level. Zero means that it does not suit Versus.
func Bases(level int) int { return len(bases[level]) }

// adapt replaces the goals of a mission by those of another mode.
func (m *mission) adapt(mode Mode) {
	if mode == Campaign {
		return
	}
	m.goals, m.alarm, m.siege, m.siegeKrates, m.siegeAdvanced, m.crystal = nil, 0, 0, 0, 0, false
	if mode == Extermination {
		return
	}
	m.locked, m.unlocker, m.keepOut, m.growplants, m.startsWithTransports = nil, 0, [2]int{}, false, false
	if mode == Survival {
		// Nobody can hide behind a door for ever.
		if m.jumpers = 10; m.doorHealth == nil {
			m.doorHealth = map[uint8]int16{}
			for n := range uint8(20) {
				m.doorHealth[n] = 15
			}
		}
	}
}

// left reports whether a mode does without something that is in the level.
func (m Mode) left(k Kind) bool {
	switch k {
	case Krate, Advanced, Egg, Growplant:
		return m == Survival || m == Versus
	case Troop, Tank, GroundBot:
		return m == Versus
	}
	return false
}

// muster adds what a mode needs to a level that was made for a mission.
func (w *World) muster() {
	if w.cfg.Mode == Campaign {
		return
	}
	if w.cfg.Mode != Extermination {
		for _, d := range w.units[Door] {
			d.play(crouching) // troops and bugs cannot open doors
		}
		for _, s := range w.units[Sign] {
			s.play(standing)
		}
	}
	switch w.cfg.Mode {
	case Extermination:
		if w.count(Egg) > 3 || w.count(Krate) > 3 {
			return
		}
		for range 6 + 2*w.cfg.Difficulty {
			if x, y, ok := w.landing(Egg, 250); ok {
				w.add(Egg, x, y)
				w.settle()
			}
		}
	case Survival:
		for n := range w.Players {
			w.escort(n, 12/len(w.Players)-w.count(Troop)/len(w.Players))
		}
	case Versus:
		for n := range w.Players {
			mates := 0
			for i := range w.Players {
				if w.Players[i].Team == w.Players[n].Team {
					mates++
				}
			}
			w.escort(n, min(squad, w.teamCap/mates))
		}
	}
}

// escort places troops around a player's spawn point.
func (w *World) escort(player, n int) {
	at := w.spawns[player]
	g := w.survey()
	away := g.distances(at[0], at[1], g.free)
	var near []int
	for i, d := range away {
		if x, y := g.centre(i); d > 3 && d < 14 && x%24 < cell && y%24 < cell {
			near = append(near, i)
		}
	}
	w.rand.Shuffle(len(near), func(a, b int) { near[a], near[b] = near[b], near[a] })
	for _, i := range near[:max(0, min(n, len(near)))] {
		x, y := g.centre(i)
		w.add(Troop, x, y).Team = w.Players[player].Team
	}
}

// landing picks a random place that commanders can reach and that is not too close to one of them.
func (w *World) landing(k Kind, distance int) (x, y int, ok bool) {
	g := w.survey()
	away := g.distances(w.spawns[0][0], w.spawns[0][1], g.free)
	i := w.defs[k].anims[stopped][0].Images[0]
	for range 60 {
		n := w.rand.IntN(len(away))
		if away[n] == 0 {
			continue
		}
		x, y = g.centre(n)
		if w.solid.Overlap(&i.Mask, x-i.HotX, y-i.HotY) || x-i.HotX < 0 || y-i.HotY < 0 ||
			x-i.HotX+i.Mask.W > w.level.W || y-i.HotY+i.Mask.H > w.level.H {
			continue
		}
		clear := func(px, py int) bool { return (px-x)*(px-x)+(py-y)*(py-y) >= distance*distance }
		ok = clear(w.spawns[0][0], w.spawns[0][1])
		for _, c := range w.units[Commander] {
			ok = ok && clear(c.px(), c.py())
		}
		for _, e := range w.units[Egg] {
			ok = ok && (abs(e.px()-x) > 40 || abs(e.py()-y) > 40)
		}
		if ok {
			return x, y, true
		}
	}
	return 0, 0, false
}

// waves sends in the bugs of Survival. They drop from above, because most levels have no way in.
func (w *World) waves() {
	if w.cfg.Mode != Survival || w.Phase != Playing {
		return
	}
	w.waveAge++
	beaten := w.toCome+w.bigToCome+w.Bugs() == 0
	if beaten {
		w.quiet++ // a rest after the last bug has died
	}
	if beaten && w.quiet > wavePause || w.waveAge > waveTime {
		w.Wave++
		w.waveAge, w.quiet = 0, 0
		w.toCome += 6 + 2*w.cfg.Difficulty + 4*w.Wave
		w.bigToCome += max(0, w.Wave+w.cfg.Difficulty-4) / 2
		w.krateHealth = difficulties[w.cfg.Difficulty-1].krate + int16(w.Wave/3)
		w.say(soundAlarm)
	}
	// The limit grows too. Otherwise an army that can hold it would never lose.
	if !w.every(160) || w.count(Krate)+w.count(Landing) >= w.cfg.Cap+5*(w.Wave-1) {
		return
	}
	switch {
	case w.toCome > 0:
		if x, y, ok := w.landing(Landing, 170); ok {
			w.toCome--
			w.add(Landing, x, y)
		}
	case w.bigToCome > 0:
		if x, y, ok := w.landing(Evolving, 200); ok {
			w.bigToCome--
			w.add(Evolving, x, y)
		}
	}
}

// foe reports whether two things are on different sides. Barrels are on nobody's side.
func (w *World) foe(a, b *Entity) bool {
	return w.versus && a.Team != b.Team && (b.Kind != Cannon || b.flag)
}

var (
	bugKinds  = []Kind{Krate, Advanced, Egg}
	armyKinds = []Kind{Commander, Troop, Tank, GroundBot, Cannon}
)

func (w *World) enemyKinds() []Kind {
	if w.versus {
		return slices.Clip(armyKinds)
	}
	return slices.Clip(bugKinds)
}

// aim turns entities one step toward an enemy: the closest one of another team, or the newest bug of a kind.
func (w *World) aim(who []*Entity, bug Kind) {
	if !w.versus {
		turnTo(who, w.units[bug])
		return
	}
	for _, e := range who {
		var best *Entity
		least := 1 << 30
		for _, k := range armyKinds {
			for _, o := range w.units[k] {
				dx, dy := o.px()-e.px(), o.py()-e.py()
				if d := dx*dx + dy*dy; d < least && w.foe(e, o) && !o.gone {
					best, least = o, d
				}
			}
		}
		if best != nil {
			e.turn(best.px(), best.py())
		}
	}
}

// march turns an entity toward the place where its army should go.
func (w *World) march(e *Entity) {
	to := w.objective
	if w.versus {
		least := 1 << 30
		for n := range w.Players {
			at := w.spawns[n]
			dx, dy := at[0]-e.px(), at[1]-e.py()
			if d := dx*dx + dy*dy; w.Players[n].Team != e.Team && w.alive(w.Players[n].Team) && d < least {
				to, least = at, d
			}
		}
	}
	e.turn(to[0], to[1])
}

// strikeArmy applies a shot or an explosion to other teams and reports whether it hit something.
func (w *World) strikeArmy(s *Entity, damage int16) bool {
	if !w.versus {
		return false
	}
	for _, k := range [...]Kind{Shield, Commander, Troop, Tank, GroundBot, Cannon} {
		for _, o := range w.units[k] {
			if o.gone || o.leaving || !w.foe(s, o) {
				continue
			}
			if s.Kind == Explosion && !w.contact(s, o) || s.Kind != Explosion && !w.overlap(s, o) {
				continue
			}
			w.wound(o, s, damage)
			if s.Kind != Explosion {
				return true
			}
		}
	}
	return false
}

func (w *World) wound(o, s *Entity, damage int16) {
	health := int16(soldierHealth)
	switch o.Kind {
	case Shield:
		return
	case Tank, GroundBot, Cannon:
		o.damage += damage // their own rules do the rest
		w.say(soundTankHit)
		return
	case Commander:
		health = commanderHealth
		if suit := w.Players[o.Player].suit; suit != nil && suit.damage < 3 {
			suit.damage++
			w.say(soundBounce)
			return
		}
	}
	o.damage += damage
	w.from(Blood, o)
	if o.damage < health {
		return
	}
	if s.Team >= 0 {
		w.Stats[s.Team].Kills++
	}
	if o.Kind == Troop {
		w.say(soundTroopDies)
	} else {
		w.say(soundCommanderDies)
	}
	w.kill(o)
}

func (w *World) countTeam(k Kind, team int8) int {
	n := 0
	for _, e := range w.units[k] {
		if e.Team == team {
			n++
		}
	}
	return n
}

// troopsOf counts an army's troops.
func (w *World) troopsOf(team int8) int {
	if !w.versus {
		return w.count(Troop)
	}
	return w.countTeam(Troop, team)
}

// full reports whether an army has no room for this many more troops.
func (w *World) full(team int8, more int) bool { return w.troopsOf(team)+more > w.teamCap }

// armyOf counts everything that brings a team's commanders back.
func (w *World) armyOf(team int8) int {
	if !w.versus {
		return w.army()
	}
	n := 0
	for _, k := range [...]Kind{Troop, AirSupport, DropTroop, ziplineCreator, ZiplineDrop, Cannon} {
		n += w.countTeam(k, team)
	}
	return n
}

func (w *World) alive(team int8) bool {
	return w.armyOf(team)+w.countTeam(Commander, team)+w.Reserves(team) > 0
}

// Reserves returns how many squads a team can still call in.
func (w *World) Reserves(team int8) int {
	n := 0
	for i := range w.Players {
		if w.Players[i].Team == team {
			n += w.Players[i].reserves
		}
	}
	return n
}

// callReserves brings in the next squad of a player whose army has almost no troops left.
func (w *World) callReserves(player int) {
	p := &w.Players[player]
	if w.SuddenDeath() {
		p.reserves = 0
	} else if p.reserves > 0 && w.troopsOf(p.Team) < 4 {
		p.reserves--
		at := w.spawns[player]
		w.drop(p.Team, at[0], at[1])
	}
}

// SuddenDeath reports whether nobody comes back any more.
func (w *World) SuddenDeath() bool { return w.versus && w.tick >= suddenDeath }

// decide ends a match between armies.
func (w *World) decide() {
	var left []int8
	for t := range int8(MaxPlayers) {
		if w.alive(t) {
			left = append(left, t)
		}
	}
	switch {
	case len(left) == 0:
		w.Winner = -1
	case len(left) == 1:
		w.Winner = left[0]
	case w.tick >= timeLimit:
		most := -1
		for _, t := range left {
			switch n := w.armyOf(t) + w.countTeam(Commander, t); {
			case n > most:
				most, w.Winner = n, t
			case n == most:
				w.Winner = -1
			}
		}
	default:
		return
	}
	w.Phase = Won
	w.endTick = w.tick
}

// Result returns how the game went for one player.
func (w *World) Result(player int) Phase {
	if w.versus && w.Phase == Won && w.Players[player].Team != w.Winner {
		return Lost
	}
	return w.Phase
}

// Army returns the number of troops in a player's army.
func (w *World) Army(player int) int { return w.troopsOf(w.Players[player].Team) }

// sides gives every player a spawn point against other armies. Members of a team get neighbouring
// ones. Chance decides who starts where, because the levels were not made to be fair.
func (w *World) sides() {
	at := bases[w.level.Number]
	order := make([]int, len(w.Players))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return int(w.Players[a].Team) - int(w.Players[b].Team) })
	turn := w.rand.IntN(len(at))
	for i, n := range order {
		if len(order) == 2 {
			i *= len(at) / 2
		}
		w.spawns[n] = at[(i+turn)%len(at)]
	}
}

// bases are the spawn points for Versus, clockwise around the level. Inside 1st level is left out: its
// long corridors and doors keep the armies apart, so most matches would run into the time limit.
var bases = map[int][][2]int{
	1: {{44, 180}, {900, 212}, {980, 668}, {44, 724}},
	2: {{60, 76}, {980, 156}, {932, 716}, {44, 692}},
	3: {{100, 60}, {980, 60}, {980, 724}, {44, 724}},
	4: {{44, 60}, {796, 60}, {980, 724}, {420, 684}},
	5: {{44, 60}, {748, 276}, {980, 724}, {252, 628}},
	6: {{124, 84}, {852, 228}, {650, 640}, {76, 716}},
	8: {{44, 68}, {570, 130}, {972, 716}, {76, 716}},
	9: {{44, 60}, {980, 60}, {980, 724}, {44, 724}},
}

// Alive reports whether a player's army is still in the game.
func (w *World) Alive(player int) bool { return !w.versus || w.alive(w.Players[player].Team) }

// Mode returns the mode of the game.
func (w *World) Mode() Mode { return w.cfg.Mode }

// TeamTroops returns the number of troops in a team.
func (w *World) TeamTroops(team int) int { return w.troopsOf(int8(team)) }
