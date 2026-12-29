package sim

import (
	"slices"

	lua "github.com/yuin/gopher-lua"
)

// Latches for rules that only act when their condition becomes true. The
// original has one latch per rule, not per unit: while one bug fulfils the
// condition, no other bug can trigger the rule. This limits how often bugs spit.
const (
	latchBiteAttack = iota
	latchAdvancedAttack
	latchHatched
	latchBeam
	latchItems // one per item, up to 9 more
)

func (w *World) spawnCommander(player int, at [2]int) {
	e := w.add(Commander, at[0], at[1])
	e.Player, e.Team = int8(player), w.Players[player].Team
	e.speed = 0
	if w.cfg.Supplies[StartingGun] > 0 {
		e.Weapon = Plasma
	}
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

// The original's commanders walk through ground bots and carriers.
var commanderBlockers = []Kind{Drum, Canister, Advanced, Tank, Egg, Chemical, GroundBot, Carrier}

// driverBlockers stop a tank with a commander inside. Tanks that drive by themselves have their own list.
var driverBlockers = append([]Kind{Cannon}, commanderBlockers...)

// lead turns and moves a commander, or the machine that the commander is in.
func (w *World) lead(e *Entity, in Input) {
	dir := heading(in.Buttons)
	to := dir
	if in.Aim > 0 && in.Aim <= 32 {
		to = int(in.Aim) - 1
	}
	switch {
	case to < 0:
	case e.Kind == Commander:
		e.Dir = uint8(to)
	default:
		e.turnTo(uint8(to))
	}
	switch e.Kind {
	case Commander:
		w.steer(e, dir, commanderBlockers)
	case Tank:
		w.steer(e, dir, driverBlockers)
	}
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
	p.safe = max(0, p.safe-1)
	if in.Buttons&Command == 0 {
		p.pushed = false
	} else if p.pushed {
		in.Buttons &^= Command
		pressed &^= Command
	}
	if p.ride != nil {
		w.ride(n, in, pressed)
		return
	}
	w.lead(e, in)
	w.part(e)
	if pressed&Command != 0 && in.Buttons&Shoot == 0 && p.Bubble != Asking {
		if o := w.inReach(e); o != nil {
			w.getIn(n, o)
			p.pushed = true
			return
		}
	}
	if pressed&Shoot != 0 {
		w.use(e)
	}

	if in.Buttons&Shoot != 0 {
		if in.Buttons&Command != 0 && p.Grenades > 0 && w.while("throw", 330, n) {
			p.Grenades--
			w.say(soundThrow)
			w.shoot(Grenade, e)
		}
		w.fire(e, n, 250, 250, 180)
		if w.while("suit gun", 330, n) && p.suit != nil {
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

const troopGuns = -1 // all troops share their timers

// fire shoots the gun that a soldier carries, if its timer fires. Each commander has timers of their own.
func (w *World) fire(e *Entity, owner, auto, plasma, flame int) {
	switch {
	case e.Weapon == Auto && w.while("auto gun", auto, owner):
		w.say(soundGun)
		w.shoot(Bullet, e)
	case e.Weapon == Plasma && w.while("plasma gun", plasma, owner):
		w.say(soundPlasma)
		w.shoot(PlasmaFlash, e)
		w.shoot(PlasmaBall, e)
	case e.Weapon == Fire && w.while("flame gun", flame, owner):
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
		if e.leaving || e.is(appearing) || e.rider > 0 {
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
	w.shove(e, e.Dir)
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

// living returns the entities of a kind that still take part in the game.
func (w *World) living(k Kind) []*Entity { return w.pick(k, func(*Entity) bool { return true }) }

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
	w.mind.run("troops", w.living(Troop))
	for _, k := range [...]Kind{Troop, Commander} {
		for _, e := range w.units[k] {
			w.hurtSoldier(e)
		}
	}
}

func (w *World) hurtSoldier(e *Entity) {
	if e.Kind == Commander && w.sheltered(e) {
		return
	}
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
		if e.pause > 0 && w.while("carrier unloads", 1000, 0) && !w.full(e.Team, 1) {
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

	w.mind.run("vehicles", w.unmanned(Tank), lua.LString("Tank"), lua.LString(soundTankGun))
	w.wear(Tank, tankArmour)
	w.mind.run("vehicles", w.living(GroundBot), lua.LString("GroundBot"), lua.LString(soundBot))
	w.wear(GroundBot, 7)
}

// wear applies bites and spit to tanks and ground bots.
func (w *World) wear(kind Kind, health int16) {
	for _, e := range w.units[kind] {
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
			w.wreck(e)
			w.kill(e)
			w.say(soundBigExplosion)
			w.from(BigExplosion, e)
		}
	}
}

func (w *World) eggs() {
	w.mind.run("eggs", w.living(Egg))
	born := w.pick(Egg, func(e *Entity) bool { return e.is(running) && e.frame == 9 })
	if w.once(latchHatched, len(born) > 0) {
		w.say(soundKrateBorn)
		for _, e := range born {
			w.from(Krate, e)
		}
	}
	for _, e := range w.units[Egg] {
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
			if w.while("drum explodes", 100, 0) {
				w.shoot(Explosion, e).Dir = uint8(w.rand.IntN(32))
			}
			if w.while("drum smokes", 140, 0) {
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

// respawnTime is how long a commander stays dead, in milliseconds.
const respawnTime = 10_000

// respawn brings commanders back while they still have an army.
func (w *World) respawn() {
	w.callSquad()
	squads := w.versus && w.every(respawnTime)
	for n := range w.Players {
		p := &w.Players[n]
		// Counted before the squad is called, because it has not joined yet.
		army := w.armyOf(p.Team) + w.Reserves(p.Team)
		if squads {
			w.callReserves(n)
		}
		if p.commander == nil && army > 0 && !w.SuddenDeath() && w.while("respawn", respawnTime, n) {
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
			if !g.gone && !e.gone && !e.leaving && w.overlap(e, g) {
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

// meetsTroops reports whether a bug has just touched a troop, and whether it touches one at all.
func (w *World) meetsTroops(e *Entity) (meets, touches bool) {
	for _, t := range w.units[Troop] {
		if t.leaving {
			continue
		}
		if w.contact(e, t) {
			meets = true
		}
		touches = touches || w.touching[pair{e.ID, t.ID}]
	}
	return meets, touches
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

// stray removes bugs that have left the level.
func (w *World) stray(k Kind) {
	for _, e := range w.units[k] {
		if e.entering {
			w.enter(e)
			continue
		}
		if e.px() < 0 || e.py() < 0 || e.px() > w.level.W || e.py() > w.level.H {
			w.kill(e)
		}
	}
}

func (w *World) krates() {
	awake := func(e *Entity) bool { return e.damage < w.krateHealth }
	w.mind.run("krates_think", w.living(Krate))
	w.stray(Krate)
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
	w.mind.run("krates_attack", w.pick(Krate, awake))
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
	w.mind.run("advanced_think", w.pick(Advanced, awake))
	w.stray(Advanced)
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
	w.mind.run("advanced_attack", w.pick(Advanced, awake))
	w.strike(Advanced, latchAdvancedAttack)

	w.mind.run("advanced_breed", w.pick(Advanced, awake))
	for _, e := range w.units[Advanced] {
		switch {
		case e.is(crouching):
			if w.while("advanced bursts", 150, 0) {
				w.shoot(Splat, e)
			}
			if w.while("advanced releases", 330, 0) {
				w.shoot(Krate, e).Dir = uint8(w.rand.IntN(32))
			}
			if e.finished {
				w.kill(e)
			}
		case !awake(e) && !e.gone && !e.leaving:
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
		if w.while("explosion smokes", 70, 0) {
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
			// The dust of missions 5 to 9 flies, and is gone when it stops.
			if e.finished || k == Dust && e.speed == 0 && e.def.object.Speed > 0 {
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

// BannerTicks is how long the result stays on the screen before the game is over.
const BannerTicks = 7 * TicksPerSecond

// end decides whether the mission is won or lost.
func (w *World) end() {
	if w.versus && w.Phase == Playing {
		w.decide()
		return
	}
	switch {
	case w.Phase != Playing:
		w.Over = w.tick-w.endTick >= BannerTicks
		return
	case w.cfg.Mode != Survival && w.tick > w.mission.earliestWin*TicksPerSecond && w.Bugs() == 0 && w.goalsMet() && w.sieged() &&
		(!w.mission.crystal || w.lifted):
		w.Phase = Won
	case w.count(Commander)+w.army()+w.Reserves(0) == 0, w.mission.crystal && !w.lifted && w.count(Crystal) == 0:
		w.Phase = Lost
	}
	w.endTick = w.tick
}
