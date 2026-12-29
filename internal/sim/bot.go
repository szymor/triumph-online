package sim

import (
	"math"
	"math/rand/v2"
)

// ground is a map of the cells in which a commander can stand, with every unlocked door open.
type ground struct {
	cols, rows int
	free       []bool
	key        [4]int // changes when a barrier breaks or a door is unlocked
}

const cell = 8

func (g *ground) at(x, y int) int {
	return min(max(y/cell, 0), g.rows-1)*g.cols + min(max(x/cell, 0), g.cols-1)
}

func (g *ground) centre(i int) (x, y int) { return i%g.cols*cell + cell/2, i/g.cols*cell + cell/2 }

// survey returns the level's ground. All users share the result, so they must not change it.
func (w *World) survey() *ground {
	locked := 0
	for _, d := range w.units[Door] {
		if d.locked {
			locked++
		}
	}
	key := [4]int{locked, w.count(Door), w.count(BreakableWall), w.count(Glass)}
	if w.ground != nil && w.ground.key == key {
		return w.ground
	}
	g := &ground{cols: w.level.W / cell, rows: w.level.H / cell, key: key}
	g.free = make([]bool, g.cols*g.rows)
	full := w.solid
	w.solid = &w.level.Solid
	var shut []*Entity
	for _, d := range w.units[Door] {
		if !d.locked && !d.open {
			shut = append(shut, d)
			d.open = true
		}
	}
	w.wallUp()
	for i := range g.free {
		x, y := g.centre(i)
		g.free[i] = !w.blockedAt(x, y)
	}
	for _, d := range shut {
		d.open = false
	}
	w.solid = full
	w.ground = g
	return g
}

// distances returns how many steps every free cell is from a point, plus one. Zero means unreachable.
func (g *ground) distances(x, y int, free []bool) []int32 {
	away := make([]int32, len(free))
	from := g.at(x, y)
	away[from] = 1
	queue := make([]int, 1, 1024)
	queue[0] = from
	for n := 0; n < len(queue); n++ {
		i := queue[n]
		add := func(j int) {
			if away[j] == 0 && free[j] {
				away[j] = away[i] + 1
				queue = append(queue, j)
			}
		}
		if col := i % g.cols; col+1 < g.cols {
			add(i + 1)
			if col > 0 {
				add(i - 1)
			}
		} else {
			add(i - 1)
		}
		if i+g.cols < len(free) {
			add(i + g.cols)
		}
		if i >= g.cols {
			add(i - g.cols)
		}
	}
	return away
}

// Bot plays one commander. It finds its way around walls, through doors and to terminals, collects
// items, leads troops and fights. It only decides on inputs, so it follows the same rules as a person.
type Bot struct {
	w      *World
	player int
	skill  int // 1 to 5
	rand   *rand.Rand

	ground *ground
	free   []bool
	away   []int32
	replan int
	tapped bool
	stuck  int // ticks left of trying random ways
	charge int // ticks left of going at an enemy after a standoff
	lastX  int32
	lastY  int32

	aim     int // direction plus one
	order   Order
	asked   int // ticks since the order bubble was opened
	ordered int // tick of the last order
}

// NewBot returns a bot for a player. Against other armies, the difficulty is how well it shoots.
func NewBot(w *World, player int) *Bot {
	b := &Bot{w: w, player: player, skill: 5, rand: rand.New(rand.NewPCG(w.cfg.Seed, uint64(player)+1))}
	if w.versus {
		b.skill = w.cfg.Difficulty
	}
	return b
}

func (b *Bot) plan(c *Entity) {
	w := b.w
	b.ground = w.survey()
	b.free = append(b.free[:0], b.ground.free...)
	for _, k := range commanderBlockers {
		for _, e := range w.units[k] {
			if !blocks(e) {
				continue
			}
			x, y := w.middle(e)
			for dy := -72; dy <= 72; dy += cell {
				for dx := -72; dx <= 72; dx += cell {
					i := b.ground.at(x+dx, y+dy)
					if cx, cy := b.ground.centre(i); w.meets(cx, cy, e) {
						b.free[i] = false
					}
				}
			}
		}
	}
	b.away = b.ground.distances(c.px(), c.py(), b.free)
}

// middle returns the centre of an entity's picture.
func (w *World) middle(e *Entity) (x, y int) {
	i := w.image(e)
	return e.px() - i.HotX + i.Mask.W/2, e.py() - i.HotY + i.Mask.H/2
}

// spot returns the closest reachable cell near an entity, and its distance.
func (b *Bot) spot(e *Entity, reach int) (cellAt int, distance int32) {
	x, y := b.w.middle(e)
	distance = math.MaxInt32
	for dy := -reach; dy <= reach; dy += cell {
		for dx := -reach; dx <= reach; dx += cell {
			if j := b.ground.at(x+dx, y+dy); b.away[j] > 0 && b.away[j]+int32(max(abs(dx), abs(dy))/cell) < distance {
				cellAt, distance = j, b.away[j]
			}
		}
	}
	return cellAt, distance
}

// step returns the first cell on the way to a goal.
func (b *Bot) step(to int) int {
	for b.away[to] > 3 {
		for _, d := range [...]int{1, -1, b.ground.cols, -b.ground.cols} {
			if j := to + d; j >= 0 && j < len(b.away) && b.away[j] == b.away[to]-1 {
				to = j
				break
			}
		}
	}
	return to
}

// sees reports whether nothing that stops shots for good is between two entities.
func (w *World) sees(c, e *Entity) bool {
	dx, dy := float64(e.px()-c.px()), float64(e.py()-c.py())
	l := math.Hypot(dx, dy)
	for d := 16.0; d < l-20; d += 4 {
		if x, y := c.px()+int(dx*d/l), c.py()+int(dy*d/l); w.solid.At(x, y) || w.solid.At(x, y+3) {
			return false
		}
	}
	for _, t := range w.units[Chemical] {
		x, y := w.middle(t)
		tx, ty := float64(x-c.px()), float64(y-c.py())
		if along := (tx*dx + ty*dy) / l; along > 0 && along < l && math.Abs(tx*dy-ty*dx)/l < 14 {
			return false
		}
	}
	return true
}

func apart(a, b *Entity) float64 {
	return math.Hypot(float64(a.px()-b.px()), float64(a.py()-b.py()))
}

// threat returns the closest enemy in sight.
func (b *Bot) threat(c *Entity) (threat *Entity, near float64) {
	near = math.Inf(1)
	for _, k := range b.w.enemyKinds() {
		for _, e := range b.w.units[k] {
			if b.w.versus && !b.w.foe(c, e) {
				continue
			}
			d := apart(c, e)
			if k == Egg {
				d += 150
			}
			if d < near && d < 500 && !b.w.outside(e) && b.w.sees(c, e) {
				threat, near = e, d
			}
		}
	}
	return threat, near
}

// Play decides on the input for the next tick.
func (b *Bot) Play() Input {
	w := b.w
	c := w.Players[b.player].commander
	if c == nil {
		b.order, b.aim = NoOrder, 0
		return Input{}
	}
	if w.Players[b.player].ride != nil {
		// It takes over from a person who has left. Bots fight on foot.
		if w.tick%4 < 2 {
			return Input{Buttons: Command}
		}
		return Input{}
	}
	var in Input
	threat, near := b.threat(c)
	if threat == nil {
		b.aim = 0
	} else {
		// A less skilled bot aims late and not quite right.
		slip := 5 - b.skill
		if b.aim == 0 || w.tick%(1+6*slip) == 0 {
			d := direction(float64(threat.px()-c.px()), float64(threat.py()-c.py()))
			b.aim = int(turned(d, b.rand.IntN(slip+1)-b.rand.IntN(slip+1))) + 1
		}
		in.Aim = uint8(b.aim)
		in.Buttons |= Shoot
	}
	if w.tick%50 == 0 {
		if c.x == b.lastX && c.y == b.lastY {
			b.stuck = 25
			if threat != nil {
				b.charge = 100
			}
		}
		b.lastX, b.lastY = c.x, c.y
	}
	b.charge--
	if b.command(c, threat, &in) {
		return in
	}
	if threat != nil && near > 80 && near < 260 && w.Players[b.player].Grenades > 0 {
		in.Buttons |= Command
	}
	if threat != nil && threat.Kind != Egg && near < 140 && b.charge <= 0 {
		if dx, dy, ok := b.flee(c); ok {
			walk(&in, dx, dy)
			return in
		}
	}
	if b.replan--; b.replan < 0 || b.away == nil {
		b.replan = 25
		b.plan(c)
	}
	target, press := b.choose(c, threat != nil && near < 260 && b.charge <= 0)
	if target < 0 {
		return in
	}
	x, y := b.ground.centre(b.step(target))
	walk(&in, x-c.px(), y-c.py())
	if b.stuck > 0 {
		b.stuck--
		in.Buttons ^= Buttons(b.rand.IntN(16))
	}
	// Doors and terminals react to a new press.
	for _, d := range w.units[Door] {
		if !d.open && !d.locked && !d.is(crouching) && w.near(c, d) && w.inWay(d, c, x, y) {
			press = true
		}
	}
	if press {
		in.Buttons &^= Shoot
		if b.tapped = !b.tapped; b.tapped {
			in.Buttons |= Shoot
		} else if w.inReach(c) != nil {
			in.Buttons &^= Command
		}
	}
	return in
}

func walk(in *Input, dx, dy int) {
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

// command gives orders to the troops around: follow on the way, and attack when there is somebody to
// attack. It reports whether the bot is busy with that. A person also has to stop shooting for it.
func (b *Bot) command(c, threat *Entity, in *Input) bool {
	w := b.w
	p := &w.Players[b.player]
	if b.order != NoOrder {
		b.asked++
		switch {
		case p.Bubble == Asking && b.asked > 2:
			in.Buttons = map[Order]Buttons{Attack: Up, Follow: Right}[b.order]
			b.order = NoOrder
		case b.asked > 10, p.Bubble != Asking && w.inReach(c) != nil: // the button would do something else
			b.order = NoOrder
		default:
			in.Buttons = Command
		}
		return true
	}
	if !w.versus || p.Bubble != NoBubble || w.inReach(c) != nil || w.tick < b.ordered+3*TicksPerSecond || w.tick%10 != 0 {
		return false
	}
	want := Follow
	if threat != nil {
		want = Attack
	}
	others := 0
	for _, t := range w.units[Troop] {
		if t.Team == c.Team && t.Order != want && w.near(c, t) {
			others++
		}
	}
	if others < 2 {
		return false
	}
	b.order, b.asked, b.ordered = want, 0, w.tick
	in.Buttons = 0
	return true
}

// flee picks the way that leads furthest from all the enemies around.
func (b *Bot) flee(c *Entity) (dx, dy int, ok bool) {
	w := b.w
	least := math.Inf(1)
	for d := 0; d < 32; d += 4 {
		x, y := int(cos[d]*40), int(-sin[d]*40)
		if w.blockedAt(c.px()+x, c.py()+y) || w.blockedAt(c.px()+x/2, c.py()+y/2) ||
			w.obstacle(c, c.px()+x/2, c.py()+y/2, commanderBlockers) != nil {
			continue
		}
		danger := 0.0
		for _, k := range [...]Kind{Krate, Advanced, Spit, Shadow, Troop, Commander, Tank, GroundBot, Bullet} {
			if k >= Troop && !w.versus && (k == Troop || k == Tank || k == GroundBot || k == Bullet) {
				continue
			}
			for _, e := range w.units[k] {
				if w.versus && !w.foe(c, e) || !w.versus && k == Commander {
					continue
				}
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

// inWay reports whether a closed door is between a commander and the next step.
func (w *World) inWay(d, c *Entity, x, y int) bool {
	i := w.image(d)
	left, top := d.px()-i.HotX, d.py()-i.HotY
	return max(c.px(), x)+22 > left && min(c.px(), x)-22 < left+i.Mask.W && max(c.py(), y)+22 > top &&
		min(c.py(), y)-22 < top+i.Mask.H
}

// winning reports whether an army is strong enough to go after the others.
func (b *Bot) winning(team int8) bool {
	if !b.w.versus {
		return false
	}
	most := 0
	for t := range int8(MaxPlayers) {
		if t != team {
			most = max(most, b.w.armyOf(t))
		}
	}
	mine := b.w.armyOf(team)
	return most <= 4 || mine > 10 && 2*mine > 3*most || b.w.SuddenDeath()
}

// choose returns the cell to go to, or -1, and whether a terminal is in reach.
func (b *Bot) choose(c *Entity, fighting bool) (int, bool) {
	w := b.w
	best, to := int32(math.MaxInt32), -1
	limit := int32(math.MaxInt32)
	if b.winning(c.Team) {
		limit = 15 // only pick up what is on the way
	}
	consider := func(e *Entity, reach int) {
		if j, d := b.spot(e, reach); d < best && d < limit {
			best, to = d, j
		}
	}
	for _, t := range w.units[Terminal] {
		wanted := t.number == w.mission.unlocker && len(w.mission.locked) > 0
		for _, g := range w.mission.goals {
			wanted = wanted || g == t.number
		}
		if !wanted || t.flag {
			continue
		}
		if w.overlap(c, t) {
			return b.ground.at(c.px(), c.py()), true
		}
		if w.mission.crystal && w.tick > 25*TicksPerSecond && w.killed[Advanced] < beamKills-15 {
			continue
		}
		if !fighting && w.tick > 20*TicksPerSecond || !fighting && w.mission.crystal {
			// Terminals hang on a wall and are used from below.
			x, y := w.middle(t)
			for dy := 0; dy < 48; dy += 4 {
				if j := b.ground.at(x, y+dy); b.away[j] > 0 {
					if b.away[j] < best {
						best, to = b.away[j], j
					}
					break
				}
			}
		}
	}
	p := &w.Players[b.player]
	if !fighting || w.troopsOf(c.Team) < 15 {
		for _, k := range [...]Kind{GroundReinforcements, AerialReinforcements, GroundSupport, Blitz, PlasmaGun, SuitItem,
			GrenadeItem} {
			if k == GrenadeItem && p.Grenades > 3 || k == PlasmaGun && c.Weapon == Plasma || k == SuitItem && p.suit != nil ||
				k <= Blitz && w.troopsOf(c.Team) >= w.teamCap {
				continue
			}
			for _, e := range w.units[k] {
				consider(e, 0)
			}
		}
	}
	if limit = math.MaxInt32; to < 0 && !fighting {
		for _, k := range append(w.enemyKinds(), Shadow) {
			for _, e := range w.units[k] {
				if !w.versus || w.foe(c, e) {
					consider(e, 40)
				}
			}
		}
	}
	return to, false
}
