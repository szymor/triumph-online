package sim

import "slices"

// Latches for rules that only act when their condition becomes true. The
// original has one latch per rule, not per unit: while one bug fulfils the
// condition, no other bug can trigger the rule. This limits how often bugs spit.
const (
	latchSpitTroop = iota
	latchBiteTroop
	latchBiteAttack
	latchAdvancedSpitTroop
	latchAdvancedSpitCommander
	latchAdvancedBiteTroop
	latchAdvancedAttack
	latchAdvancedSpawn
	latchHatch
	latchHatched
	latchJump
	latchBeam
	latchItems // one per item, up to 9 more

	latchPerPlayer = iota + 20 // the rest exist once per player
	latchSpitCommander
	latchBiteCommander
	latchAdvancedBite
	latchCount
)

func (w *World) latch(id, player int) int { return id + player*(latchCount-latchPerPlayer) }

func (w *World) spawnCommander(player int, at [2]int) {
	e := w.add(Commander, at[0], at[1])
	e.Player, e.Team = int8(player), w.Players[player].Team
	e.speed = 0
	w.Players[player].commander = e
}

var orderSounds = [...]Sound{Normal: soundOrderNormal, Attack: soundOrderAttack, Follow: soundOrderFollow,
	Defend: soundOrderDefend}

// heading gives the direction for each valid combination of movement buttons.
func heading(b Buttons) int {
	x, y := 0, 0
	if b&Left != 0 {
		x--
	}
	if b&Right != 0 {
		x++
	}
	if b&Up != 0 {
		y--
	}
	if b&Down != 0 {
		y++
	}
	if x == 0 && y == 0 {
		return -1
	}
	return int(direction(float64(x), float64(y)))
}

var commanderBlockers = []Kind{Drum, Canister, Advanced, Tank, Egg, Chemical}

// lead turns and moves a commander.
func (w *World) lead(e *Entity, in Input) {
	dir := heading(in.Buttons)
	if dir >= 0 {
		e.Dir = uint8(dir)
	}
	if in.Aim > 0 && in.Aim <= 32 {
		e.Dir = in.Aim - 1
	}
	w.steer(e, dir, commanderBlockers)
}

// control applies one player's input.
func (w *World) control(n int, in Input) {
	p := &w.Players[n]
	pressed := in.Buttons &^ p.held
	p.held = in.Buttons
	e := p.commander
	if e == nil {
		return
	}
	w.lead(e, in)
	if pressed&Shoot != 0 {
		w.use(e)
	}

	if in.Buttons&Shoot != 0 {
		if in.Buttons&Command != 0 && p.Grenades > 0 && w.every(330) {
			p.Grenades--
			w.say(soundThrow)
			w.shoot(Grenade, e)
		}
		w.fire(e, 250, 250, 180)
		if p.suit != nil && w.every(330) {
			w.shoot(Bullet, p.suit)
			w.say(soundSuitGun)
		}
	}

	if p.Bubble != NoBubble {
		p.age++
	}
	switch {
	case pressed&Command != 0 && p.Bubble == NoBubble && in.Buttons&Shoot == 0:
		p.Bubble, p.age = Asking, 0
	case pressed&Command != 0 && p.Bubble == Asking && p.age >= 5:
		p.Bubble = NoBubble
	case p.Bubble == Asking:
		order := NoOrder
		switch {
		case pressed&Up != 0:
			order = Attack
		case pressed&Left != 0:
			order = Normal
		case pressed&Down != 0:
			order = Defend
		case pressed&Right != 0:
			order = Follow
		}
		if order != NoOrder {
			p.Bubble, p.age = Told+Bubble(order), 0
			w.say(orderSounds[order])
		}
	case p.Bubble > Told && p.age > bubbleTicks:
		p.Bubble = NoBubble
	}
}

// fire shoots the gun that a soldier carries, if its timer fires.
func (w *World) fire(e *Entity, auto, plasma, flame int) {
	switch {
	case e.Weapon == Auto && w.every(auto):
		w.say(soundGun)
		w.shoot(Bullet, e)
	case e.Weapon == Plasma && w.every(plasma):
		w.say(soundPlasma)
		w.shoot(PlasmaFlash, e)
		w.shoot(PlasmaBall, e)
	case e.Weapon == Fire && w.every(flame):
		w.say(soundFlame)
		f := w.shoot(Flame, e)
		f.Dir = turned(f.Dir, w.rand.IntN(2)-w.rand.IntN(2))
	}
}

var (
	troopBlockers    = []Kind{Canister, Drum, Advanced, Carrier, Egg, Chemical}
	krateBlockers    = []Kind{Advanced, Drum, Canister, Tank, GroundBot, Chemical}
	advancedBlockers = []Kind{Drum, Tank, Chemical}
	tankBlockers     = []Kind{Carrier}
	botBlockers      = []Kind{Carrier, Egg}
)

func (w *World) move() {
	for _, e := range w.order {
		if e.leaving || e.is(appearing) {
			continue
		}
		switch e.Kind {
		case Troop:
			w.walk(e, troopBlockers)
		case Krate:
			w.walk(e, krateBlockers)
		case Advanced:
			w.walk(e, advancedBlockers)
		case Tank:
			w.walk(e, tankBlockers)
		case GroundBot:
			w.walk(e, botBlockers)
		case itemCreator, ziplineCreator, Shadow:
			w.walk(e, nil)
		case Grenade:
			if e.ghost = true; w.mission.grenadesBounceAtEdges {
				w.walk(e, nil)
			} else {
				w.advance(e)
			}
		case Bullet, PlasmaBall, PlasmaSpark, Flame, Spit, Explosion, Smoke, AirSupport, Dust:
			w.advance(e)
		case Carrier:
			w.drive(e)
		case groundSpawner, bugSpawner, bugSpawner2:
			e.patrol()
		}
	}
}

func (w *World) drive(e *Entity) {
	before := e.step
	arrived := w.follow(e)
	if !e.flag {
		e.flag = true
		w.say(soundTruckComes)
	}
	if e.step != before && e.def.object.Steps[before].Pause > 0 {
		w.say(soundTruckGoes)
	}
	if arrived {
		w.kill(e)
	}
}

func (w *World) rules() {
	w.troops()
	w.shots()
	w.vehicles()
	w.eggs()
	w.explosives()
	w.respawn()
	w.items()
	w.plants()
	w.krates()
	w.advanced()
	w.structures()
	w.cannons()
	w.suits()
	w.jumpers()
	w.siege()
	w.waves()
	w.crystal()
	w.ziplines()
	w.effects()
}

func (w *World) pick(k Kind, ok func(e *Entity) bool) []*Entity {
	var out []*Entity
	for _, e := range w.units[k] {
		if !e.gone && !e.leaving && ok(e) {
			out = append(out, e)
		}
	}
	return out
}

// ordered calls f for every entity of a kind near a commander who is giving an order.
func (w *World) ordered(k Kind, f func(e *Entity, player int, o Order)) {
	for n := range w.Players {
		p := &w.Players[n]
		if p.Bubble <= Told || p.commander == nil {
			continue
		}
		for _, e := range w.units[k] {
			if e.Team == p.Team && w.near(p.commander, e) {
				f(e, n, Order(p.Bubble-Told))
			}
		}
	}
}

// near reports whether an entity is inside the circle around a commander.
func (w *World) near(commander, e *Entity) bool {
	i := w.image(e)
	left, top := e.px()-i.HotX, e.py()-i.HotY
	cx, cy := commander.px(), commander.py()+1
	dx := cx - min(max(cx, left), left+i.Mask.W)
	dy := cy - min(max(cy, top), top+i.Mask.H)
	return dx*dx+dy*dy <= 40*40
}

func (w *World) troops() {
	all := w.units[Troop]
	if w.every(2000) {
		for _, e := range all {
			e.roll2, e.roll1 = int16(w.rand.IntN(30)), int16(w.rand.IntN(15))
		}
	}
	for _, e := range all {
		switch {
		case e.roll2 >= 0 && e.roll2 < 5 && e.Order != Defend, e.roll2 >= 0 && e.roll2 < 10 && e.Order == Attack:
			e.start()
		case e.roll2 >= 25 && e.Order != Follow:
			e.stop()
		}
		if e.Order == Follow {
			if c := w.Players[e.Player].commander; c != nil && w.overlap(e, c) {
				e.stop()
			} else {
				e.start()
			}
		}
	}
	if w.every(100) {
		where := func(ok func(e *Entity) bool) []*Entity { return w.pick(Troop, ok) }
		w.aim(where(func(e *Entity) bool {
			return e.Order == Attack && (e.roll1 <= 10 || e.roll1 > 12) || e.Order != Attack && e.Order != Follow && e.roll1 <= 5
		}), Krate)
		w.aim(where(func(e *Entity) bool { return e.Order != Follow && (e.roll1 == 11 || e.roll1 == 12) }), Egg)
		for _, e := range all {
			switch {
			case e.Order == Follow:
				if c := w.Players[e.Player].commander; c != nil {
					e.turn(c.px(), c.py())
				}
			case e.Order != Attack && e.roll1 > 12:
				w.march(e)
			}
		}
	}
	w.ordered(Troop, func(e *Entity, player int, o Order) {
		e.Order = o
		switch o {
		case Attack:
			e.start()
			e.roll2 -= 7
		case Follow:
			e.Player = int8(player)
		case Defend:
			e.stop()
		}
	})
	for _, e := range all {
		if e.roll2 > 5 && e.roll2 <= 10 {
			if e.Order == Defend {
				w.fire(e, 200, 250, 200)
			} else {
				w.fire(e, 400, 350, 250)
			}
		}
	}
	for _, k := range [...]Kind{Troop, Commander} {
		for _, e := range w.units[k] {
			w.hurtSoldier(e)
		}
	}
}

func (w *World) hurtSoldier(e *Entity) {
	for _, k := range [...]Kind{Bite, Spit} {
		for _, a := range w.units[k] {
			if a.gone || a.leaving || !w.overlap(a, e) || e.Kind == Commander && w.absorb(e, a) {
				continue
			}
			if k == Bite {
				w.from(Blood, a)
			}
			w.kill(a)
			w.kill(e)
			if e.Kind == Troop {
				w.say(soundTroopDies)
			} else {
				w.say(soundCommanderDies)
			}
			return
		}
	}
}

var targets = [...]Kind{Canister, Drum, Egg, Krate, Advanced, Chemical}

// shots moves on everything that flies and applies its hits.
func (w *World) shots() {
	for _, k := range [...]Kind{Bullet, PlasmaBall, PlasmaSpark, Flame} {
		for _, s := range w.units[k] {
			switch {
			case s.finished && s.anim == walking, s.speed == 0, k != PlasmaSpark && w.onWall(s):
				w.expire(s)
				continue
			case w.outside(s):
				s.gone = true
				continue
			}
			w.hit(s)
		}
	}
	for _, b := range w.units[Bite] {
		if !b.gone {
			w.batter(b)
		}
	}
	for _, s := range w.units[Spit] {
		w.batter(s)
		switch {
		case s.gone, s.leaving:
		case w.outside(s):
			s.gone = true
		case s.finished && s.anim == walking, w.onWall(s):
			w.kill(s)
		default:
			for _, k := range [...]Kind{Shield, Carrier, BigExplosion, Drum, Chemical} {
				for _, o := range w.units[k] {
					if !s.gone && !s.leaving && w.overlap(s, o) {
						if k == Drum || k == Chemical {
							o.damage++
						}
						w.kill(s)
					}
				}
			}
		}
	}
	for _, g := range w.units[Grenade] {
		if w.outside(g) {
			g.gone = true
			if !w.mission.grenadesBounceAtEdges {
				w.say(soundBounce)
			}
			continue
		}
		for _, k := range [...]Kind{Krate, Advanced, Egg} {
			for _, o := range w.units[k] {
				if g.speed > 0 && w.overlap(g, o) {
					g.speed = 0
				}
			}
		}
		for _, k := range armyKinds {
			for _, o := range w.units[k] {
				if g.speed > 0 && w.foe(g, o) && w.overlap(g, o) {
					g.speed = 0
				}
			}
		}
		if g.speed == 0 && !g.is(appearing) {
			w.kill(g)
			w.say(soundExplosion)
			w.burst(g)
		}
	}
	for _, x := range w.units[Explosion] {
		wall := func(b *Entity) bool { return w.overlap(x, b) }
		if x.speed == 0 || x.finished || slices.ContainsFunc(w.units[BreakableWall], wall) {
			w.kill(x)
			continue
		}
		w.strikeArmy(x, 2)
		for _, k := range targets {
			for _, o := range w.units[k] {
				if !w.contact(x, o) {
					continue
				}
				switch k {
				case Canister, Drum, Chemical:
					o.damage += 5
				case Krate:
					w.stun(o, 2)
				default:
					o.damage += 2
				}
			}
		}
	}
}

func (w *World) burst(e *Entity) {
	for range 4 {
		w.from(Explosion, e)
	}
}

// expire ends a shot. A plasma ball leaves a spark behind.
func (w *World) expire(s *Entity) {
	if s.Kind == PlasmaBall {
		w.from(PlasmaSpark, s)
	}
	w.kill(s)
}

func (w *World) hit(s *Entity) {
	if (s.Kind != PlasmaSpark || s.frame > 0) && w.strikeArmy(s, 1) {
		w.expire(s)
		return
	}
	for _, k := range targets {
		if s.Kind == PlasmaSpark && (k == Egg || k >= Krate && k <= Advanced && s.frame == 0) {
			continue
		}
		for _, o := range w.units[k] {
			if o.gone || o.leaving || !w.overlap(s, o) {
				continue
			}
			if k == Krate {
				w.stun(o, 1)
			} else {
				o.damage++
			}
			if k == Egg && s.Kind != Flame {
				w.from(Splat, s)
			}
			w.expire(s)
			return
		}
	}
}

func (w *World) stun(e *Entity, damage int16) {
	e.damage += damage
	e.play(falling)
	e.stop()
}

func (w *World) vehicles() {
	for _, e := range w.units[Carrier] {
		if e.pause > 0 && w.every(1000) && !w.full(e.Team, 1) {
			w.shoot(Troop, e)
		}
	}
	for _, e := range w.units[AirSupport] {
		if w.outside(e) {
			// It starts outside, so only leaving counts.
			if e.flag {
				w.kill(e)
			}
			continue
		}
		if !e.flag {
			e.flag = true
			w.say(soundFlyby)
		}
		wall := w.onWall(e)
		if !wall && (w.every(1000) && !w.full(e.Team, 1) || e.roll1 == 1) {
			w.from(DropTroop, e)
		}
		if e.roll1 = 0; wall {
			e.roll1 = 1
		}
		if w.every(330) {
			w.shoot(Bullet, e)
			w.say(soundGun)
		}
		if w.every(1000) {
			w.say(soundThrow)
			w.from(Grenade, e)
		}
	}
	for _, e := range w.units[DropTroop] {
		if e.finished {
			w.from(Troop, e).Dir = e.Dir
			w.kill(e)
		}
	}

	w.gunners(Tank, 10, soundTankGun)
	w.gunners(GroundBot, 7, soundBot)
}

// gunners controls the tanks and ground bots.
func (w *World) gunners(kind Kind, health int16, gun Sound) {
	all := w.units[kind]
	if w.every(2000) {
		for _, e := range all {
			e.roll2, e.roll1 = int16(w.rand.IntN(30)), int16(w.rand.IntN(15))
		}
	}
	w.ordered(kind, func(e *Entity, _ int, o Order) {
		switch o {
		case Attack:
			e.start()
			e.roll1 = 12
		case Defend:
			e.stop()
			e.roll1 = 7
		}
	})
	if w.every(100) {
		w.aim(w.pick(kind, func(e *Entity) bool { return e.roll1 <= 10 }), Krate)
		w.aim(w.pick(kind, func(e *Entity) bool { return e.roll1 == 11 || e.roll1 == 12 }), Egg)
	}
	for _, e := range all {
		if e.roll2 < 5 {
			e.start()
		} else if e.roll2 >= 25 {
			e.stop()
		}
		if e.roll1 > 12 && w.every(100) {
			w.march(e)
		}
		if e.roll2 > 10 && e.roll2 <= 15 && w.every(200) {
			w.shoot(Bullet, e)
			w.say(gun)
		}
		for _, k := range [...]Kind{Bite, Spit} {
			for _, a := range w.units[k] {
				if !a.gone && !a.leaving && w.overlap(a, e) {
					w.kill(a)
					e.damage++
					if k == Bite {
						w.say(soundTankHit)
					}
				}
			}
		}
		if e.damage >= health {
			w.kill(e)
			w.say(soundBigExplosion)
			w.from(BigExplosion, e)
		}
	}
}

func (w *World) eggs() {
	all := w.units[Egg]
	if w.every(500) {
		for _, e := range all {
			e.roll2 = int16(w.rand.IntN(100))
		}
	}
	hatching := w.pick(Egg, func(e *Entity) bool { return e.roll2 <= 3 && w.tick > TicksPerSecond/2 })
	if w.once(latchHatch, len(hatching) > 0 && w.count(Krate) < w.cfg.Cap) {
		w.say(soundHatch)
		for _, e := range hatching {
			if !e.is(running) {
				e.play(running)
			}
		}
	}
	born := w.pick(Egg, func(e *Entity) bool { return e.is(running) && e.frame == 9 })
	if w.once(latchHatched, len(born) > 0) {
		w.say(soundKrateBorn)
		for _, e := range born {
			w.from(Krate, e)
		}
	}
	for _, e := range all {
		if e.is(running) && e.finished {
			e.restore()
		}
		for _, x := range w.units[BigExplosion] {
			if w.contact(x, e) {
				e.damage += 10
			}
		}
		if e.damage >= 50 {
			w.kill(e)
			w.say(soundEggDies)
		}
	}
}

func (w *World) explosives() {
	for _, e := range w.units[Canister] {
		if e.damage >= 5 {
			w.kill(e)
			w.say(soundExplosion)
			w.burst(e)
		}
	}
	for _, e := range w.units[Drum] {
		switch {
		case e.is(crouching):
			if w.every(100) {
				w.shoot(Explosion, e).Dir = uint8(w.rand.IntN(32))
			}
			if w.every(140) {
				w.shoot(Smoke, e).Dir = uint8(w.rand.IntN(32))
			}
			if e.finished {
				w.kill(e)
				if w.mission.fires {
					w.from(Blaze, e)
				}
			}
		case e.damage >= 10:
			w.say(soundBigExplosion)
			e.play(crouching)
		}
	}
}

// army counts everything that can keep a mission going without a commander.
func (w *World) army() int {
	return w.count(Troop) + w.count(Carrier) + w.count(AirSupport) + w.count(DropTroop) + w.count(ziplineCreator) +
		w.count(ZiplineDrop) + w.manned()
}

// respawn brings commanders back while they still have an army.
func (w *World) respawn() {
	if !w.every(10_000) {
		return
	}
	for n := range w.Players {
		p := &w.Players[n]
		// Counted before the squad is called, because it has not joined yet.
		army := w.armyOf(p.Team) + w.Reserves(p.Team)
		if w.versus {
			w.callReserves(n)
		}
		if p.commander == nil && army > 0 && !w.SuddenDeath() {
			w.spawnCommander(n, w.spawns[n])
			w.add(Shield, w.spawns[n][0], w.spawns[n][1]).Team = p.Team
		}
	}
}

func (w *World) items() {
	for _, c := range w.units[itemCreator] {
		if w.outside(c) {
			c.place(w.mission.home[0], w.mission.home[1])
		}
		if w.every(1000) {
			c.roll1 = int16(w.rand.IntN(w.mission.itemRolls))
			w.itemRoll = c.roll1
		} else if w.tick < TicksPerSecond {
			continue
		}
		room := w.count(Troop) < w.cfg.Cap-5 || w.versus && !w.SuddenDeath()
		for n, r := range [...]struct {
			kind     Kind
			from, to int16
			most     int
			room     bool
		}{
			{GroundReinforcements, 0, 5, 5, room},
			{AerialReinforcements, 6, 8, 4, room},
			{GroundSupport, 9, 9, 1, room},
			{AutoGun, 11, 12, 3, true},
			{PlasmaGun, 13, 14, 3, true},
			{FlameGun, 15, 16, 3, true},
			{Growplant, 22, w.growplantRoll, 3, true},
			{GrenadeItem, 17, 21, 7, true},
		} {
			if r.kind == Growplant && !w.mission.growplants || r.kind == GroundSupport && w.mission.noTanks {
				continue
			}
			if w.once(latchItems+n, c.roll1 >= r.from && c.roll1 <= r.to && w.count(r.kind) <= r.most && r.room) {
				w.from(r.kind, c)
			}
		}
	}

	for _, c := range w.units[Commander] {
		spawner := func(k Kind, dx, dy int) {
			if w.versus && k == AirSupport {
				w.flyby(c, dy)
				return
			}
			x, y := w.arrival(c)
			if w.versus {
				dx, dy = 0, 0
			}
			w.add(k, x+dx, y+dy).Team = c.Team
		}
		for k := GroundReinforcements; k <= GrenadeItem; k++ {
			for _, i := range w.units[k] {
				if i.gone || c.leaving || !w.overlap(c, i) {
					continue
				}
				switch k {
				case GroundReinforcements:
					if w.mission.indoors || w.versus {
						if w.full(c.Team, w.mission.spareTroops+1) {
							continue
						}
						w.beamIn(c)
						break
					}
					spawner(Carrier, 0, 0)
					w.say(soundGroundReinf)
				case AerialReinforcements:
					if w.mission.zipline {
						z := w.add(ziplineCreator, 564, 362)
						z.ghost, z.Team = true, c.Team
						if from := w.units[itemCreator]; w.mission.indoors && len(from) > 0 {
							z.x, z.y = from[0].x, from[0].y
						}
						w.say(soundZiplineComes)
						break
					}
					spawner(AirSupport, 0, 0)
					w.say(soundAerialReinf)
				case GroundSupport:
					if w.mission.indoors {
						spawner(GroundBot, 0, 0)
						w.say(soundTeleport)
					} else {
						spawner(Tank, 35, 0)
					}
					w.say(soundGroundSupport)
				case Blitz:
					spawner(Tank, 35, 0)
					spawner(AirSupport, 30, 0)
					if w.versus {
						w.beamIn(c)
					} else {
						spawner(Carrier, 0, 0)
					}
					spawner(AirSupport, w.mission.aircraftGapX, w.mission.gapY)
					w.say(soundBlitz)
				case GrenadeItem:
					p := &w.Players[c.Player]
					if p.Grenades >= MaxGrenades {
						continue
					}
					p.Grenades++
					w.say(soundPickGrenade)
				default:
					c.Weapon = Auto + Weapon(k-AutoGun)
					w.say(soundPickWeapon)
				}
				w.kill(i)
			}
		}
	}
	for _, t := range w.units[Troop] {
		for k := AutoGun; k <= FlameGun; k++ {
			for _, i := range w.units[k] {
				if !i.gone && !t.leaving && w.overlap(t, i) {
					t.Weapon = Auto + Weapon(k-AutoGun)
					w.say(soundPickWeapon)
					w.kill(i)
				}
			}
		}
	}
}

func (w *World) plants() {
	for _, g := range w.units[Growplant] {
		for _, c := range w.units[Commander] {
			if !g.gone && w.overlap(c, g) {
				w.kill(g)
				w.say(soundCrush)
				w.from(Splat, g)
			}
		}
		for _, k := range [...]Kind{BigExplosion, Explosion} {
			for _, x := range w.units[k] {
				if !g.gone && w.overlap(x, g) {
					w.kill(g)
				}
			}
		}
		for _, e := range w.units[Krate] {
			if !g.gone && !e.gone && w.overlap(e, g) {
				w.from(Evolving, e).Dir = e.Dir
				w.kill(g)
				w.kill(e)
			}
		}
	}
	for _, e := range w.units[Evolving] {
		if e.frame == 0 && e.part <= 5 && e.loops == 0 {
			w.say(soundMutate)
		}
		if e.finished {
			w.from(Advanced, e).Dir = e.Dir
			w.kill(e)
		}
	}
}

// hunt picks what bugs do. Both kinds share it.
func (w *World) hunt(k Kind, awake func(e *Entity) bool) {
	all := w.units[k]
	for _, e := range all {
		if !awake(e) {
			continue
		}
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
		if w.every(330) {
			for n := range w.Players {
				if c := w.Players[n].commander; c != nil && w.near(c, e) {
					e.roll2 = int16(6 + n)
				}
			}
		}
		if n := int(e.roll2) - 6; n >= 0 && n < len(w.Players) && w.every(100) {
			if c := w.Players[n].commander; c != nil {
				e.turn(c.px(), c.py())
			}
		}
		if e.roll2 == 11 && w.count(Troop) == 0 {
			e.roll2 = int16(w.rand.IntN(20))
		}
		if e.px() < 0 || e.py() < 0 || e.px() > w.level.W || e.py() > w.level.H {
			w.kill(e)
		}
	}
	rolled := func(roll int16) []*Entity {
		return w.pick(k, func(e *Entity) bool { return awake(e) && e.roll2 == roll })
	}
	if w.every(100) {
		if w.count(Tank) > 0 {
			turnTo(rolled(10), w.units[Tank])
		} else {
			turnTo(rolled(10), w.units[GroundBot])
		}
	}
	if w.every(50) {
		turnTo(rolled(11), w.units[Troop])
		if k == Krate {
			turnTo(rolled(13), w.units[Growplant])
		}
	}
}

// spit makes the given bugs shoot when one of them starts to want to.
func (w *World) spit(latch int, who []*Entity) {
	if w.once(latch, len(who) > 0) {
		w.say(soundKrateSpits)
		for _, e := range who {
			w.shoot(Spit, e)
		}
	}
}

// bite starts attacks on soldiers that a bug has just touched, and repeats them on troops.
func (w *World) bite(k Kind, latchTroop, latchCommander int, commanderRoll int16, awake func(e *Entity) bool) {
	attack := func(who []*Entity, roll2 int16) {
		if len(who) == 0 {
			return
		}
		w.say(soundKrateBites)
		for _, e := range who {
			e.roll2 = roll2
			e.play(climbing)
		}
	}
	for n := range w.Players {
		c := w.Players[n].commander
		if c == nil {
			continue
		}
		who := w.pick(k, func(e *Entity) bool { return awake(e) && w.contact(e, c) && e.roll1 <= commanderRoll })
		if w.once(w.latch(latchCommander, n), len(who) > 0) {
			attack(who, int16(6+n))
		}
	}
	again := w.every(3000)
	var first, repeat []*Entity
	for _, e := range w.units[k] {
		if e.gone || e.leaving || !awake(e) {
			continue
		}
		fresh, touching := false, false
		for _, t := range w.units[Troop] {
			if t.leaving {
				continue
			}
			if w.contact(e, t) {
				fresh = true
			}
			touching = touching || w.touching[pair{e.ID, t.ID}]
		}
		if fresh && e.roll1 <= 10 {
			first = append(first, e)
		}
		if again && touching && e.roll1 <= 10 {
			repeat = append(repeat, e)
		}
	}
	if w.once(latchTroop, len(first) > 0) {
		attack(first, 12)
	}
	attack(repeat, 12)
}

// strike creates the bite itself, one image into the attack.
func (w *World) strike(k Kind, latch int) {
	who := w.pick(k, func(e *Entity) bool { return e.is(climbing) && e.frame == 1 })
	if w.once(latch, len(who) > 0) {
		for _, e := range who {
			w.shoot(Bite, e)
		}
	}
	for _, e := range w.units[k] {
		if e.is(climbing) && e.finished {
			e.restore()
			e.stop()
		}
	}
}

func (w *World) runOver(e *Entity) {
	for _, c := range w.units[Carrier] {
		if c.speed > 0 && w.overlap(c, e) {
			w.kill(e)
		}
	}
}

func (w *World) krates() {
	awake := func(e *Entity) bool { return e.damage < w.krateHealth }
	w.hunt(Krate, func(*Entity) bool { return true })
	for _, e := range w.units[Krate] {
		for _, s := range w.units[Shield] {
			if w.overlap(s, e) {
				e.damage += 5
			}
		}
		for _, x := range w.units[BigExplosion] {
			if w.overlap(x, e) {
				e.damage = max(e.damage, w.krateHealth)
			}
		}
		w.runOver(e)
		if e.is(falling) && e.finished {
			e.restore()
			e.start()
		}
	}
	w.spit(latchSpitTroop, w.pick(Krate, func(e *Entity) bool {
		return awake(e) && e.roll2 >= 10 && e.roll2 <= 13 && e.roll1 <= 2
	}))
	for n := range w.Players {
		w.spit(w.latch(latchSpitCommander, n), w.pick(Krate, func(e *Entity) bool {
			return awake(e) && int(e.roll2) == 6+n && e.roll1 <= 2
		}))
	}
	w.bite(Krate, latchBiteTroop, latchBiteCommander, 20, awake)
	w.strike(Krate, latchBiteAttack)
	for _, e := range w.units[Krate] {
		if e.is(climbing) {
			e.speed = (30 - int32(e.frame)*10) * 256
		} else if e.speed > 10*256 {
			e.speed = 8 * 256
		}
		if !e.leaving && !e.gone && !awake(e) {
			w.say(soundKrateDies)
			w.Score.Kills++
			w.killed[Krate]++
			w.kill(e)
		}
		if w.mission.crushing && !e.leaving && e.speed == 0 && w.onWall(e) {
			w.kill(e)
		}
	}
}

func (w *World) advanced() {
	awake := func(e *Entity) bool { return e.damage < w.advancedHealth }
	w.hunt(Advanced, awake)
	touchesSoldier := func(e *Entity, kinds ...Kind) bool {
		for _, k := range kinds {
			for _, o := range w.units[k] {
				if !o.leaving && w.overlap(e, o) {
					return true
				}
			}
		}
		return false
	}
	for _, e := range w.units[Advanced] {
		for _, s := range w.units[Shield] {
			if w.overlap(s, e) {
				e.damage += 50
			}
		}
		for _, x := range w.units[BigExplosion] {
			if w.contact(x, e) {
				e.damage += 10
			}
		}
		w.runOver(e)
	}
	w.spit(latchAdvancedSpitTroop, w.pick(Advanced, func(e *Entity) bool {
		return awake(e) && e.roll2 >= 10 && e.roll2 <= 13 && e.roll1 <= 2 && !touchesSoldier(e, Commander, Troop)
	}))
	w.spit(latchAdvancedSpitCommander, w.pick(Advanced, func(e *Entity) bool {
		return awake(e) && e.roll2 >= 6 && int(e.roll2) < 6+len(w.Players) && e.roll1 <= 2 &&
			w.count(Commander) > 0 && !touchesSoldier(e, Commander)
	}))
	w.bite(Advanced, latchAdvancedBiteTroop, latchAdvancedBite, 15, awake)
	w.strike(Advanced, latchAdvancedAttack)

	spawning := w.pick(Advanced, func(e *Entity) bool {
		return awake(e) && e.roll2 >= 15 && !e.is(climbing) && !w.outside(e)
	})
	if w.once(latchAdvancedSpawn, len(spawning) > 0 && w.count(Krate) < w.cfg.Cap) {
		w.say(soundAdvancedSpawns)
		for _, e := range spawning {
			w.from(Krate, e)
			w.from(Splat, e)
		}
	}
	for _, e := range w.units[Advanced] {
		switch {
		case e.is(crouching):
			if w.every(150) {
				w.shoot(Splat, e)
			}
			if w.every(330) {
				w.shoot(Krate, e).Dir = uint8(w.rand.IntN(32))
			}
			if e.finished {
				w.kill(e)
			}
		case !awake(e) && !e.gone:
			w.say(soundAdvancedDies)
			w.Score.Kills++
			w.killed[Advanced]++
			e.stop()
			e.play(crouching)
		}
	}
}

// effects removes finished animations and adds smoke.
func (w *World) effects() {
	for _, x := range w.units[BigExplosion] {
		if w.every(70) {
			w.shoot(Smoke, x).Dir = uint8(w.rand.IntN(32))
		}
	}
	for _, s := range w.units[Smoke] {
		if s.speed == 0 {
			w.kill(s)
		}
	}
	for _, b := range w.units[Bite] {
		for _, s := range w.units[Shield] {
			if w.overlap(s, b) {
				w.kill(b)
			}
		}
	}
	for _, k := range [...]Kind{PlasmaFlash, BigExplosion, Smoke, Splat, Blood, Bite, Shield, DeadGunner, Dust, Blaze, Slime} {
		for _, e := range w.units[k] {
			if e.finished {
				w.kill(e)
			}
		}
	}
	for _, e := range w.order {
		if e.forced && e.finished {
			switch e.anim {
			case appearing:
				if e.restore(); e.Kind == Commander && w.tick > TicksPerSecond {
					w.say(soundCommanderReady)
				}
			case disappearing:
				e.gone = true
			}
		}
	}
}

const bannerTicks = 10 * TicksPerSecond

// end decides whether the mission is won or lost.
func (w *World) end() {
	if w.versus && w.Phase == Playing {
		w.decide()
		return
	}
	switch {
	case w.Phase != Playing:
		w.Over = w.tick-w.endTick >= bannerTicks
		return
	case w.cfg.Mode != Survival && w.tick > w.mission.earliestWin*TicksPerSecond && w.Bugs() == 0 && w.goalsMet() && w.sieged() &&
		(!w.mission.crystal || w.lifted):
		w.Phase = Won
	case w.count(Commander)+w.army() == 0, w.mission.crystal && !w.lifted && w.count(Crystal) == 0:
		w.Phase = Lost
	}
	w.endTick = w.tick
}
