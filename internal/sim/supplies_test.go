package sim

import "testing"

func supplied(t *testing.T, number, players int, s Supplies) *World {
	return missionWorld(t, number, Config{Seed: 1, Players: players, Supplies: s})
}

func TestSuppliesAtTheStart(t *testing.T) {
	for number := 1; number <= 9; number++ {
		without := supplied(t, number, 2, Supplies{})
		w := supplied(t, number, 2, Supplies{GrenadePack: 2, ExtraSquad: 2, StartingSuit: 1, StartingGun: 1, ExtraTank: 1, ReserveSquad: 3})
		if got := w.count(Troop) - without.count(Troop); got != 10 {
			t.Errorf("mission %d: %d more troops, want 10", number, got)
		}
		if got := w.count(Tank) + w.count(GroundBot) - without.count(Tank) - without.count(GroundBot); got != 1 {
			t.Errorf("mission %d: %d more vehicles, want 1", number, got)
		}
		for n, p := range w.Players {
			if p.Grenades != 7 || p.suit == nil || p.commander.Weapon != Plasma {
				t.Errorf("mission %d: commander %d has %d grenades, suit %v, weapon %d", number, n, p.Grenades, p.suit != nil, p.commander.Weapon)
			}
		}
		var f Frame
		if w.Frame(&f); f.Teams[0].Reserves != 3 {
			t.Errorf("mission %d: %d squads in the frame", number, f.Teams[0].Reserves)
		}
		// Everybody has to be able to walk, and vehicles have to arrive.
		w.run(8*TicksPerSecond, Input{})
		for _, k := range [...]Kind{Tank, GroundBot} {
			for _, e := range w.units[k] {
				if w.outside(e) {
					t.Errorf("mission %d: a %s is still outside at %d, %d", number, objectNames[k], e.px(), e.py())
				}
			}
		}
	}
}

// TestNothingBought makes sure that a mission without supplies has not changed.
func TestNothingBought(t *testing.T) {
	w := supplied(t, 1, 1, Supplies{})
	if p := w.Players[0]; p.Grenades != 1 || p.suit != nil || p.reserves != 0 || p.commander.Weapon == Plasma {
		t.Errorf("%+v", p)
	}
	// Nor may it use up random numbers, which would change everything that follows.
	next := w.rand.Uint64()
	w = supplied(t, 1, 1, Supplies{})
	before := *w.rand
	w.equip()
	if *w.rand != before || w.rand.Uint64() != next {
		t.Error("the random numbers have changed")
	}
	// Skirmishes have no supplies.
	w = missionWorld(t, 1, Config{Mode: Survival, Supplies: Supplies{GrenadePack: 2, ReserveSquad: 3}})
	if p := w.Players[0]; p.Grenades != 1 || p.reserves != 0 {
		t.Errorf("in a skirmish: %+v", p)
	}
}

func TestReserveSquads(t *testing.T) {
	for _, number := range []int{1, 6, 7, 8} { // a truck brings them outdoors, and they are beamed in indoors
		w := supplied(t, number, 1, Supplies{ReserveSquad: 2})
		w.mission.earliestWin = 1000 // without bugs, nothing disturbs the count
		clear := func() {
			for _, k := range [...]Kind{Krate, Advanced, Egg, Shadow, Growplant} {
				for _, e := range w.units[k] {
					e.gone = true
				}
			}
			w.settle()
		}
		clear()
		w.run(firstSquad+TicksPerSecond, Input{})
		want := 2
		if number == 7 {
			want = 1 // it starts with a single troop
		}
		if w.Players[0].reserves != want {
			t.Errorf("mission %d: %d squads left after the start, want %d", number, w.Players[0].reserves, want)
		}
		for _, k := range [...]Kind{Troop, Carrier, AirSupport, DropTroop} { // the first mission starts with some on their way
			for _, e := range w.units[k] {
				e.gone = true
			}
		}
		w.settle()
		w.Players[0].reserves, w.nextSquad = 2, 0
		called := 0
		for i := 0; i < 25*TicksPerSecond && w.Players[0].reserves > 0; i++ {
			clear()
			for _, k := range [...]Kind{Troop, Carrier} {
				for _, e := range w.units[k] {
					if w.Players[0].reserves == 1 && w.tick > called+4*TicksPerSecond && called > 0 {
						e.gone = true // the first squad is lost at once
					}
				}
			}
			before := w.Players[0].reserves
			w.Step([]Input{{}})
			if w.Players[0].reserves < before {
				if called > 0 && w.tick-called < squadPause {
					t.Errorf("mission %d: the second squad came after %d ticks", number, w.tick-called)
				}
				called = w.tick
			}
		}
		if w.Players[0].reserves != 0 {
			t.Fatalf("mission %d: %d squads never came", number, w.Players[0].reserves)
		}
		for range 10 * TicksPerSecond {
			clear()
			w.Step([]Input{{}})
		}
		if got := w.count(Troop); got < squadSize {
			t.Errorf("mission %d: %d troops after the last squad", number, got)
		}
	}
}

// TestNotLostWithReserves kills everyone. The mission goes on, and the commander comes back.
func TestNotLostWithReserves(t *testing.T) {
	w := supplied(t, 1, 1, Supplies{ReserveSquad: 1, StartingGun: 1})
	w.run(20*TicksPerSecond, Input{})
	w.Players[0].reserves, w.nextSquad = 1, w.tick+TicksPerSecond
	for _, k := range [...]Kind{Troop, Tank, Carrier, AirSupport, DropTroop, Krate, Advanced, Egg, Shadow} {
		for _, e := range w.units[k] {
			e.gone = true
		}
	}
	if c := w.Players[0].commander; c != nil {
		w.kill(c)
	}
	w.mission.earliestWin = 1000
	w.settle()
	w.Step([]Input{{}})
	if w.Phase != Playing {
		t.Fatalf("phase %d with a squad in reserve", w.Phase)
	}
	w.run(12*TicksPerSecond, Input{})
	c := w.Players[0].commander
	if w.Phase != Playing || w.Players[0].reserves != 0 || c == nil {
		t.Fatalf("phase %d, %d squads left, commander %v", w.Phase, w.Players[0].reserves, c != nil)
	}
	if c.Weapon != Plasma {
		t.Error("the commander came back without the plasma gun")
	}
}
