package sim

import (
	"fmt"
	"math"
	"testing"
)

// modeWorld starts a skirmish. Teams only matter in Versus.
func modeWorld(t *testing.T, m Mode, number, difficulty int, seed uint64, teams ...int) *World {
	cfg := Config{Mode: m, Players: len(teams), Difficulty: difficulty, Seed: seed}
	copy(cfg.Teams[:], teams)
	return missionWorld(t, number, cfg)
}

func result(w *World, player int) Phase {
	var f Frame
	w.Frame(&f)
	return f.Result(player)
}

func levels(t *testing.T, f func(t *testing.T, number int)) {
	setup(t)
	for n := 1; n <= 9; n++ {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			t.Parallel()
			f(t, n)
		})
	}
}

func TestExterminationCanBeWonEverywhere(t *testing.T) {
	levels(t, func(t *testing.T, n int) {
		// The bots lose the first games on level 7, and they take long.
		first := map[int]uint64{7: 11, 8: 1, 9: 1}[n]
		for try := range uint64(12) {
			seed := first + try
			w := modeWorld(t, Extermination, n, 1, seed, 0, 0, 0)
			if w.Bugs() < 4 {
				t.Fatalf("only %d bugs", w.Bugs())
			}
			playMission(w)
			t.Logf("seed %d: phase %d, %s", seed, w.Phase, w.describe())
			if w.Phase == Won {
				return
			}
		}
		t.Error("never won")
	})
}

func TestSurvivalEndsEverywhere(t *testing.T) {
	levels(t, func(t *testing.T, n int) {
		var last [2]int
		for i, difficulty := range [...]int{1, 5} {
			w := modeWorld(t, Survival, n, difficulty, 0, 0, 0)
			playMission(w)
			t.Logf("difficulty %d: wave %d, %s", difficulty, w.Wave, w.describe())
			if w.Phase != Lost || w.Wave < 1 {
				t.Errorf("phase %d in wave %d", w.Phase, w.Wave)
			}
			last[i] = w.Wave
		}
		if last[0] < last[1] {
			t.Errorf("waves reached: %d on very easy, %d on very hard", last[0], last[1])
		}
	})
}

// TestWavesArrive checks that bugs walk in where the sky is open, and drop and jump only where they should.
func TestWavesArrive(t *testing.T) {
	levels(t, func(t *testing.T, n int) {
		w := modeWorld(t, Survival, n, 5, 1, 0)
		seen, inside := map[uint32]bool{}, 0
		dropped, jumped := false, false
		for range 90 * TicksPerSecond {
			w.Players[0].safe = 10 // the game must not end
			w.Step(nil)
			dropped = dropped || w.count(Landing) > 0
			jumped = jumped || w.count(Jump) > 0
			for _, k := range [...]Kind{Krate, Advanced} {
				for _, e := range w.units[k] {
					if e.entering && w.onWall(e) {
						t.Fatalf("a bug walks in through a wall at %d, %d", e.px(), e.py())
					}
					if e.entering {
						seen[e.ID] = true
					} else if seen[e.ID] {
						delete(seen, e.ID)
						inside++
					}
				}
			}
		}
		t.Logf("wave %d: %d walked in, dropped %v, jumped %v", w.Wave, inside, dropped, jumped)
		if open := n <= 5; open != (inside > 10) || open == dropped {
			t.Errorf("%d bugs walked in, dropped: %v", inside, dropped)
		}
		if jumped != (n >= 6) {
			t.Errorf("jumped: %v", jumped)
		}
	})
}

// TestNobodyHidesForEver puts one troop outside the level, and one into a closed room.
func TestNobodyHidesForEver(t *testing.T) {
	setup(t)
	w := modeWorld(t, Survival, 4, 3, 1, 0)
	for _, k := range [...]Kind{Troop, Tank} {
		for _, e := range w.units[k] {
			e.gone = true
		}
	}
	w.settle()
	stuck, hidden := w.put(Troop, 274, 786, 0), w.put(Troop, 870, 420, 0)
	for _, d := range w.units[Door] {
		if d.number == 6 { // the only way into the room
			d.open = false
			d.restore()
		}
	}
	w.wallUp()
	w.run(TicksPerSecond+1, Input{})
	if w.outside(stuck) || w.onWall(stuck) {
		t.Errorf("a troop is stuck at %d, %d", stuck.px(), stuck.py())
	}
	for i := 0; i < 5*60*TicksPerSecond && !(stuck.gone && hidden.gone); i++ {
		w.Step(nil)
	}
	if !stuck.gone || !hidden.gone {
		t.Errorf("after %d s, the troops live at %d, %d and %d, %d", w.tick/TicksPerSecond,
			stuck.px(), stuck.py(), hidden.px(), hidden.py())
	}
	t.Logf("over after %d s", w.tick/TicksPerSecond)
}

func TestVersusEndsEverywhere(t *testing.T) {
	levels(t, func(t *testing.T, n int) {
		if Bases(n) == 0 {
			t.Skip("not suited")
		}
		for seed, teams := range [][]int{{0, 1}, {0, 1, 2, 3}, {0, 1, 0, 1}, {2, 3, 3}} {
			w := modeWorld(t, Versus, n, 3, uint64(seed), teams...)
			if w.Bugs() != 0 {
				t.Fatalf("%d bugs", w.Bugs())
			}
			for i := range w.Players {
				if got := w.troopsOf(w.Players[i].Team); got < 6 {
					t.Errorf("player %d starts with %d troops", i, got)
				}
				for j := range i {
					a, b := w.spawns[i], w.spawns[j]
					if d := math.Hypot(float64(a[0]-b[0]), float64(a[1]-b[1])); d < 300 {
						t.Errorf("players %d and %d start %.0f pixels apart", i, j, d)
					}
				}
			}
			playMission(w)
			t.Logf("%v: team %d after %d s, %v", teams, w.Winner, w.tick/TicksPerSecond, w.Stats)
			if w.Phase != Won || w.tick > timeLimit {
				t.Errorf("%v: phase %d after %d s", teams, w.Phase, w.tick/TicksPerSecond)
			}
			for i := range w.Players {
				if got := result(w, i) == Won; got != (w.Players[i].Team == w.Winner) {
					t.Errorf("player %d of team %d, winner %d: won is %v", i, w.Players[i].Team, w.Winner, got)
				}
			}
		}
	})
}

// duel returns an empty desert with two commanders of different teams.
func duel(t *testing.T) (*World, *Entity, *Entity) {
	setup(t)
	w := modeWorld(t, Versus, 1, 3, 1, 0, 1)
	for _, k := range [...]Kind{Troop, itemCreator} {
		for _, e := range w.units[k] {
			e.gone = true
		}
	}
	w.settle()
	a, b := w.Players[0].commander, w.Players[1].commander
	a.place(400, 650)
	b.place(500, 650)
	w.Players[0].reserves, w.Players[1].reserves = 0, 0
	return w, a, b
}

func TestShotsOnlyHurtOtherTeams(t *testing.T) {
	w, a, b := duel(t)
	friend := w.add(Troop, 440, 650)
	friend.Team = a.Team
	w.settle()
	for range 4 * TicksPerSecond {
		friend.roll1, friend.roll2 = 0, 29 // stand still
		friend.place(440, 650)
		w.Step([]Input{{Buttons: Shoot, Aim: 1}})
	}
	if !b.leaving && !b.gone {
		t.Errorf("the enemy has %d damage after 4 seconds of fire", b.damage)
	}
	if friend.damage != 0 || friend.gone {
		t.Error("a shot hit a friend")
	}
	if w.Stats[0].Kills != 1 || w.Stats[1].CommandersLost != 1 {
		t.Errorf("stats %+v", w.Stats)
	}
}

func TestGrenadesHurtOtherTeams(t *testing.T) {
	w, a, b := duel(t)
	g := w.from(Grenade, b)
	g.Team = a.Team
	w.settle()
	for range TicksPerSecond {
		w.Step(nil)
	}
	if b.damage == 0 && !b.gone {
		t.Error("the enemy is unhurt")
	}
	if a.damage != 0 {
		t.Error("the thrower's team is hurt")
	}
}

func TestReinforcementsJoinTheirTeam(t *testing.T) {
	for _, k := range [...]Kind{GroundReinforcements, AerialReinforcements, GroundSupport, Blitz} {
		w, _, b := duel(t)
		w.from(k, b)
		w.settle()
		for range 8 * TicksPerSecond {
			w.Step(nil)
		}
		if got := w.countTeam(Troop, 1) + w.countTeam(Tank, 1); got == 0 {
			t.Errorf("%s: nothing arrived", objectNames[k])
		}
		if got := w.countTeam(Troop, 0) + w.countTeam(Tank, 0); got != 0 {
			t.Errorf("%s: %d joined the other team", objectNames[k], got)
		}
	}
}

func TestMatchEndsWithoutAnArmy(t *testing.T) {
	w, a, _ := duel(t)
	w.kill(a)
	w.Step(nil)
	if w.Phase != Won || w.Winner != 1 || result(w, 0) != Lost || result(w, 1) != Won {
		t.Errorf("phase %d, winner %d", w.Phase, w.Winner)
	}
}

func TestTimeLimit(t *testing.T) {
	w, a, _ := duel(t)
	w.from(Troop, a)
	w.settle()
	w.tick = timeLimit - 1
	w.Step(nil)
	if w.Phase != Won || w.Winner != 0 {
		t.Errorf("phase %d, winner %d; want the larger army to win", w.Phase, w.Winner)
	}
	w, _, _ = duel(t)
	w.tick = timeLimit - 1
	w.Step(nil)
	if w.Phase != Won || w.Winner != -1 || result(w, 0) != Lost {
		t.Errorf("phase %d, winner %d; want a draw", w.Phase, w.Winner)
	}
}

func TestSameSeedSameMatch(t *testing.T) {
	setup(t)
	var got [2]string
	for i := range got {
		w := modeWorld(t, Versus, 1, 3, 7, 0, 1, 2)
		playMission(w)
		got[i] = fmt.Sprint(w.tick, w.Winner, w.Stats)
	}
	if got[0] != got[1] {
		t.Errorf("%s and then %s", got[0], got[1])
	}
}
