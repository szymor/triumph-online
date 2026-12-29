package sim

import "math"

// Commanders can man an empty cannon and drive a tank of their own team. The original has nothing like
// it. While they are inside, the commander stays in the game as an entity at the machine's place, so
// that bugs and the rules still find them, but only the machine is seen, moves and takes damage.

const (
	reach      = 4 // pixels between a commander and a machine to get into
	parking    = 16
	safeTicks  = TicksPerSecond // after a tank was destroyed
	tankArmour = 10
	gunArmour  = 3
)

// rideable reports whether a commander can be inside of a kind.
func rideable(k Kind) bool { return k == Tank || k == Cannon }

// Led reports whether a player can move this kind.
func (k Kind) Led() bool { return k == Commander || rideable(k) }

// body returns what a player moves: the machine or the commander, or nil.
func (p *Player) body() *Entity {
	if p.ride != nil {
		return p.ride
	}
	return p.commander
}

// sheltered reports whether nothing can hurt a commander at the moment.
func (w *World) sheltered(c *Entity) bool {
	p := &w.Players[c.Player]
	return p.ride != nil || p.safe > 0
}

// inside reports whether an entity cannot be seen because it is in a machine.
func (w *World) inside(e *Entity) bool {
	switch e.Kind {
	case Commander:
		return !e.leaving && w.Players[e.Player].ride != nil
	case Suit:
		for i := range w.Players {
			if p := &w.Players[i]; p.suit == e {
				return p.ride != nil
			}
		}
	}
	return false
}

// unmanned returns the machines of a kind that act by themselves.
func (w *World) unmanned(k Kind) []*Entity {
	return w.pick(k, func(e *Entity) bool { return e.rider == 0 })
}

// inReach returns the machine that a commander touches and can get into, or nil.
func (w *World) inReach(c *Entity) *Entity {
	if c.leaving || c.is(appearing) {
		return nil
	}
	touches := func(o *Entity) bool {
		if abs(o.px()-c.px()) > 70 || abs(o.py()-c.py()) > 70 {
			return false
		}
		for d := 0; d < 32; d += 4 {
			if w.meets(c.px()+int(math.Round(cos[d]*reach)), c.py()-int(math.Round(sin[d]*reach)), o) {
				return true
			}
		}
		return w.meets(c.px(), c.py(), o)
	}
	for _, o := range w.units[Cannon] {
		if !o.flag && !o.gone && !o.leaving && touches(o) {
			return o
		}
	}
	for _, o := range w.units[Tank] {
		if o.rider == 0 && o.Team == c.Team && !o.gone && !o.leaving && !o.is(appearing) && touches(o) {
			if _, _, ok := w.parkingSpace(o); ok {
				return o
			}
		}
	}
	return nil
}

// parkingSpace returns the closest place where a tank can turn freely. By themselves, tanks get closer
// to walls than a driver could.
func (w *World) parkingSpace(t *Entity) (x, y int, ok bool) {
	for r := 0; r <= parking; r += 2 {
		for d := 0; d < 32; d += 2 {
			x, y = t.px()+int(cos[d]*float64(r)), t.py()-int(sin[d]*float64(r))
			if !w.blocked(t, x, y) {
				return x, y, true
			}
		}
	}
	return 0, 0, false
}

func (w *World) getIn(n int, o *Entity) {
	p := &w.Players[n]
	c := p.commander
	p.ride, p.Bubble, p.door = o, NoBubble, [2]int32{c.x, c.y}
	o.rider = int8(n + 1)
	if o.Kind == Cannon {
		o.flag, o.Team = true, c.Team
		o.play(standing)
	} else {
		o.start()
		o.saved, o.speed = o.speed, 0 // for when it drives by itself again
		if x, y, ok := w.parkingSpace(o); ok && (x != o.px() || y != o.py()) {
			o.x, o.y = int32(x)*one, int32(y)*one
		}
	}
	c.place(o.px(), o.py())
	w.say(soundDoorOpens)
}

// getOut puts a commander next to their machine.
func (w *World) getOut(n int) {
	p := &w.Players[n]
	o, c := p.ride, p.commander
	w.abandon(p)
	c.Dir, c.speed = o.Dir, 0
	if o.Kind == Cannon {
		c.x, c.y = p.door[0], p.door[1] // cannons do not move
	} else {
		x, y := w.exit(o)
		c.x, c.y = int32(x)*one, int32(y)*one
	}
	c.prevX, c.prevY = c.x, c.y
	w.say(soundDoorCloses)
}

// abandon leaves a machine without anybody inside.
func (w *World) abandon(p *Player) {
	o := p.ride
	p.ride, o.rider = nil, 0
	if o.Kind != Cannon {
		o.speed = 0
		return
	}
	o.flag = false
	o.play(crouching)
	if w.versus {
		o.Team = -1
	}
}

// exit returns a free place next to a tank, best of all behind it. No wall is between them.
func (w *World) exit(t *Entity) (x, y int) {
	free := func(x, y int) bool {
		for _, k := range commanderBlockers {
			for _, o := range w.units[k] {
				if blocks(o) && w.meets(x, y, o) {
					return false
				}
			}
		}
		return true
	}
	for turn := 0; turn <= 16; turn += 2 {
		for _, d := range [...]uint8{turned(t.Dir, 16+turn), turned(t.Dir, 16-turn)} {
			for r := 4; r <= 56; r += 4 {
				x, y = t.px()+int(cos[d]*float64(r)), t.py()-int(sin[d]*float64(r))
				if w.blockedAt(x, y) {
					break
				}
				if free(x, y) {
					return x, y
				}
			}
		}
	}
	return t.px(), t.py() // from where the commander can walk away
}

// ride applies the input of a player whose commander is in a machine.
func (w *World) ride(n int, in Input, pressed Buttons) {
	p := &w.Players[n]
	o, c := p.ride, p.commander
	w.lead(o, in)
	c.x, c.y, c.Dir = o.x, o.y, o.Dir
	if o.Kind == Tank {
		w.part(o)
		w.shove(o, o.heading)
	}
	// Both buttons at once are a grenade, which cannot be thrown from inside.
	if pressed&Command != 0 && pressed&Shoot == 0 {
		w.getOut(n)
		p.pushed = true
	} else if in.Buttons&Shoot != 0 {
		w.operate(n)
	}
}

// operate lets a commander fire the gun of their machine.
func (w *World) operate(n int) {
	switch o := w.Players[n].ride; {
	case o.Kind == Tank && w.while("driver shoots", 200, n):
		w.shoot(Bullet, o)
		w.say(soundTankGun)
	case o.Kind == Cannon && w.while("gunner shoots", 150, n):
		w.shoot(PlasmaFlash, o)
		w.shoot(PlasmaBall, o)
		w.say(soundCannon)
	}
}

// wreck deals with the commander in a machine that is being destroyed: a tank protects them, a cannon
// does not. It reports whether there was one.
func (w *World) wreck(o *Entity) bool {
	if o.rider == 0 {
		return false
	}
	n := int(o.rider - 1)
	c := w.Players[n].commander
	if o.Kind == Tank {
		w.getOut(n)
		w.Players[n].safe = safeTicks
		w.from(Shield, c)
	} else {
		w.kill(c)
		w.say(soundCommanderDies)
	}
	return true
}

// armour returns how much more a machine can take.
func armour(o *Entity) uint8 {
	most := int16(tankArmour)
	if o.Kind == Cannon {
		most = gunArmour
	}
	return uint8(max(0, most-o.damage))
}
