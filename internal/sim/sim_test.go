package sim

import (
	"math"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/level"
)

var (
	testAssets *level.Assets
	testRules  *Rules
	testLevel  *level.Level
)

func setup(t testing.TB) {
	t.Helper()
	if testAssets != nil {
		return
	}
	a, err := level.LoadAssets(assets.FS)
	if err != nil {
		t.Fatal(err)
	}
	if testLevel, err = a.Load(assets.FS, "levels/1-desert-canyon.json"); err != nil {
		t.Fatal(err)
	}
	testAssets, testRules = a, NewRules(a)
}

func canyon(t testing.TB, cfg Config) *World {
	setup(t)
	if cfg.Difficulty == 0 {
		cfg.Difficulty = 3
	}
	if cfg.Cap == 0 {
		cfg.Cap = 50
	}
	return New(testRules, testLevel, cfg)
}

// empty is the canyon with nothing but the commander, for testing one thing at a time.
func empty(t testing.TB) *World {
	w := canyon(t, Config{})
	for k := range w.units {
		if Kind(k) != Commander {
			for _, e := range w.units[k] {
				e.gone = true
			}
		}
	}
	w.settle()
	return w
}

func (w *World) run(ticks int, in Input) {
	for range ticks {
		w.Step([]Input{in})
	}
}

func (w *World) put(k Kind, x, y int, dir uint8) *Entity {
	e := w.add(k, x, y)
	e.restore()
	e.Dir = dir
	w.settle()
	return e
}

func TestStartMatchesOriginal(t *testing.T) {
	// How many eggs each difficulty leaves.
	for d, eggs := range map[int]int{1: 2, 2: 3, 3: 3, 4: 4, 5: 4} {
		w := canyon(t, Config{Difficulty: d})
		if w.count(Troop) != 12 || w.count(Krate) != 24 || w.count(Tank) != 2 || w.count(AirSupport) != 3 ||
			w.count(Carrier) != 1 || w.count(Egg) != eggs {
			t.Errorf("difficulty %d: %d troops, %d krates, %d tanks, %d aircraft, %d trucks, %d eggs", d, w.count(Troop),
				w.count(Krate), w.count(Tank), w.count(AirSupport), w.count(Carrier), w.count(Egg))
		}
	}
}

func TestSameInputsGiveTheSameGame(t *testing.T) {
	play := func() (Score, int, int, int32) {
		w := canyon(t, Config{Players: 2, Seed: 7})
		r := rand.New(rand.NewPCG(1, 1))
		in := make([]Input, 2)
		for n := range 3000 {
			if n%25 == 0 {
				for i := range in {
					in[i] = Input{Buttons: Buttons(r.IntN(64)), Aim: uint8(r.IntN(33))}
				}
			}
			w.Step(in)
		}
		sum := int32(0)
		for _, e := range w.order {
			sum = sum*31 + e.x ^ e.y
		}
		return w.Score, w.Troops(), w.Bugs(), sum
	}
	s1, t1, b1, h1 := play()
	s2, t2, b2, h2 := play()
	if s1 != s2 || t1 != t2 || b1 != b2 || h1 != h2 {
		t.Errorf("two runs differ: %v %d %d %d and %v %d %d %d", s1, t1, b1, h1, s2, t2, b2, h2)
	}
}

func TestCommanderSpeed(t *testing.T) {
	w := empty(t)
	e := w.Players[0].commander
	w.run(10, Input{Buttons: Right})
	from := e.x
	w.run(100, Input{Buttons: Right})
	// Measured in the original: 56 pixels per second.
	if got := float64(e.x-from) / one; got < 111 || got > 114 {
		t.Errorf("moved %.1f pixels in two seconds, want 112.5", got)
	}
}

func TestCommanderCannotEnterWalls(t *testing.T) {
	w := empty(t)
	r := rand.New(rand.NewPCG(3, 3))
	for range 400 {
		w.run(30, Input{Buttons: Buttons(r.IntN(16))})
		if e := w.Players[0].commander; w.blockedAt(e.px(), e.py()) {
			t.Fatalf("commander at %d,%d", e.px(), e.py())
		}
	}
}

func TestGunKillsKrate(t *testing.T) {
	w := empty(t)
	c := w.Players[0].commander
	k := w.put(Krate, c.px()+150, c.py(), 16)
	k.stop()
	k.roll2 = 14
	for range 120 {
		k.roll2 = 14 // it does nothing
		w.Step([]Input{{Buttons: Shoot}})
	}
	if w.Score.Kills != 1 || w.count(Krate) != 0 {
		t.Errorf("%d kills, %d krates left", w.Score.Kills, w.count(Krate))
	}
}

// TestDeadBugsBurnAway checks that a dead bug is still seen for 450 ms, but no longer takes part.
func TestDeadBugsBurnAway(t *testing.T) {
	w := empty(t)
	k := w.put(Krate, 500, 400, 0)
	w.kill(k)
	last := 1.0
	for tick := range 23 {
		w.Step(nil)
		s := w.Sprites(nil)
		i := slices.IndexFunc(s, func(s Sprite) bool { return s.Kind == Krate })
		if tick == 22 {
			if i >= 0 {
				t.Error("still there after 460 ms")
			}
			return
		}
		if i < 0 || s[i].Effect != level.Burn || s[i].Shown >= last || s[i].Solid || w.Bugs() != 0 {
			t.Fatalf("tick %d: %d bugs, sprites %+v", tick, w.Bugs(), s)
		}
		last = s[i].Shown
	}
}

func TestGrenade(t *testing.T) {
	w := empty(t)
	c := w.Players[0].commander
	egg := w.put(Egg, c.px()+120, c.py(), 0)
	w.run(20, Input{Buttons: Shoot | Command})
	if w.Players[0].Grenades != 0 {
		t.Fatalf("%d grenades left, want 0", w.Players[0].Grenades)
	}
	before := egg.damage
	w.run(150, Input{})
	if egg.damage < before+4 {
		t.Errorf("a grenade did %d damage to an egg", egg.damage-before)
	}
}

func TestBiteKillsAndCommanderReturns(t *testing.T) {
	w := empty(t)
	w.mission.earliestWin = 1000 // there are no bugs
	// The time since the mission began must not matter, and neither must an earlier death.
	for lost, wait := range []int{0, 7 * TicksPerSecond, 333, 9*TicksPerSecond + 1} {
		w.run(wait, Input{})
		w.put(Troop, 100, 600, 0)
		c := w.Players[0].commander
		w.put(Spit, c.px()+30, c.py(), 16)
		for n := 0; w.Players[0].commander != nil && n < 30; n++ {
			w.run(1, Input{})
		}
		if alive := w.Players[0].commander != nil; alive || w.Score.CommandersLost != lost+1 {
			t.Fatal("the commander survived alien spit")
		}
		dead := 0
		for w.Players[0].commander == nil && dead < 20*TicksPerSecond {
			w.run(1, Input{})
			dead++
		}
		if dead < 10*TicksPerSecond-1 || dead > 10*TicksPerSecond+1 {
			t.Errorf("death %d: the commander came back after %d ticks, want 10 seconds", lost+1, dead)
		}
		w.run(3*TicksPerSecond, Input{}) // until the shield is gone
		if w.Phase != Playing {
			t.Fatal("the mission ended")
		}
	}
}

func TestTimersPause(t *testing.T) {
	w := empty(t)
	fired := func(ticks int, holds bool) (n int) {
		for range ticks {
			w.tick++
			// Two units that ask in the same tick share the answer.
			if holds {
				a, b := w.while("test", 200, 0), w.while("test", 200, 0)
				if a != b {
					t.Fatal("two units got different answers")
				}
				if a {
					n++
				}
			}
		}
		return n
	}
	if n := fired(9, true); n != 0 {
		t.Errorf("fired %d times before its time", n)
	}
	fired(1000, false)
	if n := fired(1, true); n != 1 {
		t.Errorf("fired %d times after a pause, want 1", n)
	}
	if n := fired(100, true); n != 10 {
		t.Errorf("fired %d times in 2 seconds, want 10", n)
	}
}

func TestOrders(t *testing.T) {
	for button, want := range map[Buttons]Order{Up: Attack, Down: Defend, Left: Normal, Right: Follow} {
		w := empty(t)
		c := w.Players[0].commander
		near, far := w.put(Troop, c.px()+30, c.py(), 0), w.put(Troop, c.px()+300, c.py(), 0)
		w.run(1, Input{Buttons: Command})
		w.run(6, Input{})
		w.run(1, Input{Buttons: button})
		w.run(3, Input{})
		if near.Order != want || far.Order != NoOrder {
			t.Errorf("button %d: near troop has order %d, want %d; far troop has %d", button, near.Order, want, far.Order)
		}
	}
}

func TestFollowersKeepUp(t *testing.T) {
	w := empty(t)
	c := w.Players[0].commander
	f := w.put(Troop, c.px()+30, c.py()+20, 0)
	f.Order, f.Player = Follow, 0
	w.run(200, Input{Buttons: Down})
	w.run(250, Input{})
	if dx, dy := abs(c.px()-f.px()), abs(c.py()-f.py()); dx > 60 || dy > 60 {
		t.Errorf("the follower is %d,%d pixels away", dx, dy)
	}
}

func TestExplosives(t *testing.T) {
	w := empty(t)
	can, drum, k := w.put(Canister, 500, 640, 0), w.put(Drum, 520, 640, 0), w.put(Krate, 520, 670, 0)
	k.stop()
	can.damage = 5
	w.run(300, Input{})
	if !can.gone || !drum.gone {
		t.Errorf("canister gone: %v, drum gone: %v (damage %d)", can.gone, drum.gone, drum.damage)
	}
}

func TestTruckBringsFiveTroops(t *testing.T) {
	w := empty(t)
	w.add(Carrier, -8, 318)
	w.settle()
	w.run(20*TicksPerSecond, Input{})
	if n := w.count(Troop); n < 5 || n > 6 || w.count(Carrier) != 0 {
		t.Errorf("%d troops, %d trucks", n, w.count(Carrier))
	}
}

func TestPlantMakesAdvancedKrate(t *testing.T) {
	w := empty(t)
	w.put(Growplant, 500, 640, 0)
	w.put(Krate, 500, 640, 0)
	w.run(150, Input{})
	if w.count(Advanced) != 1 {
		t.Errorf("%d advanced krates, want 1", w.count(Advanced))
	}
}

func TestWinAndLose(t *testing.T) {
	w := empty(t)
	w.run(35*TicksPerSecond-1, Input{})
	if w.Phase != Playing {
		t.Fatal("won too early")
	}
	w.run(3, Input{})
	if w.Phase != Won {
		t.Fatal("not won without bugs")
	}
	w.run(BannerTicks+1, Input{})
	if !w.Over {
		t.Error("the win banner never ends")
	}

	w = empty(t)
	w.put(Egg, 600, 640, 0)
	w.kill(w.Players[0].commander)
	w.run(3, Input{})
	if w.Phase != Lost {
		t.Error("not lost without an army")
	}
}

// TestIdleGame compares games in which the player does nothing to three recordings of the original.
// They had 32 or 33 troops at the peak, and on average 17, 11, 6 and 2 after 20, 40, 60 and 80 seconds.
func TestIdleGame(t *testing.T) {
	const games = 40
	var troops [4]float64
	var peak float64
	for seed := range uint64(games) {
		w := canyon(t, Config{Seed: seed})
		most := 0
		for s := range 80 {
			w.run(TicksPerSecond, Input{})
			most = max(most, w.Troops())
			if (s+1)%20 == 0 {
				troops[s/20] += float64(w.Troops()) / games
			}
		}
		peak += float64(most) / games
	}
	t.Logf("peak %.1f, then %.1f", peak, troops)
	if peak < 28 || peak > 36 {
		t.Errorf("peak of %.1f troops", peak)
	}
	for i, want := range [...]float64{17, 11, 6, 2} {
		if troops[i] < want-3.5 || troops[i] > want+3.5 {
			t.Errorf("%.1f troops after %d seconds, want about %.0f", troops[i], 20*(i+1), want)
		}
	}
}

func TestSoundsExist(t *testing.T) {
	src, err := os.ReadFile("sound.go")
	if err != nil {
		t.Fatal(err)
	}
	names := regexp.MustCompile(`= "(.+)"`).FindAllStringSubmatch(string(src), -1)
	if len(names) < 20 {
		t.Fatalf("found only %d sounds", len(names))
	}
	for _, n := range names {
		if _, err := assets.Sounds.Open("sounds/" + n[1] + ".ogg"); err != nil {
			t.Error(err)
		}
	}
}

// bot is a simple player. It collects items, shoots at the nearest bug and backs away from it.
func (w *World) bot() Input {
	c := w.Players[0].commander
	if c == nil {
		return Input{}
	}
	nearest := func(kinds ...Kind) (*Entity, float64) {
		var target *Entity
		best := math.Inf(1)
		for _, k := range kinds {
			for _, e := range w.units[k] {
				if d := math.Hypot(float64(e.px()-c.px()), float64(e.py()-c.py())); d < best {
					best, target = d, e
				}
			}
		}
		return target, best
	}
	var in Input
	walk := func(dx, dy int) {
		if dx > 4 {
			in.Buttons |= Right
		} else if dx < -4 {
			in.Buttons |= Left
		}
		if dy > 4 {
			in.Buttons |= Down
		} else if dy < -4 {
			in.Buttons |= Up
		}
	}
	bug, distance := nearest(Krate, Advanced)
	egg, eggDistance := nearest(Egg)
	if bug == nil || distance > 450 && eggDistance < 450 {
		bug, distance = egg, eggDistance
	}
	if bug != nil {
		in.Aim = direction(float64(bug.px()-c.px()), float64(bug.py()-c.py())) + 1
		if distance < 480 {
			in.Buttons |= Shoot
		}
		if bug.Kind != Egg && distance < 130 {
			walk(c.px()-bug.px(), c.py()-bug.py())
			return in
		}
	}
	kinds := []Kind{GroundReinforcements, AerialReinforcements, GroundSupport}
	if c.Weapon == Auto {
		kinds = append(kinds, PlasmaGun)
	}
	if item, _ := nearest(kinds...); item != nil {
		walk(item.px()-c.px(), item.py()-c.py())
	} else if bug != nil && distance > 300 {
		walk(bug.px()-c.px(), bug.py()-c.py())
	}
	return in
}

// TestMissionCanBeWonAndLost plays whole missions with a bot and without a player.
func TestMissionCanBeWonAndLost(t *testing.T) {
	const games = 12
	play := func(seed uint64, active bool) Phase {
		w := canyon(t, Config{Seed: seed})
		for w.Phase == Playing && w.tick < 15*60*TicksPerSecond {
			in := Input{}
			if active {
				in = w.bot()
			}
			w.Step([]Input{in})
		}
		return w.Phase
	}
	var active, idle [3]int
	for seed := range uint64(games) {
		active[play(seed, true)]++
		idle[play(seed, false)]++
	}
	t.Logf("bot: %d won, %d lost, %d unfinished; idle: %d won, %d lost, %d unfinished", active[Won], active[Lost],
		active[Playing], idle[Won], idle[Lost], idle[Playing])
	if active[Won] < 3 || idle[Lost] < 6 {
		t.Error("the mission is one-sided")
	}
}
