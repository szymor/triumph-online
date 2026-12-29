package sim

import (
	"fmt"
	"io/fs"
	"math"
	"sync"
	"testing"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/level"
)

var campaign = sync.OnceValues(func() ([]*level.Level, error) {
	names, err := fs.Glob(assets.FS, "levels/*.json")
	if err != nil {
		return nil, err
	}
	var all []*level.Level
	for _, n := range names {
		l, err := testAssets.Load(assets.FS, n)
		if err != nil {
			return nil, err
		}
		all = append(all, l)
	}
	return all, nil
})

func missionWorld(t testing.TB, number int, cfg Config) *World {
	setup(t)
	all, err := campaign()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 9 || all[number-1].Number != number {
		t.Fatalf("%d levels", len(all))
	}
	if cfg.Difficulty == 0 {
		cfg.Difficulty = 3
	}
	if cfg.Cap == 0 {
		cfg.Cap = 50
	}
	return New(testRules, all[number-1], cfg)
}

func (w *World) describe() string {
	return fmt.Sprintf("%ds: %d troops, %d krates, %d advanced, %d eggs, %d shadows, %d terminals left, killed %d+%d, lost %d commanders",
		w.tick/TicksPerSecond, w.count(Troop), w.count(Krate), w.count(Advanced), w.count(Egg), w.count(Shadow), w.Goals(),
		w.killed[Krate], w.killed[Advanced], w.Score.CommandersLost)
}

// playMission lets one bot per player play until the mission is over.
func playMission(w *World) {
	var bots []*Bot
	for n := range w.Players {
		bots = append(bots, NewBot(w, n))
	}
	in := make([]Input, len(bots))
	for w.Phase == Playing && w.tick < 20*60*TicksPerSecond {
		for n, b := range bots {
			in[n] = b.Play()
		}
		w.Step(in)
	}
}

// TestEveryMissionCanBeWon plays on the easiest difficulty until the bots win once. They have no
// tactics, so the last missions need several of them. The first seeds are known to work.
func TestEveryMissionCanBeWon(t *testing.T) {
	setup(t)
	for _, m := range [...]struct{ number, players, seed int }{
		{2, 1, 0}, {3, 1, 0}, {4, 1, 1}, {5, 1, 5}, {6, 3, 0}, {7, 4, 5}, {8, 3, 1}, {9, 4, 129},
	} {
		t.Run(fmt.Sprint(m.number), func(t *testing.T) {
			t.Parallel()
			for try := range 12 {
				w := missionWorld(t, m.number, Config{Seed: uint64(m.seed + try), Difficulty: 1, Players: m.players})
				playMission(w)
				t.Logf("seed %d: phase %d, %s", m.seed+try, w.Phase, w.describe())
				if w.Phase == Won {
					return
				}
			}
			t.Error("never won")
		})
	}
}

// TestIdleMissions compares games without a player to recordings of the original at the normal
// difficulty. The numbers are the troops left after 10, 20, 30, 40 and 50 seconds.
func TestIdleMissions(t *testing.T) {
	setup(t)
	const games = 16
	for number, want := range map[int][5]float64{
		3: {11, 3, 0, 0, 0}, 4: {12, 10, 8, 5, 4}, 6: {8, 8, 5, 4, 2}, 7: {1, 1, 1, 1, 1}, 8: {18, 14, 11, 9, 2},
	} {
		var got [5]float64
		for seed := range uint64(games) {
			w := missionWorld(t, number, Config{Seed: seed})
			for i := range got {
				w.run(10*TicksPerSecond, Input{})
				got[i] += float64(w.Troops()) / games
			}
		}
		t.Logf("mission %d: %.1f, original %.0f", number, got, want)
		for i := range got {
			if math.Abs(got[i]-want[i]) > 5 {
				t.Errorf("mission %d: %.1f troops after %d seconds, want about %.0f", number, got[i], 10*(i+1), want[i])
			}
		}
	}
}
