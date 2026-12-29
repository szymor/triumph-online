package server

import (
	"log"
	"runtime/debug"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/sim"
)

const (
	ticksPerFrame = 2  // 25 frames a second
	maxLag        = 12 // inputs that wait, before the server skips some
	holdTicks     = 25 // how long the last input goes on when no new ones arrive
	maxBehind     = 10 // ticks that a busy server catches up
	maxWaiting    = 8  // messages to a slow client, before it misses frames
)

// game is a running match. It has its own goroutine.
type game struct {
	settings protocol.Settings
	names    []string
	tick     time.Duration
	stop     chan struct{}
	once     sync.Once

	mu    sync.Mutex
	world *sim.World
	slots []*slot
	frame sim.Frame
	ready chan struct{} // gets a value when a player has loaded the level
}

// slot is one commander of a game.
type slot struct {
	bot      *sim.Bot
	client   *client // nil while the bot plays
	loaded   bool
	encoder  *protocol.Encoder
	pace     pace
	sounds   []sim.Sound // since the last frame
	inputs   []sim.Input // that wait to be used
	last     sim.Input
	received uint32 // the number of the newest input
	used     uint32 // and of the last one that was used
	idle     int    // ticks without a new input
	low      int    // the fewest inputs that waited lately
	ticks    int    // since low was reset
}

func newGame(w *sim.World, v protocol.Settings, names []string, tick time.Duration) *game {
	g := &game{world: w, tick: tick, settings: v, names: names, stop: make(chan struct{}), ready: make(chan struct{}, 1)}
	for i := range names {
		g.slots = append(g.slots, &slot{bot: sim.NewBot(w, i)})
	}
	return g
}

func (g *game) start(n int, running bool) protocol.Reply {
	return protocol.Reply{Type: protocol.Started,
		Start: &protocol.Start{Settings: g.settings, Slot: n, Names: g.names, Running: running}}
}

func (g *game) end() { g.once.Do(func() { close(g.stop) }) }

func (g *game) attach(n int, c *client) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.slots[n] = &slot{bot: g.slots[n].bot, client: c}
}

func (g *game) detach(n int) {
	g.attach(n, nil)
	g.wake()
}

func (g *game) wake() {
	select {
	case g.ready <- struct{}{}:
	default:
	}
}

func (g *game) loaded(n int, c *client) {
	g.mu.Lock()
	if s := g.slots[n]; s.client == c && !s.loaded {
		s.loaded, s.encoder, s.low = true, &protocol.Encoder{}, maxLag
	}
	g.mu.Unlock()
	g.wake()
}

func (g *game) input(n int, c *client, v protocol.Inputs) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.slots[n]
	if s.client != c || !s.loaded || v.First != s.received+1 {
		return
	}
	s.pace.confirm(v.Seen, g.world.Tick())
	inputs := v.List
	// A client that sends far too much only loses its own inputs.
	if len(s.inputs) > 100 {
		inputs = nil
	}
	s.inputs = append(s.inputs, inputs...)
	s.received += uint32(len(inputs))
}

// next returns the input for this tick. Each tick uses one, so nobody can move faster than the others.
func (s *slot) next() sim.Input {
	if len(s.inputs) == 0 {
		s.low = 0
		if s.idle++; s.idle > holdTicks {
			s.last = sim.Input{}
		}
		return s.last
	}
	s.idle = 0
	s.low = min(s.low, len(s.inputs))
	skip := 0
	if len(s.inputs) > maxLag {
		skip = len(s.inputs) - 3
	}
	// Inputs that always wait are only delay.
	if s.ticks++; s.ticks >= sim.TicksPerSecond {
		if s.low > 2 {
			skip = max(skip, 1)
		}
		s.ticks, s.low = 0, maxLag
	}
	var pressed sim.Buttons // a key that was pressed in a skipped tick still counts
	for _, in := range s.inputs[:skip] {
		pressed |= in.Buttons & (sim.Shoot | sim.Command)
	}
	in := s.inputs[skip]
	in.Buttons |= pressed
	s.inputs = append(s.inputs[:0], s.inputs[skip+1:]...)
	s.used += uint32(skip + 1)
	s.last = in
	return in
}

// waiting reports whether somebody is still loading.
func (g *game) waiting() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, s := range g.slots {
		if s.client != nil && !s.loaded {
			return true
		}
	}
	return false
}

func (g *game) run(loading time.Duration, finished func(crashed bool)) {
	crashed := true
	defer func() {
		if p := recover(); p != nil {
			log.Printf("game stopped: %v\n%s", p, debug.Stack())
		}
		finished(crashed)
	}()
	// The bots of players who take too long play until they are ready.
	limit := time.After(loading)
	for late := false; !late && g.waiting(); {
		select {
		case <-g.stop:
			crashed = false
			return
		case <-limit:
			late = true
		case <-g.ready:
		}
	}
	next := time.Now()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-g.stop:
			crashed = false
			return
		case <-timer.C:
		}
		if behind := time.Since(next); behind > maxBehind*g.tick {
			next = time.Now()
		}
		for !time.Now().Before(next) {
			next = next.Add(g.tick)
			if g.step() {
				crashed = false
				return
			}
		}
		timer.Reset(time.Until(next))
	}
}

// step runs one tick and reports whether the game is over.
func (g *game) step() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	in := make([]sim.Input, len(g.slots))
	for i, s := range g.slots {
		if s.loaded {
			in[i] = s.next()
		} else {
			in[i] = s.bot.Play()
		}
	}
	g.world.Step(in)
	for _, s := range g.slots {
		for _, sound := range g.world.Sounds() {
			if s.loaded && len(s.sounds) < 16 {
				s.sounds = append(s.sounds, sound)
			}
		}
	}
	if g.world.Tick()%ticksPerFrame != 0 && !g.world.Over {
		return false
	}
	g.world.Frame(&g.frame)
	for i, s := range g.slots {
		// The last frame has to arrive. Others may be left out, because the next one makes up for them.
		if !s.loaded || (len(s.client.out) > maxWaiting || !s.pace.ready(g.world.Tick())) && !g.world.Over {
			continue
		}
		s.pace.add(g.world.Tick())
		u := protocol.Update{Frame: g.frame, Own: g.world.Own(i), Ack: s.used}
		u.Frame.Sounds = s.sounds
		s.client.send(websocket.MessageBinary, s.encoder.Encode(&u))
		s.sounds = s.sounds[:0]
	}
	return g.world.Over
}
