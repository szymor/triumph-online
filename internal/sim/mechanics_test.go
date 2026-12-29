package sim

import (
	"slices"
	"testing"
)

// cleared is a mission without any units, items or eggs, but with its doors and terminals.
func cleared(t *testing.T, number int) *World {
	w := missionWorld(t, number, Config{})
	for k := range w.units {
		switch Kind(k) {
		case Commander, Door, Terminal, Sign, Alarm, BreakableWall, Glass, Cannon, Chemical, Telepad, Crystal, bugSpawner,
			groundSpawner:
		default:
			for _, e := range w.units[k] {
				e.gone = true
			}
		}
	}
	w.settle()
	return w
}

func (w *World) numbered(t *testing.T, k Kind, number uint8) *Entity {
	t.Helper()
	for _, e := range w.units[k] {
		if e.number == number {
			return e
		}
	}
	t.Fatalf("no object of kind %d with number %d", k, number)
	return nil
}

func (w *World) moveCommander(x, y int) { w.Players[0].commander.place(x, y) }

func (w *World) moveTo(e *Entity) {
	i := w.image(e)
	w.moveCommander(e.px()-i.HotX+i.Mask.W/2, e.py()-i.HotY+i.Mask.H/2)
}

func (w *World) tap() {
	w.run(1, Input{Buttons: Shoot})
	w.run(1, Input{})
}

func TestDoorOpensAndCloses(t *testing.T) {
	w := cleared(t, 3)
	d := w.numbered(t, Door, 1)
	middle := func() (int, int) { return d.px() + 15, d.py() - 10 }
	x, y := middle()
	if !w.solid.At(x, y) {
		t.Fatal("a closed door does not block")
	}
	w.moveCommander(x, y+40)
	w.tap()
	w.run(50, Input{})
	if !d.open || w.solid.At(x, y) {
		t.Fatal("the door did not open")
	}
	w.moveCommander(x, y)
	w.tap()
	w.run(50, Input{})
	if !d.open {
		t.Fatal("the door closed on the commander")
	}
	w.moveCommander(x, y+40)
	w.tap()
	w.run(50, Input{})
	if d.open || !w.solid.At(x, y) {
		t.Error("the door did not close")
	}
}

func TestTerminalUnlocksDoor(t *testing.T) {
	w := cleared(t, 3)
	d, computer := w.numbered(t, Door, 2), w.numbered(t, Terminal, 1)
	w.moveCommander(d.px()+15, d.py()+25)
	w.tap()
	w.run(50, Input{})
	if d.open {
		t.Fatal("a locked door opened")
	}
	w.moveTo(computer)
	w.tap()
	if d.locked || !w.units[Sign][0].is(standing) {
		t.Fatal("the terminal did not unlock the door")
	}
	if w.Goals() != 1 {
		t.Errorf("%d terminals left, want 1", w.Goals())
	}
	w.run(40*TicksPerSecond, Input{})
	if w.Phase != Playing {
		t.Fatal("won without the second terminal")
	}
	computer = w.numbered(t, Terminal, 2)
	w.moveTo(computer)
	w.tap()
	w.run(2, Input{})
	if w.Phase != Won {
		t.Error("not won after the second terminal")
	}
}

func TestSpitBreaksWallsAndDoors(t *testing.T) {
	w := cleared(t, 7)
	d := w.numbered(t, Door, 2)
	for range 5 {
		w.put(Spit, d.px()+15, d.py()+20, 8)
		w.run(20, Input{})
	}
	if !d.gone {
		t.Errorf("the door survived with %d damage", d.damage)
	}
	w = cleared(t, 3)
	b := w.units[BreakableWall][0]
	i := w.image(b)
	x, y := b.px()-i.HotX+i.Mask.W/2, b.py()-i.HotY+i.Mask.H/2
	for range 5 {
		w.put(Bite, x, y, 0)
		w.run(20, Input{})
	}
	if !b.gone || w.solid.At(x, y) {
		t.Errorf("the wall survived with %d damage", b.damage)
	}
}

func TestWallsOfRetakeBase(t *testing.T) {
	for _, mode := range []Mode{Campaign, Extermination, Survival, Versus} {
		w := missionWorld(t, 4, Config{Mode: mode, Players: 2, Teams: [MaxPlayers]int{0, 1}})
		b := w.units[BreakableWall][0]
		b.damage = 5
		w.run(2, Input{})
		if b.gone != (mode != Campaign) {
			t.Errorf("mode %v: a wall with 5 damage is gone: %v", mode, b.gone)
		}
	}
}

func TestDust(t *testing.T) {
	for number, most := range map[int]int{3: 12, 5: 9, 9: 9} {
		w := cleared(t, number)
		directions := map[uint8]bool{}
		for _, b := range slices.Clone(w.units[BreakableWall]) {
			b.damage = 5
			w.Step([]Input{{}})
			ticks, frame := 0, uint8(0)
			for ; w.count(Dust)+len(w.added) > 0; ticks++ {
				for i, d := range w.units[Dust] {
					if d.frame < frame && i == 0 {
						t.Fatalf("mission %d: the dust starts again", number)
					}
					if i == 0 {
						frame = d.frame
						directions[d.Dir] = true
					}
				}
				w.Step([]Input{{}})
			}
			if ticks < most-1 || ticks > most+1 {
				t.Errorf("mission %d: the dust stayed for %d ticks, want about %d", number, ticks, most)
			}
		}
		if number > 4 && len(directions) < 3 {
			t.Errorf("mission %d: the first dust flies only in %d directions", number, len(directions))
		}
	}
}

func TestCannonTakesAGunner(t *testing.T) {
	w := cleared(t, 5)
	c := w.units[Cannon][0]
	f := w.put(Troop, c.px(), c.py(), 0)
	f.Order, f.Player = Follow, 0
	w.run(2, Input{})
	if !c.flag || w.count(Troop) != 0 || w.Score.TroopsLost != 0 {
		t.Fatalf("manned %v, %d troops, %d lost", c.flag, w.count(Troop), w.Score.TroopsLost)
	}
	w.put(Krate, c.px()+120, c.py(), 16).damage = -100
	c.roll2 = 8
	w.run(10, Input{})
	if w.count(PlasmaBall) == 0 {
		t.Error("the cannon never fired")
	}
	for range 3 {
		w.put(Spit, c.px(), c.py(), 0)
		w.run(1, Input{})
	}
	if c.flag {
		t.Error("the gunner survived three hits")
	}
}

func TestSuitTakesThreeHits(t *testing.T) {
	w := cleared(t, 7)
	c := w.Players[0].commander
	w.put(SuitItem, c.px(), c.py(), 0)
	w.run(2, Input{})
	if w.Players[0].suit == nil {
		t.Fatal("the commander did not put on the suit")
	}
	for hit := range 4 {
		if w.Players[0].commander == nil {
			t.Fatalf("the commander died after %d hits", hit)
		}
		w.put(Spit, c.px(), c.py(), 0)
		w.run(2, Input{})
	}
	if w.Players[0].commander != nil || w.Players[0].suit != nil {
		t.Error("the commander survived four hits")
	}
}

func TestJumpingBugLandsOnTroop(t *testing.T) {
	w := cleared(t, 7)
	k := w.put(Krate, 500, 420, 0)
	k.roll2 = 15
	w.run(1, Input{})
	if w.count(Jump) != 1 || w.count(Krate) != 0 {
		t.Fatalf("%d jumps, %d krates", w.count(Jump), w.count(Krate))
	}
	w.run(60, Input{})
	if w.count(Shadow) != 1 {
		t.Fatalf("%d shadows", w.count(Shadow))
	}
	s := w.units[Shadow][0]
	s.roll1 = 0
	w.put(Troop, s.px(), s.py(), 0)
	w.run(1, Input{})
	if w.count(Landing) != 1 {
		t.Fatalf("%d landings", w.count(Landing))
	}
	w.run(60, Input{})
	if w.Bugs() == 0 {
		t.Error("the bug vanished")
	}
	if w.Score.Kills != 0 {
		t.Error("a jump counted as a kill")
	}
}

func TestIndoorSupport(t *testing.T) {
	w := cleared(t, 7)
	c := w.Players[0].commander
	take := func(k Kind) {
		w.put(k, c.px(), c.py(), 0)
		w.run(3, Input{})
	}
	take(GroundReinforcements)
	if w.count(Troop) != 5 || w.count(Carrier) != 0 {
		t.Errorf("%d troops, %d trucks", w.count(Troop), w.count(Carrier))
	}
	take(GroundSupport)
	if w.count(GroundBot) != 1 || w.count(Tank) != 0 {
		t.Errorf("%d bots, %d tanks", w.count(GroundBot), w.count(Tank))
	}
	take(AerialReinforcements)
	w.run(14*TicksPerSecond, Input{})
	if n := w.count(Troop); n < 11 || n > 16 {
		t.Errorf("%d troops after the zipline, want up to 15", n)
	}
	for _, e := range w.units[Troop] {
		if w.onWall(e) {
			t.Error("a troop landed in a wall")
		}
	}
}

func TestChemicalTank(t *testing.T) {
	w := cleared(t, 7)
	c := w.units[Chemical][0]
	k := w.put(Krate, c.px()+20, c.py(), 0)
	k.stop()
	c.damage = 7
	for range 3 * TicksPerSecond {
		k.roll2 = 14
		w.Step([]Input{{}})
	}
	if !k.gone && k.damage == 0 {
		t.Error("the slime did not hurt the bug")
	}
}

func TestSiege(t *testing.T) {
	w := cleared(t, 5)
	w.run(24*TicksPerSecond, Input{})
	if w.count(Krate) != 0 {
		t.Fatal("the bugs came too early")
	}
	w.run(4*TicksPerSecond, Input{})
	if n := w.count(Krate); n < 8 || n > 20 {
		t.Errorf("%d bugs after three seconds, want about 12", n)
	}
	w = cleared(t, 5)
	w.killed[Krate] = 200
	w.run(31*TicksPerSecond, Input{})
	if w.Phase != Won {
		t.Error("not won after 200 kills")
	}
}

func TestCrystal(t *testing.T) {
	w := cleared(t, 9)
	w.killed[Krate], w.killed[Advanced] = 150, 50
	w.run(TicksPerSecond, Input{})
	for _, n := range []uint8{6, 7} {
		w.numbered(t, Terminal, n).flag = true
	}
	c := w.units[Crystal][0]
	top := c.py()
	w.run(2*TicksPerSecond, Input{})
	if w.count(Beam) != 1 || c.py() > top-30 {
		t.Fatalf("%d beams, the crystal rose %d pixels", w.count(Beam), top-c.py())
	}
	w.run(4*TicksPerSecond, Input{})
	if w.Phase != Won {
		t.Error("not won after the crystal was lifted")
	}

	w = cleared(t, 9)
	c = w.units[Crystal][0]
	for range 7 {
		w.put(Spit, c.px(), c.py()-5, 0)
		w.run(10, Input{})
	}
	if w.Phase != Lost {
		t.Errorf("the mission goes on without the crystal (%d damage)", c.damage)
	}
}
