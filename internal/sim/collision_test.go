package sim

import (
	"math"
	"testing"
)

// TestObstaclesBlockCommanders approaches every obstacle in many ways. The walking pictures differ in
// size, which once let commanders through.
func TestObstaclesBlockCommanders(t *testing.T) {
	for _, k := range commanderBlockers {
		for dy := -20; dy <= 20; dy += 4 {
			for d := 70; d < 88; d += 6 {
				w := empty(t)
				c := w.Players[0].commander
				o := w.put(k, c.px()+d, c.py()+dy, 0)
				o.picture = w.image(o) // turning could put it on top of the commander
				x, y := o.x, o.y
				for range 150 {
					o.speed, o.pause, o.x, o.y = 0, 30000, x, y
					w.Step([]Input{{Buttons: Right}})
					if o.x, o.y = x, y; w.meets(c.px(), c.py(), o) {
						t.Fatalf("%s: a commander from %d,%d walked into it", objectNames[k], d, dy)
					}
				}
			}
		}
	}
}

// TestCommandersGetAway puts obstacles on top of a commander.
func TestCommandersGetAway(t *testing.T) {
	for _, k := range commanderBlockers {
		for _, dx := range []int{-6, 0, 6} {
			w := empty(t)
			c := w.Players[0].commander
			c.place(c.px()+60, c.py()) // in the open
			o := w.put(k, c.px()+dx, c.py(), 0)
			out := false
			for _, dir := range []int{8, 24, 0, 16} {
				for range 80 {
					w.steer(c, dir, commanderBlockers)
				}
				out = out || !w.meets(c.px(), c.py(), o)
			}
			if !out {
				t.Errorf("%s at %d holds the commander", objectNames[k], dx)
			}
		}
	}
}

// TestCarrierPushesCommanders parks a commander in the way of a carrier, also with a wall on each side.
func TestCarrierPushesCommanders(t *testing.T) {
	for _, dy := range []int{-14, -5, 0, 5, 14} {
		w := empty(t)
		c := w.Players[0].commander
		w.add(Carrier, -8, 318)
		w.settle()
		c.place(150, 318+dy)
		under, longest := 0, 0
		for range 20 * TicksPerSecond {
			w.Step(nil)
			if len(w.units[Carrier]) > 0 && w.meets(c.px(), c.py(), w.units[Carrier][0]) {
				under++
			} else {
				under = 0
			}
			longest = max(longest, under)
			if w.blockedAt(c.px(), c.py()) {
				t.Fatalf("%d: the commander was pushed into a wall", dy)
			}
		}
		if longest > TicksPerSecond {
			t.Errorf("%d: the commander was under the carrier for %d ticks", dy, longest)
		}
	}
}

func TestSoldiersStepAside(t *testing.T) {
	walk := func(team int8, troops bool) (w *World, moved float64, walked int) {
		w = empty(t)
		c := w.Players[0].commander
		x := c.px()
		var all []*Entity
		for i := range 5 {
			if troops {
				s := w.put(Troop, x+40+i*12, c.py()+i%3-1, 0)
				s.Team, s.Order = team, Defend
				all = append(all, s)
			}
		}
		for range 2 * TicksPerSecond {
			for _, s := range all {
				s.stop()
			}
			w.Step([]Input{{Buttons: Right}})
		}
		for i, s := range all {
			moved += math.Abs(float64(s.py()-(c.py()+i%3-1))) / 5
			if w.onWall(s) {
				t.Error("a soldier stands in a wall")
			}
		}
		return w, moved, c.px() - x
	}
	w, moved, walked := walk(0, true)
	if _, _, alone := walk(0, false); walked != alone {
		t.Errorf("walked %d pixels through soldiers, %d alone", walked, alone)
	}
	if moved < 4 {
		t.Errorf("soldiers moved aside by %.1f pixels", moved)
	}
	if n := w.count(Troop); n != 5 {
		t.Errorf("%d soldiers are left", n)
	}
	if _, moved, _ := walk(1, true); moved != 0 {
		t.Errorf("enemies moved aside by %.1f pixels", moved)
	}
}

func TestBugsSlowCommandersDown(t *testing.T) {
	w := empty(t)
	c := w.Players[0].commander
	k := w.put(Krate, c.px(), c.py(), 0)
	step := func() float64 {
		before := c.x
		w.steer(c, 0, commanderBlockers)
		return float64(c.x-before) / one
	}
	for range 10 {
		step()
	}
	c.place(k.px(), k.py())
	if v := step(); math.Abs(v-slow*9/8) > 0.01 {
		t.Errorf("%.3f pixels per tick among bugs", v)
	}
	k.leaving = true
	if v := step(); math.Abs(v-9.0/8) > 0.01 {
		t.Errorf("%.3f pixels per tick over a dead bug", v)
	}
}

// TestPredictorCollides compares a predicted commander with the real one among everything that collides.
func TestPredictorCollides(t *testing.T) {
	w := empty(t)
	c := w.Players[0].commander
	w.put(Krate, c.px()+30, c.py(), 0).stop()
	w.put(GroundBot, c.px()+90, c.py(), 0).stop()
	p := NewPredictor(testRules, w.level)
	for range 120 {
		for _, k := range [...]Kind{Krate, GroundBot} {
			for _, e := range w.units[k] {
				e.speed = 0
			}
		}
		var f Frame
		w.Frame(&f)
		p.See(&f)
		p.Set(w.Own(0))
		in := Input{Buttons: Right}
		p.Move(in)
		w.control(0, in)
		if x, y, _ := p.Place(); x != float64(c.x)/one || y != float64(c.y)/one {
			t.Fatalf("predicted %.2f,%.2f, but the commander is at %.2f,%.2f", x, y, float64(c.x)/one, float64(c.y)/one)
		}
	}
	if c.px() > w.units[GroundBot][0].px() {
		t.Error("walked through a ground bot")
	}
}
