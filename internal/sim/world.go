// Package sim holds the game rules. It takes player inputs and advances the
// game one tick at a time.
//
// It must not depend on graphics, audio, files, clocks or networking, because
// the client runs it for single-player and the server runs it for online play.
//
// The rules follow the scripts in docs/original-rules, including their order.
package sim

import (
	"math/rand/v2"
	"slices"

	lua "github.com/yuin/gopher-lua"

	"github.com/szymor/triumph-online/internal/level"
)

const (
	TicksPerSecond = 50
	MaxPlayers     = 4
	MaxGrenades    = 8

	msPerTick = 1000 / TicksPerSecond
)

// Buttons is the set of controls that a player holds.
type Buttons uint8

const (
	Up Buttons = 1 << iota
	Down
	Left
	Right
	Shoot   // with Command: throw a grenade
	Command // opens the order bubble, then a direction picks the order
)

// Input is what one player does during one tick.
type Input struct {
	Buttons Buttons
	Aim     uint8 // 0 faces the way the player walks, 1-32 is direction 0-31
}

// Config describes a game to play.
type Config struct {
	Mode       Mode
	Teams      [MaxPlayers]int // of the players, in Versus
	Players    int
	Difficulty int // 1 to 5
	Cap        int // the most troops in an army, and the most bugs, at one time
	Seed       uint64
	Supplies   Supplies // of a campaign
}

// Bubble is the state of a player's order bubble.
type Bubble uint8

const (
	NoBubble Bubble = iota
	Asking
	Told // Told+Order shows the order that was given
)

const bubbleTicks = 50

// Player is the part of a player's state that outlives their commander.
type Player struct {
	Grenades int
	Team     int8
	Bubble   Bubble

	commander *Entity
	suit      *Entity
	ride      *Entity  // the machine that the commander is in
	door      [2]int32 // where the commander got in
	pushed    bool     // the order button got them in or out, and is still held
	safe      int      // ticks left in which nothing hurts the commander
	reserves  int      // squads that have not come yet. In a campaign, the first player has those of all
	held      Buttons
	age       int // ticks since the bubble changed
}

// Phase tells whether the mission is still going on.
type Phase uint8

const (
	Playing Phase = iota
	Won
	Lost
)

// Score counts what merits are made of.
type Score struct{ TroopsLost, CommandersLost, Kills int }

func (s Score) Merits() int { return 4*s.Kills - s.TroopsLost - s.CommandersLost }

type pair struct{ a, b uint32 }

// World is one running mission.
type World struct {
	Players []Player
	Score   Score
	Phase   Phase
	Over    bool // the end banner has been shown for long enough

	Wave   int               // of Survival
	Stats  [MaxPlayers]Stats // of each team in Versus
	Winner int8              // the team that won in Versus, or -1

	versus            bool
	teamCap           int
	ground            *ground
	waveAge, quiet    int     // ticks since the wave began, and since its last bug died
	nextSquad         int     // the first tick in which a reserve squad of a campaign can come
	toCome, bigToCome int     // bugs of this wave that have not come yet
	trail             []int32 // how far every place is from one of the last troops, or nil
	lost, lostAt      int     // troops lost so far, and the tick of the last loss
	side              int     // of the level, where the bugs of this wave walk in

	level *level.Level
	defs  [kinds]*definition
	solid *level.Mask // the level's walls and every closed door
	rand  *rand.Rand
	mind  *mind
	cfg   Config

	units [kinds][]*Entity
	order []*Entity // every entity in the order they are drawn
	added []*Entity
	ids   uint32

	tick      int
	endTick   int
	latched   map[int]bool
	paces     map[paceID]*pace
	touching  map[pair]bool
	touched   map[pair]bool // the same, one tick ago
	sounds    []Sound
	objective [2]int
	spawns    [MaxPlayers][2]int

	krateHealth, advancedHealth int16
	growplantRoll               int16
	mission                     mission
	itemRoll                    int16
	killed                      [kinds]int
	lifted                      bool // the crystal is safe
}

// Rules holds what every mission shares. It is read-only, so many worlds can use it at once.
type Rules struct {
	defs    map[string]*definition
	scripts []*lua.FunctionProto
}

func NewRules(a *level.Assets) *Rules {
	r := &Rules{map[string]*definition{}, compile(scriptFiles)}
	for name, o := range a.Objects {
		r.defs[name] = define(o)
	}
	return r
}

var difficulties = [5]struct {
	krate, advanced, growplant int16
	medium, easy               bool // whether eggs under these markers are removed
}{{2, 20, 22, true, true}, {3, 40, 23, false, true}, {4, 50, 24, true, false}, {5, 65, 25, false, false},
	{6, 80, 27, false, false}}

// New starts a mission.
func New(r *Rules, l *level.Level, cfg Config) *World {
	cfg.Players = min(max(cfg.Players, 1), MaxPlayers)
	cfg.Difficulty = min(max(cfg.Difficulty, 1), len(difficulties))
	d := difficulties[cfg.Difficulty-1]
	w := &World{level: l, solid: &l.Solid, mission: missionFor(l.Number), cfg: cfg, rand: rand.New(rand.NewPCG(cfg.Seed, 0)),
		Players: make([]Player, cfg.Players), latched: map[int]bool{}, paces: map[paceID]*pace{},
		touching: map[pair]bool{}, touched: map[pair]bool{},
		krateHealth: d.krate, advancedHealth: d.advanced, growplantRoll: d.growplant}
	w.mission.adapt(cfg.Mode)
	w.versus, w.teamCap, w.Winner = cfg.Mode == Versus, cfg.Cap, -1
	w.mind = newMind(w, r.scripts)
	teams := map[int8]bool{}
	for i := range w.Players {
		w.Players[i].Grenades = 1
		if w.versus {
			w.Players[i].Team = int8(min(max(cfg.Teams[i], 0), MaxPlayers-1))
			teams[w.Players[i].Team] = true
			w.Players[i].reserves = reserves
		}
	}
	if w.versus {
		w.teamCap = min(cfg.Cap, 100/len(teams))
	}

	for k, name := range objectNames {
		w.defs[k] = r.defs[name]
	}
	// A level can have its own variant of an object, such as a truck that takes another way.
	names := slices.Clone(l.Templates)
	for _, o := range l.Objects {
		names = append(names, o.Object)
	}
	for _, name := range names {
		if k, _, ok := kindOf(name); ok && k != Door && k != Terminal && k != Glass {
			w.defs[k] = r.defs[name]
		}
	}
	var markers [][2]int
	starts := [MaxPlayers][2]int{}
	for _, o := range l.Objects {
		switch o.Object {
		case "OBJECTIVE1":
			w.objective = [2]int{o.X, o.Y}
		case "P1 Spawn Point", "P2 Spawn Point", "P3 Spawn Point", "P4 Spawn Point":
			w.spawns[o.Object[1]-'1'] = [2]int{o.X + 15, o.Y + 1}
		case "medium", "easy":
			if o.Object == "medium" && d.medium || o.Object == "easy" && d.easy {
				markers = append(markers, [2]int{o.X, o.Y})
			}
		}
		k, number, ok := kindOf(o.Object)
		if !ok || k == Blaze || (k == Carrier || k == AirSupport) && !w.mission.startsWithTransports ||
			k == Advanced && w.mission.removeAdvanced && (d.medium || d.easy) || cfg.Mode.left(k) {
			continue
		}
		if k == Commander {
			starts[0] = [2]int{o.X, o.Y}
			continue
		}
		e := w.place(r.defs[o.Object], k, o.X, o.Y)
		e.number = number
		e.locked = k == Door && slices.Contains(w.mission.locked, number)
		e.ghost = k == itemCreator && w.mission.itemsRoam
		// Vehicles start outside and drive in. Everything else outside is a leftover.
		if w.outside(e) && k != Carrier && k != AirSupport && k < ziplineCreator {
			e.gone = true
		}
	}
	if w.versus {
		w.sides()
	}
	for i := range w.Players {
		if i > 0 || w.versus {
			starts[i] = w.spawns[i]
		}
		w.spawnCommander(i, starts[i])
	}
	w.settle()
	for _, e := range w.units[Egg] {
		for _, m := range markers {
			if abs(e.px()-m[0]) < 34 && abs(e.py()-m[1]) < 31 {
				e.gone = true
			}
		}
	}
	w.settle()
	w.wallUp()
	w.muster()
	w.equip()
	w.settle()
	w.sounds = nil
	return w
}

func abs(v int) int { return max(v, -v) }

// add creates an entity. It joins the game at the end of the tick.
func (w *World) add(k Kind, x, y int) *Entity { return w.place(w.defs[k], k, x, y) }

func (w *World) place(d *definition, k Kind, x, y int) *Entity {
	w.ids++
	e := &Entity{ID: w.ids, Kind: k, def: d, Player: -1, speed: int32(d.object.Speed) * 256, fading: d.object.FadeIn}
	e.saved = e.speed
	if w.versus {
		e.Team = -1
	}
	e.place(x, y)
	if m := d.object.Directions; m != 0 {
		for {
			if e.Dir = uint8(w.rand.IntN(32)); m>>e.Dir&1 != 0 {
				break
			}
		}
	}
	if d.anims[appearing] != nil {
		e.play(appearing)
	} else {
		e.restore()
	}
	w.added = append(w.added, e)
	return e
}

// from creates an entity at another one's position.
func (w *World) from(k Kind, e *Entity) *Entity {
	n := w.add(k, e.px(), e.py())
	n.Team = e.Team
	return n
}

// shoot creates an entity at another one's muzzle, facing the same way.
func (w *World) shoot(k Kind, e *Entity) *Entity {
	i := w.image(e)
	s := w.add(k, e.px()-i.HotX+i.ActionX, e.py()-i.HotY+i.ActionY)
	s.Dir, s.Team = e.Dir, e.Team
	return s
}

// kill takes an entity out of the game. Its last animation or fading away, if it has one, is still shown.
func (w *World) kill(e *Entity) {
	if e.gone || e.leaving {
		return
	}
	switch e.Kind {
	case Troop:
		w.Score.TroopsLost++
		w.Stats[e.Team].TroopsLost++
	case Commander:
		w.Score.CommandersLost++
		w.Stats[e.Team].CommandersLost++
		w.Players[e.Player].commander = nil
		w.Players[e.Player].Bubble = NoBubble
		if p := &w.Players[e.Player]; p.ride != nil {
			w.abandon(p)
		}
	}
	last := e.def.anims[disappearing] != nil
	if !last && e.def.object.FadeOut == nil {
		e.gone = true
		return
	}
	e.leaving = true
	e.speed, e.saved = 0, 0
	if last {
		e.play(disappearing)
	} else {
		e.fading, e.fade = e.def.object.FadeOut, 0
	}
}

// settle adds the new entities and drops the ones that are gone.
func (w *World) settle() {
	for _, e := range w.added {
		w.units[e.Kind] = append(w.units[e.Kind], e)
		if e.Kind == Slime {
			w.order = slices.Insert(w.order, 0, e)
		} else {
			w.order = append(w.order, e)
		}
	}
	clear(w.added)
	w.added = w.added[:0]
	for k := range w.units {
		w.units[k] = keep(w.units[k], func(e *Entity) bool { return !e.gone && !e.leaving })
	}
	w.order = keep(w.order, func(e *Entity) bool { return !e.gone })
}

func keep(list []*Entity, ok func(*Entity) bool) []*Entity {
	out := list[:0]
	for _, e := range list {
		if ok(e) {
			out = append(out, e)
		}
	}
	clear(list[len(out):])
	return out
}

func (w *World) count(k Kind) int { return len(w.units[k]) }

// every reports whether a timer with this interval fires in this tick. It starts with the mission and
// never stops. This is for the original's rules that begin with their timer. The others need while.
func (w *World) every(ms int) bool {
	now := w.tick * msPerTick
	return now/ms != (now-msPerTick)/ms
}

// paceID names the timer of a rule. A rule can have several, such as one for each player.
type paceID struct {
	rule  string
	ms, n int
}

type pace struct {
	left  int // milliseconds
	asked int // the last tick in which the timer ran
	fires bool
}

// while reports whether the timer of a rule fires in this tick. Call it only when the rule's other
// conditions hold: the timer runs in these ticks and pauses in all others. The original's timers do the
// same, because it does not look at a timer when a condition before it fails. There is one timer per rule
// and not per unit, so everything that asks in the same tick gets the same answer.
func (w *World) while(rule string, ms, n int) bool {
	id := paceID{rule, ms, n}
	p := w.paces[id]
	if p == nil {
		p = &pace{left: ms, asked: -1}
		w.paces[id] = p
	}
	if p.asked != w.tick {
		p.asked = w.tick
		p.left -= msPerTick
		if p.fires = p.left <= 0; p.fires {
			p.left += ms
		}
	}
	return p.fires
}

// once passes a condition on only in the tick in which it becomes true.
func (w *World) once(id int, now bool) bool {
	before := w.latched[id]
	w.latched[id] = now
	return now && !before
}

// contact reports whether two entities touch now but did not one tick ago.
func (w *World) contact(a, b *Entity) bool {
	if !w.overlap(a, b) {
		return false
	}
	p := pair{a.ID, b.ID}
	w.touching[p] = true
	return !w.touched[p]
}

// Step advances the mission by one tick. Missing inputs count as idle.
func (w *World) Step(inputs []Input) {
	if w.Over {
		return
	}
	w.tick++
	w.sounds = w.sounds[:0]
	w.touching, w.touched = w.touched, w.touching
	clear(w.touching)

	for _, e := range w.order {
		e.prevX, e.prevY = e.x, e.y
		w.animate(e)
	}
	for i := range w.Players {
		var in Input
		if i < len(inputs) {
			in = inputs[i]
		}
		w.control(i, in)
	}
	w.move()
	w.rules()
	w.settle()
	w.end()
}

// Tick returns the number of ticks since the start.
func (w *World) Tick() int { return w.tick }

// Troops returns the number of troops alive.
func (w *World) Troops() int { return w.count(Troop) }

// Bugs returns the number of bugs and eggs alive.
func (w *World) Bugs() int {
	return w.count(Krate) + w.count(Advanced) + w.count(Evolving) + w.count(Egg) + w.count(Jump) + w.count(Shadow) +
		w.count(Landing)
}

// Sounds returns what is heard in this tick. The slice is reused by the next Step.
func (w *World) Sounds() []Sound { return w.sounds }

// Sprites appends everything visible to a slice, in drawing order.
func (w *World) Sprites(out []Sprite) []Sprite {
	for _, e := range w.order {
		if e.Kind != Bite && e.Kind < ziplineCreator && !w.inside(e) {
			out = append(out, w.sprite(e))
		}
	}
	return out
}
