// Package session runs games for the client: on the same computer, or on a server.
package session

import (
	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/sim"
)

// Game is a running game. The client calls Step once per tick and draws the frame.
type Game interface {
	Step(in sim.Input)
	Frame() *sim.Frame
	Slot() int // the player's own number in the frame
}

// Local is a game on this computer. The player comes first and bots play the others.
type Local struct {
	world  *sim.World
	bots   []*sim.Bot
	inputs []sim.Input
	frame  sim.Frame
}

func NewLocal(r *sim.Rules, l *level.Level, c sim.Config) *Local {
	g := &Local{world: sim.New(r, l, c), inputs: make([]sim.Input, c.Players)}
	for n := 1; n < c.Players; n++ {
		g.bots = append(g.bots, sim.NewBot(g.world, n))
	}
	g.world.Frame(&g.frame)
	return g
}

func (g *Local) Step(in sim.Input) {
	g.inputs[0] = in
	for i, b := range g.bots {
		g.inputs[i+1] = b.Play()
	}
	g.world.Step(g.inputs)
	g.world.Frame(&g.frame)
}

func (g *Local) Frame() *sim.Frame { return &g.frame }

func (g *Local) Slot() int { return 0 }
