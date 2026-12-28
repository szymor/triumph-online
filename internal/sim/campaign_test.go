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

const cell = 8

// scout is a bot that finds its way through a level: around walls, through doors and to terminals.
type scout struct {
	w      *World
	player int
	cols   int
	rows   int
	open   []bool // cells where a commander can stand, with every unlocked door open
	away   []int32
	goal   *Entity
	replan int
	tapped bool
	stuck  int
	lastX  int32
	lastY  int32
	seen   map[Kind]bool // kinds that turned up during the game
}

func newScout(w *World, player int) *scout {
	return &scout{w: w, player: player, cols: w.level.W / cell, rows: w.level.H / cell, seen: map[Kind]bool{}}
}

func (s *scout) at(x, y int) int {
	return min(max(y/cell, 0), s.rows-1)*s.cols + min(max(x/cell, 0), s.cols-1)
}

func (s *scout) survey() {
	w := s.w
	s.open = make([]bool, s.cols*s.rows)
	full := w.solid
	c := full.Clone()
	w.solid = &c
	type state struct {
		e    *Entity
		open bool
	}
	var doors []state
	for _, d := range w.units[Door] {
		doors = append(doors, state{d, d.open})
		d.open = d.open || !d.locked
	}
	w.wallUp()
	for i := range s.open {
		s.open[i] = !w.blockedAt(i%s.cols*cell+cell/2, i/s.cols*cell+cell/2)
	}
	for _, d := range doors {
		d.e.open = d.open
	}
	w.solid = full
	for _, k := range [...]Kind{Drum, Canister, Chemical, Egg} {
		for _, e := range w.units[k] {
			i := w.image(e)
			x, y := e.px()-i.HotX+i.Mask.W/2, e.py()-i.HotY+i.Mask.H/2
			for dy := -20; dy <= 20; dy += cell {
				for dx := -20; dx <= 20; dx += cell {
					s.open[s.at(x+dx, y+dy)] = false
				}
			}
		}
	}
}

// measure finds how far every cell is from the commander.
func (s *scout) measure(x, y int) {
	s.away = make([]int32, len(s.open))
	from := s.at(x, y)
	s.away[from] = 1
	queue := []int{from}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		for _, d := range [...][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			cx, cy := i%s.cols+d[0], i/s.cols+d[1]
			if cx < 0 || cy < 0 || cx >= s.cols || cy >= s.rows {
				continue
			}
			if j := cy*s.cols + cx; s.away[j] == 0 && s.open[j] {
				s.away[j] = s.away[i] + 1
				queue = append(queue, j)
			}
		}
	}
}

// spot returns the closest reachable cell near an entity, and its distance.
func (s *scout) spot(e *Entity, reach int) (cellAt int, distance int32) {
	i := s.w.image(e)
	x, y := e.px()-i.HotX+i.Mask.W/2, e.py()-i.HotY+i.Mask.H/2
	distance = math.MaxInt32
	for dy := -reach; dy <= reach; dy += cell {
		for dx := -reach; dx <= reach; dx += cell {
			if j := s.at(x+dx, y+dy); s.away[j] > 0 && s.away[j]+int32(max(abs(dx), abs(dy))/cell) < distance {
				cellAt, distance = j, s.away[j]
			}
		}
	}
	return cellAt, distance
}

// step returns the first cell on the way to a goal.
func (s *scout) step(to int) int {
	for s.away[to] > 3 {
		for _, d := range [...]int{1, -1, s.cols, -s.cols} {
			if j := to + d; j >= 0 && j < len(s.away) && s.away[j] == s.away[to]-1 {
				to = j
				break
			}
		}
	}
	return to
}

func (s *scout) sees(c, e *Entity) bool {
	dx, dy := float64(e.px()-c.px()), float64(e.py()-c.py())
	l := math.Hypot(dx, dy)
	for d := 16.0; d < l-20; d += 4 {
		if x, y := c.px()+int(dx*d/l), c.py()+int(dy*d/l); s.w.solid.At(x, y) || s.w.solid.At(x, y+3) {
			return false
		}
	}
	return true
}

func (s *scout) play() Input {
	w := s.w
	for k := range w.units {
		if len(w.units[k]) > 0 {
			s.seen[Kind(k)] = true
		}
	}
	c := w.Players[s.player].commander
	if c == nil {
		s.goal = nil
		return Input{}
	}
	var in Input
	var threat *Entity
	near := math.Inf(1)
	for _, k := range [...]Kind{Krate, Advanced, Egg} {
		for _, e := range w.units[k] {
			d := math.Hypot(float64(e.px()-c.px()), float64(e.py()-c.py()))
			if k == Egg {
				d += 150
			}
			if d < near && d < 500 && !w.outside(e) && s.sees(c, e) {
				threat, near = e, d
			}
		}
	}
	if threat != nil {
		in.Aim = direction(float64(threat.px()-c.px()), float64(threat.py()-c.py())) + 1
		in.Buttons |= Shoot
	}
	if w.tick%50 == 0 && c.x == s.lastX && c.y == s.lastY {
		s.stuck = 25
	}
	if w.tick%50 == 0 {
		s.lastX, s.lastY = c.x, c.y
	}
	walk := func(dx, dy int) {
		if dx > 2 {
			in.Buttons |= Right
		} else if dx < -2 {
			in.Buttons |= Left
		}
		if dy > 2 {
			in.Buttons |= Down
		} else if dy < -2 {
			in.Buttons |= Up
		}
	}
	if threat != nil && near > 80 && near < 260 && w.Players[s.player].Grenades > 0 {
		in.Buttons |= Command
	}
	if threat != nil && threat.Kind != Egg && near < 140 {
		if dx, dy, ok := s.flee(c); ok {
			walk(dx, dy)
			return in
		}
	}
	if s.replan--; s.replan < 0 {
		s.replan = 25
		s.survey()
		s.measure(c.px(), c.py())
	}
	target, reach := s.choose(c, threat != nil && near < 260)
	if target < 0 {
		return in
	}
	next := s.step(target)
	x, y := next%s.cols*cell+cell/2, next/s.cols*cell+cell/2
	walk(x-c.px(), y-c.py())
	if s.stuck > 0 {
		s.stuck--
		in.Buttons ^= Buttons(w.rand.IntN(16))
	}
	// Doors and terminals react to a new press.
	press := reach
	for _, d := range w.units[Door] {
		if !d.open && !d.locked && !d.is(crouching) && w.near(c, d) && w.overlapsPath(d, c, x, y) {
			press = true
		}
	}
	if press {
		in.Buttons &^= Shoot
		if s.tapped = !s.tapped; s.tapped {
			in.Buttons |= Shoot
		}
	}
	return in
}

// flee picks the way that leads furthest from all the bugs around.
func (s *scout) flee(c *Entity) (dx, dy int, ok bool) {
	w := s.w
	least := math.Inf(1)
	for d := 0; d < 32; d += 4 {
		x, y := int(cos[d]*40), int(-sin[d]*40)
		if w.blockedAt(c.px()+x, c.py()+y) || w.blockedAt(c.px()+x/2, c.py()+y/2) ||
			w.obstacle(c, c.px()+x/2, c.py()+y/2, commanderBlockers) != nil {
			continue
		}
		danger := 0.0
		for _, k := range [...]Kind{Krate, Advanced, Spit, Shadow} {
			for _, e := range w.units[k] {
				ex, ey := float64(e.px()-c.px()-x), float64(e.py()-c.py()-y)
				danger += 1 / (ex*ex + ey*ey + 100)
			}
		}
		if danger < least {
			least, dx, dy, ok = danger, x, y, true
		}
	}
	return dx, dy, ok
}

// overlapsPath reports whether a closed door is between a commander and the next step.
func (w *World) overlapsPath(d, c *Entity, x, y int) bool {
	i := w.image(d)
	left, top := d.px()-i.HotX, d.py()-i.HotY
	return max(c.px(), x)+22 > left && min(c.px(), x)-22 < left+i.Mask.W && max(c.py(), y)+22 > top &&
		min(c.py(), y)-22 < top+i.Mask.H
}

// choose returns where to go next, and whether a terminal is in reach.
func (s *scout) choose(c *Entity, fighting bool) (int, bool) {
	w := s.w
	best, to := int32(math.MaxInt32), -1
	consider := func(e *Entity, reach int, extra int32) {
		if j, d := s.spot(e, reach); d < math.MaxInt32 && d+extra < best {
			best, to = d+extra, j
		}
	}
	for _, t := range w.units[Terminal] {
		wanted := t.number == w.mission.unlocker
		for _, g := range w.mission.goals {
			wanted = wanted || g == t.number
		}
		if !wanted || t.flag {
			continue
		}
		if w.overlap(c, t) {
			return s.at(c.px(), c.py()), true
		}
		if w.mission.crystal && w.tick > 25*TicksPerSecond && w.killed[Advanced] < beamKills-15 {
			continue
		}
		if !fighting && w.tick > 20*TicksPerSecond || !fighting && w.mission.crystal {
			// Terminals hang on a wall and are used from below.
			i := w.image(t)
			for y := 0; y < 48; y += 4 {
				if j := s.at(t.px()-i.HotX+i.Mask.W/2, t.py()-i.HotY+i.Mask.H/2+y); s.away[j] > 0 {
					if s.away[j] < best {
						best, to = s.away[j], j
					}
					break
				}
			}
		}
	}
	if !fighting || w.count(Troop) < 15 {
		for _, k := range [...]Kind{GroundReinforcements, AerialReinforcements, GroundSupport, PlasmaGun, SuitItem, GrenadeItem} {
			if k == GrenadeItem && w.Players[s.player].Grenades > 3 {
				continue
			}
			if k == PlasmaGun && c.Weapon == Plasma || k == SuitItem && w.Players[s.player].suit != nil {
				continue
			}
			for _, e := range w.units[k] {
				consider(e, 0, 0)
			}
		}
	}
	if to < 0 && !fighting {
		for _, k := range [...]Kind{Krate, Advanced, Egg, Shadow} {
			for _, e := range w.units[k] {
				consider(e, 40, 0)
			}
		}
	}
	return to, false
}

func (w *World) describe() string {
	return fmt.Sprintf("%ds: %d troops, %d krates, %d advanced, %d eggs, %d shadows, %d terminals left, killed %d+%d, lost %d commanders",
		w.tick/TicksPerSecond, w.count(Troop), w.count(Krate), w.count(Advanced), w.count(Egg), w.count(Shadow), w.Goals(),
		w.killed[Krate], w.killed[Advanced], w.Score.CommandersLost)
}

// playMission lets one bot per player play until the mission is over.
func playMission(w *World) {
	var scouts []*scout
	for n := range w.Players {
		scouts = append(scouts, newScout(w, n))
	}
	in := make([]Input, len(scouts))
	for w.Phase == Playing && w.tick < 20*60*TicksPerSecond {
		for n, s := range scouts {
			in[n] = s.play()
		}
		w.Step(in)
	}
}

// TestEveryMissionCanBeWon plays on the easiest difficulty until the bots win once. They have no
// tactics, so the last missions need several of them. The first seeds are known to work.
func TestEveryMissionCanBeWon(t *testing.T) {
	setup(t)
	for _, m := range [...]struct{ number, players, seed int }{
		{2, 1, 0}, {3, 1, 0}, {4, 1, 1}, {5, 1, 1}, {6, 3, 0}, {7, 4, 4}, {8, 3, 0}, {9, 4, 22},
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
