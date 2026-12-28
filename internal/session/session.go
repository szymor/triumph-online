// Package session runs games for the client: on the same computer, or on a server.
package session

import (
	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/sim"
)

// Game is a running game. The client calls Step once per tick and draws the frame.
type Game interface {
	Step(in ...sim.Input) // of the players at this computer
	Frame() *sim.Frame
	Slot() int // the number of the first of them in the frame. The others follow
	Here() int // how many there are
}

// Local is a game on this computer. The people come first and bots play the others.
type Local struct {
	world  *sim.World
	people int
	bots   []*sim.Bot
	inputs []sim.Input
	frame  sim.Frame
}

func NewLocal(r *sim.Rules, l *level.Level, c sim.Config, people int) *Local {
	people = min(max(people, 1), c.Players)
	g := &Local{world: sim.New(r, l, c), people: people, inputs: make([]sim.Input, c.Players)}
	for n := people; n < c.Players; n++ {
		g.bots = append(g.bots, sim.NewBot(g.world, n))
	}
	g.world.Frame(&g.frame)
	return g
}

func (g *Local) Step(in ...sim.Input) {
	clear(g.inputs)
	copy(g.inputs[:g.people], in)
	for i, b := range g.bots {
		g.inputs[g.people+i] = b.Play()
	}
	g.world.Step(g.inputs)
	g.world.Frame(&g.frame)
}

func (g *Local) Frame() *sim.Frame { return &g.frame }

func (g *Local) Slot() int { return 0 }

func (g *Local) Here() int { return g.people }
