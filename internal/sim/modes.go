package sim

import (
	"cmp"
	"math"
	"slices"
)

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

	wavePause  = 8 * TicksPerSecond
	standstill = 30 * TicksPerSecond // without losses, before bugs track the troops down
	waveTime   = 60 * TicksPerSecond // the next wave does not wait any longer than this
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
	m.firm = false
	if mode == Extermination {
		return
	}
	m.locked, m.unlocker, m.keepOut, m.growplants, m.startsWithTransports = nil, 0, [2]int{}, false, false
	if mode == Survival {
		if m.zipline { // there is a roof
			m.jumpers = 10
		}
		// Nobody can hide behind a door for ever.
		weak := m.doorHealth
		m.doorHealth = map[uint8]int16{}
		for n := range uint8(20) {
			m.doorHealth[n] = cmp.Or(weak[n], 15)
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
			w.escort(Troop, w.spawns[n], 0, 12/len(w.Players)-w.count(Troop)/len(w.Players))
		}
	case Versus:
		for n := range w.Players {
			mates := 0
			for i := range w.Players {
				if w.Players[i].Team == w.Players[n].Team {
					mates++
				}
			}
			w.escort(Troop, w.spawns[n], w.Players[n].Team, min(squad, w.teamCap/mates))
		}
	}
}

// escort places troops, or other units, around a point.
func (w *World) escort(k Kind, at [2]int, team int8, n int) {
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
		w.add(k, x, y).Team = team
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

// entrance picks a random place at a side of the level from which a bug can walk to the commanders. It
// returns the place just outside, and the direction in.
func (w *World) entrance(k Kind, side, distance int) (x, y int, in uint8, ok bool) {
	g := w.survey()
	away := g.distances(w.spawns[0][0], w.spawns[0][1], g.free)
	i := w.defs[k].anims[stopped][0].Images[0]
	size := max(i.Mask.W, i.Mask.H)
	in = uint8(side * 8)
	dx, dy := int(math.Round(cos[in])), -int(math.Round(sin[in]))
	for range 40 {
		// The first place that is completely inside, and from there back to the outside.
		x, y = size+w.rand.IntN(w.level.W-2*size), size+w.rand.IntN(w.level.H-2*size)
		switch {
		case dx > 0:
			x = size
		case dx < 0:
			x = w.level.W - size
		case dy > 0:
			y = size
		default:
			y = w.level.H - size
		}
		if ok = away[g.at(x, y)] > 0; !ok {
			continue
		}
		for _, c := range w.units[Commander] {
			ok = ok && (c.px()-x)*(c.px()-x)+(c.py()-y)*(c.py()-y) >= distance*distance
		}
		for step := 0; ok && step < 2*size; step++ {
			px, py := x-dx*step, y-dy*step
			ok = !w.solid.Overlap(&i.Mask, px-i.HotX, py-i.HotY)
			for _, kind := range [...]Kind{Drum, Canister, Chemical, Tank, GroundBot} {
				for _, o := range w.units[kind] {
					ok = ok && (abs(o.px()-px) > 40 || abs(o.py()-py) > 40)
				}
			}
		}
		if ok {
			return x - 2*size*dx, y - 2*size*dy, in, true
		}
	}
	return 0, 0, 0, false
}

// enter keeps a bug walking straight on until all of it is inside the level.
func (w *World) enter(e *Entity) {
	if e.leaving || e.gone {
		return
	}
	if !w.crossesEdgeAt(e, e.px(), e.py()) {
		e.entering = false
		return
	}
	e.Dir = e.heading
	e.roll2 = 0 // it wants to walk
	if !e.forced {
		e.start()
	}
}

// track leads walking bugs to a troop of Survival when few are left or none has died for a while.
// Otherwise troops in a closed room could hide for ever.
func (w *World) track() {
	if w.Score.TroopsLost != w.lost {
		w.lost, w.lostAt = w.Score.TroopsLost, w.tick
	}
	if n := w.count(Troop); n == 0 || n >= fewTroops && w.tick-w.lostAt < standstill {
		w.trail = nil
		return
	}
	g := w.survey()
	if w.trail == nil || w.tick%(TicksPerSecond/2) == 0 {
		x, y := w.within(w.units[Troop][0])
		w.trail = g.distances(x, y, g.free)
	}
	for _, k := range [...]Kind{Krate, Advanced} {
		for _, e := range w.units[k] {
			if e.entering || e.leaving || e.gone || e.roll2 > 5 || e.px() < 0 || e.py() < 0 || e.px() >= w.level.W || e.py() >= w.level.H {
				continue
			}
			col, row := e.px()/cell, e.py()/cell
			best, least := -1, int32(math.MaxInt32)
			for y := max(0, row-2); y <= min(g.rows-1, row+2); y++ {
				for x := max(0, col-2); x <= min(g.cols-1, col+2); x++ {
					if d := w.trail[y*g.cols+x]; d > 0 && d < least {
						best, least = y*g.cols+x, d
					}
				}
			}
			if best >= 0 {
				e.turn(g.centre(best))
			}
		}
	}
}

// unstick puts troops of Survival that are in a wall or outside the level back where bugs can reach them.
func (w *World) unstick() {
	if w.tick%TicksPerSecond != 0 {
		return
	}
	g := w.survey()
	var away []int32
	for _, t := range w.units[Troop] {
		if t.gone || t.leaving || !w.onWall(t) && g.free[g.at(w.within(t))] {
			continue
		}
		if away == nil {
			away = g.distances(w.spawns[0][0], w.spawns[0][1], g.free)
		}
		best, least := -1, math.MaxInt
		for i, d := range away {
			x, y := g.centre(i)
			if off := (x-t.px())*(x-t.px()) + (y-t.py())*(y-t.py()); d > 0 && off < least {
				best, least = i, off
			}
		}
		if best >= 0 && least > 20*20 { // closer than that, it only brushes a wall
			t.place(g.centre(best))
		}
	}
}

// within returns an entity's position, or the nearest one inside the level.
func (w *World) within(e *Entity) (x, y int) {
	return min(max(e.px(), 0), w.level.W-1), min(max(e.py(), 0), w.level.H-1)
}

// waves sends in the bugs of Survival. They walk in over the edges, or drop from above if there is a roof.
func (w *World) waves() {
	if w.cfg.Mode != Survival || w.Phase != Playing {
		return
	}
	w.unstick()
	w.track()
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
		w.side = w.rand.IntN(4)
		w.say(soundAlarm)
	}
	// The limit grows too. Otherwise an army that can hold it would never lose.
	if !w.every(160) || w.count(Krate)+w.count(Landing) >= w.cfg.Cap+5*(w.Wave-1) {
		return
	}
	if !w.mission.zipline { // there is no roof
		k, left := Krate, &w.toCome
		if w.toCome == 0 {
			k, left = Advanced, &w.bigToCome
		}
		if *left == 0 {
			return
		}
		if x, y, in, ok := w.entrance(k, w.side, 170); ok {
			*left--
			b := w.add(k, x, y)
			b.Dir, b.heading, b.entering = in, in, true
		} else {
			w.side = w.rand.IntN(4) // no way in here
		}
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

// aim turns an entity one step toward an enemy: the closest one of another team, or the newest bug of
// a kind. In the original every soldier picks the same bug, so they concentrate their fire. Of the
// choices tried, the newest one matches recordings of the original best.
func (w *World) aim(e *Entity, bug Kind) {
	if !w.versus {
		if all := w.units[bug]; len(all) > 0 {
			e.turn(all[len(all)-1].px(), all[len(all)-1].py())
		}
		return
	}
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
			if o.gone || o.leaving || !w.foe(s, o) || k == Commander && w.sheltered(o) {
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
	for i := range w.Players {
		if p := &w.Players[i]; p.ride != nil && p.ride.Kind == Cannon && p.Team == team {
			n-- // it needs its commander
		}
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
