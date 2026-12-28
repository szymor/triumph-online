package sim

// This file holds what the later missions add: doors, terminals, cannons, armour, jumping bugs and the crystal.

// barriers are the kinds that block movement and shots like a wall.
var barriers = [...]Kind{Door, BreakableWall, Glass}

// wallUp marks every closed barrier in the world's own copy of the walls.
func (w *World) wallUp() {
	any := false
	for _, k := range barriers {
		any = any || len(w.units[k]) > 0
	}
	if !any && w.solid == &w.level.Solid {
		return // the level has no barriers, so it can share the walls
	}
	if w.solid == &w.level.Solid {
		c := w.level.Solid.Clone()
		w.solid = &c
	} else {
		w.solid.CopyFrom(&w.level.Solid)
	}
	for _, k := range barriers {
		for _, e := range w.units[k] {
			if !e.open && !e.gone && !e.leaving {
				i := e.def.anims[stopped][0].Images[0]
				w.solid.Stamp(&i.Mask, e.px()-i.HotX, e.py()-i.HotY)
			}
		}
	}
}

// use works the doors and terminals that a commander can reach.
func (w *World) use(c *Entity) {
	for _, d := range w.units[Door] {
		if d.gone || d.locked || !w.near(c, d) {
			continue
		}
		if d.open {
			if !w.doorway(d) {
				d.play(standing)
				w.say(soundDoorCloses)
			}
		} else if !d.is(crouching) {
			d.play(crouching)
			w.say(soundDoorOpens)
		}
	}
	for _, t := range w.units[Terminal] {
		if t.flag || !w.overlap(c, t) {
			continue
		}
		t.flag = true
		w.say(soundTerminal)
		if t.def.anims[standing] != nil {
			t.play(standing)
		}
		if t.number != w.mission.unlocker {
			continue
		}
		w.say(soundUnlock)
		if to := w.mission.unlockedItems; to != [2]int{} {
			for _, i := range w.units[itemCreator] {
				i.place(to[0], to[1])
			}
		}
		for _, d := range w.units[Door] {
			d.locked = false
		}
		for _, s := range w.units[Sign] {
			s.play(standing)
		}
	}
}

// doorway reports whether somebody stands where a door would close.
func (w *World) doorway(d *Entity) bool {
	closed := d.def.anims[stopped][0].Images[0]
	for _, k := range [...]Kind{Commander, Troop, Krate, Advanced, Tank, GroundBot, Carrier} {
		for _, e := range w.units[k] {
			i := w.image(e)
			if closed.Mask.Overlap(&i.Mask, e.px()-i.HotX-d.px()+closed.HotX, e.py()-i.HotY-d.py()+closed.HotY) {
				return true
			}
		}
	}
	return false
}

func (w *World) structures() {
	changed := false
	if to := w.mission.keepOut; to != [2]int{} && len(w.pick(Door, func(d *Entity) bool { return d.locked })) > 0 {
		for _, c := range w.units[itemCreator] {
			if x, y := c.px(), c.py(); x >= 534 && x <= 665 && y >= 548 && y <= 709 {
				c.place(to[0], to[1])
			}
		}
	}
	for _, d := range w.units[Door] {
		moving := d.is(crouching) && !d.open || d.is(standing) && d.open
		if moving && d.frame > 1 {
			d.open = !d.open
			changed = true
		}
		if d.is(standing) && d.finished {
			d.restore()
		}
		if health := w.mission.doorHealth[d.number]; health > 0 && d.damage >= health {
			w.kill(d)
			changed = true
			if health > 5 {
				w.add(BigExplosion, d.px()+30, d.py()-9)
				w.say(soundBigExplosion)
			} else {
				for _, x := range [...]int{15, 18, 15, 17} {
					w.add(Explosion, d.px()+x, d.py())
				}
				w.say(soundExplosion)
			}
		}
	}
	for _, k := range [...]Kind{BreakableWall, Glass} {
		for _, b := range w.units[k] {
			if b.damage < 5 {
				continue
			}
			w.say(soundShatter)
			w.shoot(Dust, b)
			w.add(Dust, b.px()-1, b.py()+31)
			w.add(Dust, b.px(), b.py()+58)
			w.kill(b)
			changed = true
		}
	}
	for _, c := range w.units[Chemical] {
		if c.damage >= 7 && !c.flag {
			c.flag = true
			c.play(crouching)
			w.say(soundShatter)
			w.add(Slime, c.px()+16, c.py())
		}
	}
	if changed {
		w.wallUp()
	}

	for _, k := range [...]Kind{Blaze, Slime} {
		for _, f := range w.units[k] {
			if k == Blaze && w.every(200) {
				w.shoot(Smoke, f).Dir = uint8(w.rand.IntN(32))
			}
			if w.every(400) {
				for _, e := range w.units[Krate] {
					if w.overlap(f, e) {
						w.stun(e, 1)
					}
				}
				for _, e := range w.units[Advanced] {
					if w.overlap(f, e) {
						e.damage++
					}
				}
			}
		}
	}

	for _, a := range w.units[Alarm] {
		if w.mission.alarm > 0 && w.tick == w.mission.alarm*TicksPerSecond {
			a.play(standing)
		}
		if a.is(standing) {
			if w.every(1000) {
				w.say(soundAlarm)
			}
			if a.finished {
				a.restore()
			}
		}
	}
}

// batter lets spit and bites damage what stands in their way. Bites live for a few ticks and hit once.
func (w *World) batter(a *Entity) {
	for _, k := range barriers {
		for _, b := range w.units[k] {
			if b.gone || b.leaving || b.open || !w.contact(a, b) {
				continue
			}
			b.damage++
			switch {
			case a.Kind == Spit:
				if k == Door {
					w.say(soundBounce)
				}
				w.kill(a)
				return
			case k == Door:
				w.say(soundMetal)
			case k == BreakableWall:
				w.say(soundMetal)
				w.from(Smoke, a)
				w.kill(a)
				return
			}
		}
	}
	for _, c := range w.units[Crystal] {
		if !c.gone && w.contact(a, c) {
			c.damage++
			c.play(bouncing)
			w.say(soundCrystal)
		}
	}
}

func (w *World) manned() int {
	n := 0
	for _, c := range w.units[Cannon] {
		if c.flag {
			n++
		}
	}
	return n
}

func (w *World) cannons() {
	for _, c := range w.units[Cannon] {
		if w.every(2000) {
			c.roll2, c.roll1 = int16(w.rand.IntN(30)), int16(w.rand.IntN(15))
		}
		if !c.flag {
			for _, t := range w.units[Troop] {
				if t.Order == Follow && !t.gone && !t.leaving && w.overlap(t, c) {
					t.gone = true // the troop becomes the gunner, so this is no loss
					c.flag, c.damage, c.Team = true, 0, t.Team
					c.play(standing)
					w.say(soundDoorOpens)
					break
				}
			}
			continue
		}
		if c.roll1 <= 10 && w.every(100) {
			w.aim([]*Entity{c}, Krate)
		}
		if c.roll2 > 5 && c.roll2 <= 10 && w.every(150) {
			w.shoot(PlasmaFlash, c)
			w.shoot(PlasmaBall, c)
			w.say(soundCannon)
		}
		for _, k := range [...]Kind{Bite, Spit} {
			for _, a := range w.units[k] {
				if a.gone || a.leaving || !w.overlap(a, c) {
					continue
				}
				if c.damage++; k == Bite {
					c.damage++
					w.from(Blood, a)
				}
				w.kill(a)
			}
		}
		if c.damage >= 3 {
			c.flag, c.damage = false, 0
			c.play(crouching)
			w.from(DeadGunner, c).Dir = c.Dir
			w.say(soundTroopDies)
			if w.versus {
				c.Team = -1
			}
		}
	}
}

// suits keeps armour on its commander. A suit is worn out after three hits.
func (w *World) suits() {
	for n := range w.Players {
		p := &w.Players[n]
		s, c := p.suit, p.commander
		if s == nil {
			continue
		}
		if c == nil {
			if s.damage < 3 {
				w.from(SuitItem, s)
				w.say(soundBigExplosion)
			}
			s.gone, p.suit = true, nil
			continue
		}
		s.x, s.y, s.prevX, s.prevY, s.Dir = c.x, c.y, c.prevX, c.prevY, c.Dir
		if s.damage >= 3 {
			for _, o := range [...][2]int{{-7, -8}, {8, -5}, {-4, 5}, {7, 6}} {
				w.add(Smoke, s.px()+o[0], s.py()+o[1])
			}
			s.gone, p.suit = true, nil
		}
	}
	for _, c := range w.units[Commander] {
		p := &w.Players[c.Player]
		for _, i := range w.units[SuitItem] {
			if p.suit == nil && !c.leaving && !i.gone && w.overlap(c, i) {
				p.suit = w.from(Suit, c)
				p.suit.Dir = c.Dir
				i.gone = true
				w.say(soundSuit)
			}
		}
	}
}

// absorb lets armour take a hit for its commander.
func (w *World) absorb(c, attack *Entity) bool {
	s := w.Players[c.Player].suit
	if s == nil || s.damage >= 3 {
		return false
	}
	s.damage++
	w.kill(attack)
	w.say(soundBounce)
	return true
}

// jumpers lets Krates take off, hunt as a shadow and land on soldiers.
func (w *World) jumpers() {
	if w.mission.jumpers == 0 {
		return
	}
	ready := w.pick(Krate, func(e *Entity) bool { return e.roll2 == 15 && e.damage < w.krateHealth })
	if w.once(latchJump, len(ready) > 0 && w.count(Shadow) < w.mission.jumpers) {
		w.say(soundJump)
		for _, e := range ready {
			w.from(Jump, e).Dir = e.Dir
			e.gone = true
		}
	}
	for _, e := range w.units[Jump] {
		if e.finished {
			w.from(Shadow, e).ghost = true
			e.gone = true
		}
	}
	for _, e := range w.units[Shadow] {
		if w.every(2000) {
			e.roll2 = int16(w.rand.IntN(20))
		}
		if w.every(100) {
			e.roll1 = int16(w.rand.IntN(30))
		}
		if e.roll2 <= 5 {
			e.start()
		} else if e.roll2 >= 15 {
			e.stop()
		}
		if n := int(e.roll2) - 6; n >= 0 && n < len(w.Players) && w.every(100) {
			if c := w.Players[n].commander; c != nil {
				e.turn(c.px(), c.py())
			}
		}
		if e.roll2 == 11 {
			if w.count(Troop) == 0 {
				e.roll2 = int16(w.rand.IntN(20))
			} else if w.every(50) {
				turnTo([]*Entity{e}, w.units[Troop])
			}
		}
		if w.outside(e) {
			e.turn(512, 270)
			e.start()
		}
		if w.onWall(e) {
			continue // a bug that landed here could never be reached
		}
		for _, k := range [...]Kind{Commander, Troop} {
			most := int16(10)
			if k == Troop {
				most = 20
			}
			for _, s := range w.units[k] {
				if !e.gone && !s.leaving && w.contact(e, s) && e.roll1 <= most {
					w.from(Landing, e)
					e.gone = true
					w.say(soundKrateBites)
				}
			}
		}
	}
	for _, e := range w.units[Landing] {
		if e.finished {
			w.from(Krate, e)
			e.gone = true
		}
	}
}

// siege sends in the bug army of Hold Base and Crystal Chamber.
func (w *World) siege() {
	m := &w.mission
	if m.siege == 0 || w.tick <= m.siege*TicksPerSecond {
		return
	}
	bugs := w.count(Krate)
	if m.crystal {
		bugs += w.count(Advanced)
	}
	arrive := func(k Kind) {
		from := w.units[bugSpawner]
		if other := w.units[bugSpawner2]; len(other) > 0 && w.itemRoll > 75 {
			from = other
		}
		for _, s := range from {
			if b := w.from(k, s); w.onWall(b) || w.outside(b) {
				b.gone = true
			}
		}
	}
	if w.killed[Krate] < m.siegeKrates {
		if bugs < w.cfg.Cap && w.every(250) {
			arrive(Krate)
		}
	} else if w.killed[Advanced] < m.siegeAdvanced && bugs < w.cfg.Cap && w.every(500) {
		arrive(Advanced)
	}
}

// sieged reports whether the whole bug army has been beaten.
func (w *World) sieged() bool {
	return w.killed[Krate] >= w.mission.siegeKrates && w.killed[Advanced] >= w.mission.siegeAdvanced
}

const beamKills = 40 // Advanced Krates that must die before the ship can lift the crystal

func (w *World) crystal() {
	if w.lifted {
		return
	}
	ready := w.mission.crystal && w.killed[Krate] >= w.mission.siegeKrates && w.killed[Advanced] >= beamKills && w.goalsMet()
	if w.once(latchBeam, ready) {
		w.say(soundEnergy)
		w.add(Beam, 510, 241)
	}
	for _, c := range w.units[Crystal] {
		if c.is(bouncing) && c.finished {
			c.restore()
		}
		for _, b := range w.units[Beam] {
			if w.every(400) {
				w.say(soundBeam)
			}
			if w.every(50) && w.overlap(b, c) {
				c.y -= one
			}
			if b.finished {
				b.gone, c.gone, w.lifted = true, true, true
			}
		}
		if c.damage >= 7 && !c.gone {
			w.say(soundBigExplosion)
			w.from(BigExplosion, c)
			w.kill(c)
		}
	}
}

func (w *World) goalsMet() bool { return w.Goals() == 0 }

// Goals returns how many terminals still have to be used.
func (w *World) Goals() int {
	left := 0
	for _, g := range w.mission.goals {
		for _, t := range w.units[Terminal] {
			if t.number == g && !t.flag {
				left++
			}
		}
	}
	return left
}

// ziplines lands troops from the roof.
func (w *World) ziplines() {
	for _, z := range w.units[ziplineCreator] {
		if w.outside(z) {
			z.place(655, 348)
		}
		if w.every(1000) {
			z.roll1++
			z.flag = true
		}
		// The drop waits for a place where the troop does not land in a wall.
		i := w.image(z)
		x, y := z.px()-i.HotX+i.ActionX, z.py()-i.HotY+i.ActionY
		d := w.defs[ZiplineDrop].anims[stopped][0].Images[0]
		if z.flag && !w.full(z.Team, 1) && !w.blockedAt(x-d.HotX+d.ActionX, y-d.HotY+d.ActionY) {
			z.flag = false
			w.add(ZiplineDrop, x, y).Team = z.Team
			w.say(soundZipline)
		}
		if z.roll1 >= 10 {
			w.kill(z)
		}
	}
	for _, d := range w.units[ZiplineDrop] {
		if d.frame == 5 && !d.flag {
			d.flag = true
			w.say(soundLanding)
			w.shoot(Grenade, d).Dir = uint8(w.rand.IntN(32))
		}
		if d.finished {
			w.shoot(Troop, d).Dir = uint8(w.rand.IntN(32))
			w.kill(d)
		}
	}
}

// beamIn lands five troops on a telepad, or at the base of the commander's army.
func (w *World) beamIn(c *Entity) {
	x, y := w.arrival(c)
	w.drop(c.Team, x, y)
}

func (w *World) drop(team int8, x, y int) {
	w.add(Shield, x, y).Team = team
	for range 5 {
		w.add(Troop, x, y).Team = team
	}
	w.say(soundTeleport)
	w.say(soundGroundReinf)
}

// flyby sends an aircraft over a commander's base and on toward the other side.
func (w *World) flyby(c *Entity, dy int) {
	at := w.spawns[c.Player]
	a := w.add(AirSupport, -10, at[1]+dy)
	if a.Team = c.Team; at[0] > w.level.W/2 {
		a.place(w.level.W+10, at[1]+dy)
		a.Dir = 16
	}
}

// arrival is where a commander's reinforcements appear: on a telepad indoors, at the level's edge
// outdoors, and at the commander's base when armies fight each other.
func (w *World) arrival(c *Entity) (x, y int) {
	if w.versus {
		return w.spawns[c.Player][0], w.spawns[c.Player][1]
	}
	if pads := w.units[Telepad]; w.mission.indoors && len(pads) > 0 {
		p := pads[w.rand.IntN(len(pads))]
		return p.px() + 16, p.py() + 16
	}
	for _, s := range w.units[groundSpawner] {
		return s.px(), s.py()
	}
	return 0, 0
}
