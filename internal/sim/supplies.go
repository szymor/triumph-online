package sim

// This file holds what a team can buy with merits before a mission. The original has nothing like it.

// Supply is a kind of thing that merits buy.
type Supply uint8

const (
	GrenadePack  Supply = iota // for every commander
	ExtraSquad                 // troops that are there from the start
	StartingSuit               // for every commander
	StartingGun                // a plasma gun for every commander, also after they come back
	ExtraTank                  // or a ground bot, where a tank cannot go
	ReserveSquad               // comes when only a few troops are left
	supplyKinds
)

// Supplies counts what a team has of each kind.
type Supplies [supplyKinds]uint8

const (
	packSize   = 3
	squadSize  = 5
	fewTroops  = 5 // with fewer than these, a reserve squad comes
	squadPause = 10 * TicksPerSecond
	firstSquad = 2 * TicksPerSecond
)

// equip hands out the supplies at the start of a mission.
func (w *World) equip() {
	s := &w.cfg.Supplies
	if w.cfg.Mode != Campaign || *s == (Supplies{}) {
		return // without using a random number, so that the mission is the same as ever
	}
	for n := range w.Players {
		p := &w.Players[n]
		p.Grenades = min(p.Grenades+packSize*int(s[GrenadePack]), MaxGrenades)
		if s[StartingSuit] > 0 {
			p.suit = w.from(Suit, p.commander)
			p.suit.Dir = p.commander.Dir
		}
	}
	c := w.Players[0].commander
	home := [2]int{c.px(), c.py()}
	room := w.cfg.Cap - w.count(Troop)
	w.escort(Troop, home, 0, min(squadSize*int(s[ExtraSquad]), room))
	for range s[ExtraTank] {
		if w.mission.indoors || w.mission.noTanks {
			w.escort(GroundBot, home, 0, 1)
		} else {
			x, y := w.arrival(nil)
			w.add(Tank, x+35, y)
		}
	}
	w.Players[0].reserves = int(s[ReserveSquad]) // they belong to all players
	w.nextSquad = firstSquad
}

// callSquad brings in a reserve squad of a campaign when only a few troops are left.
func (w *World) callSquad() {
	p := &w.Players[0]
	if w.cfg.Mode != Campaign || w.Phase != Playing || p.reserves == 0 || w.tick < w.nextSquad ||
		w.count(Troop) >= fewTroops || w.count(Carrier) > 0 {
		return
	}
	p.reserves--
	w.nextSquad = w.tick + squadPause
	x, y := w.arrival(nil)
	if w.mission.indoors {
		w.drop(0, x, y)
		return
	}
	w.add(Carrier, x, y)
	w.say(soundGroundReinf)
}
