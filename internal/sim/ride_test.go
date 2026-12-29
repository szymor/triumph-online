package sim

import "testing"

// boarded puts player 1 into a machine that stands in the open.
func boarded(t *testing.T, w *World, k Kind) (c, o *Entity) {
	t.Helper()
	c = w.Players[0].commander
	o = w.put(k, c.px()+60, c.py(), 0)
	o.Team, o.speed = c.Team, 0
	for range 100 {
		if w.inReach(c) != nil {
			break
		}
		o.speed = 0
		w.Step([]Input{{Buttons: Right}})
	}
	w.Step(nil)
	w.Step([]Input{{Buttons: Command}})
	if p := &w.Players[0]; p.ride != o || p.Bubble != NoBubble || int(o.rider) != 1 {
		t.Fatalf("the commander did not get in: %+v", p)
	}
	w.Step([]Input{{Buttons: Command}}) // still held
	if w.Players[0].ride != o {
		t.Fatal("holding the button gets the commander out again")
	}
	w.Step(nil)
	return c, o
}

func TestGettingInAndOut(t *testing.T) {
	for _, k := range []Kind{Cannon, Tank} {
		w := empty(t)
		c, o := boarded(t, w, k)
		var f Frame
		w.Frame(&f)
		if p := f.Players[0]; p.Ride != o.ID || p.Reach != 0 || p.Armour == 0 || f.Find(c.ID) != nil || f.Body(0).ID != o.ID {
			t.Errorf("%s: %+v", objectNames[k], f.Players[0])
		}
		w.Step([]Input{{Buttons: Command | Shoot}}) // a grenade key
		if w.Players[0].ride == nil || w.count(Grenade) > 0 {
			t.Errorf("%s: a grenade key did something", objectNames[k])
		}
		w.Step([]Input{{Buttons: Shoot}})
		w.Step([]Input{{Buttons: Command | Shoot}}) // out while shooting
		w.Step([]Input{{Buttons: Command | Shoot}})
		if w.Players[0].ride != nil || o.rider != 0 || w.count(Grenade)+len(w.added) > 0 && w.Players[0].Grenades != 3 {
			t.Errorf("%s: the commander did not just get out", objectNames[k])
		}
		if w.blockedAt(c.px(), c.py()) || k == Tank && w.meets(c.px(), c.py(), o) {
			t.Errorf("%s: no room for the commander", objectNames[k])
		}
		if w.Step(nil); k == Cannon && (o.flag || w.manned() != 0) {
			t.Error("the cannon still has a gunner")
		}
		w.Frame(&f)
		if f.Players[0].Reach != o.ID || f.Body(0).ID != c.ID {
			t.Errorf("%s: cannot get in again: %+v", objectNames[k], f.Players[0])
		}
	}
}

func TestOrderButtonNextToOtherThings(t *testing.T) {
	for name, change := range map[string]func(w *World, o *Entity){
		"another team's tank": func(w *World, o *Entity) { o.Team = 1 },
		"manned cannon":       func(w *World, o *Entity) { o.flag = true },
		"ground bot":          func(w *World, o *Entity) {},
		"far tank":            func(w *World, o *Entity) { o.x += 40 * one },
	} {
		w := empty(t)
		c := w.Players[0].commander
		k := map[string]Kind{"manned cannon": Cannon, "ground bot": GroundBot}[name]
		if k == 0 {
			k = Tank
		}
		o := w.put(k, c.px()+33, c.py(), 0)
		o.stop()
		change(w, o)
		if w.Step([]Input{{Buttons: Command}}); w.Players[0].ride != nil || w.Players[0].Bubble != Asking {
			t.Errorf("%s: %+v", name, w.Players[0])
		}
	}
}

func TestDriving(t *testing.T) {
	w := empty(t)
	c, o := boarded(t, w, Tank)
	x, y := o.x, o.y
	w.run(50, Input{Buttons: Right, Aim: 9})
	if d := float64(o.x-x) / one; d < 34 || d > 38 || o.y != y || o.Dir != 8 || c.x != o.x || c.y != o.y {
		t.Errorf("drove %.1f pixels, faces %d", d, o.Dir)
	}
	before := len(w.units[Bullet])
	if w.run(50, Input{Buttons: Shoot, Aim: 9}); len(w.units[Bullet]) <= before {
		t.Error("the gun does not shoot")
	}
	// It stays in the level and out of walls, whatever the driver does.
	for i := range 3000 {
		w.run(1, Input{Buttons: Buttons(w.rand.IntN(16)) &^ (map[bool]Buttons{true: Left, false: Right}[i/600%2 == 0])})
		if w.blocked(o, o.px(), o.py()) {
			t.Fatalf("the tank is in a wall at %d,%d", o.px(), o.py())
		}
	}
	w.Step([]Input{{Buttons: Command}})
	w.run(20*TicksPerSecond, Input{})
	if o.saved != 3*256 {
		t.Errorf("the tank goes on with speed %d", o.saved/256)
	}
}

func TestTankProtectsItsDriver(t *testing.T) {
	w := empty(t)
	c, o := boarded(t, w, Tank)
	hit := func() {
		w.put(Spit, c.px(), c.py(), 0).speed = 0
		w.Step(nil)
	}
	for i := range tankArmour - 1 {
		if hit(); int(o.damage) != i+1 || w.Players[0].commander != c || w.Players[0].ride != o {
			t.Fatalf("hit %d: damage %d", i+1, o.damage)
		}
	}
	hit()
	if p := &w.Players[0]; p.commander != c || p.ride != nil || p.safe == 0 || !o.leaving {
		t.Fatalf("after the last hit: %+v", p)
	}
	if hit(); w.Players[0].commander != c {
		t.Error("the commander died at once")
	}
	w.run(3*TicksPerSecond, Input{})
	if hit(); w.Players[0].commander != nil {
		t.Error("the commander is safe for ever")
	}
}

func TestCannonDoesNotProtectItsGunner(t *testing.T) {
	w := empty(t)
	c, o := boarded(t, w, Cannon)
	w.run(20, Input{Buttons: Shoot})
	if w.count(PlasmaBall) == 0 || c.x != o.x {
		t.Error("the cannon does not shoot")
	}
	for range gunArmour {
		if w.Players[0].commander != c {
			t.Fatal("died too early")
		}
		w.put(Spit, c.px(), c.py(), 0).speed = 0
		w.Step(nil)
	}
	if p := &w.Players[0]; p.commander != nil || p.ride != nil || o.flag || o.rider != 0 || w.Score.CommandersLost != 1 {
		t.Errorf("%+v, %d lost", p, w.Score.CommandersLost)
	}
}

func TestMachinesInVersus(t *testing.T) {
	w, a, b := duel(t)
	o := w.put(Tank, a.px(), a.py(), 0)
	o.Team, o.speed = a.Team, 0
	w.getIn(0, o)
	s := w.put(Bullet, o.px(), o.py(), 0)
	s.Team = b.Team
	if w.strikeArmy(s, 1); o.damage != 1 || a.damage != 0 {
		t.Errorf("tank damage %d, commander %d", o.damage, a.damage)
	}
	w.getOut(0)
	n := w.armyOf(a.Team)
	g := w.put(Cannon, a.px(), a.py(), 0)
	w.getIn(0, g)
	if w.armyOf(a.Team) != n || g.Team != a.Team {
		t.Error("a manned cannon would bring back its own gunner")
	}
	if w.getOut(0); g.Team != -1 {
		t.Error("an empty cannon belongs to somebody")
	}
}

// TestPredictorRides compares the prediction with the real machine.
func TestPredictorRides(t *testing.T) {
	for _, k := range []Kind{Tank, Cannon} {
		w := empty(t)
		_, o := boarded(t, w, k)
		w.put(Egg, o.px()+90, o.py(), 0)
		p := NewPredictor(testRules, w.level)
		for i := range 300 {
			var f Frame
			w.Frame(&f)
			p.See(&f, w.Own(0))
			in := Input{Buttons: []Buttons{Right, Right | Down, Up, 0}[i/80], Aim: uint8(i / 40)}
			p.Move(in)
			w.control(0, in)
			x, y, _ := p.Place()
			if x != float64(o.x)/one || y != float64(o.y)/one || p.e.Dir != o.Dir {
				t.Fatalf("%s: tick %d: predicted %.2f,%.2f, but it is at %.2f,%.2f", objectNames[k], i, x, y, float64(o.x)/one, float64(o.y)/one)
			}
		}
	}
}

// TestBotsStayOutside lets bots play where there are many machines.
func TestBotsStayOutside(t *testing.T) {
	for _, m := range []Mode{Campaign, Versus} {
		w := modeWorld(t, m, 5, 3, 1, 0, 1)
		bots := []*Bot{NewBot(w, 0), NewBot(w, 1)}
		for range 120 * TicksPerSecond {
			w.Step([]Input{bots[0].Play(), bots[1].Play()})
			for n := range w.Players {
				if w.Players[n].ride != nil {
					t.Fatalf("mode %d: bot %d got in", m, n)
				}
			}
			if w.Phase != Playing {
				break
			}
		}
	}
	// But they take over from a person who was inside.
	w := empty(t)
	boarded(t, w, Tank)
	b := NewBot(w, 0)
	for range 10 {
		w.Step([]Input{b.Play()})
	}
	if w.Players[0].ride != nil {
		t.Error("the bot stayed inside")
	}
}
