package sim

import (
	"slices"

	"github.com/szymor/triumph-online/internal/level"
)

// Frame is everything a player can see and hear at one moment. The client draws frames and does not
// know whether they come from a game on the same computer or from a server.
type Frame struct {
	Tick        int
	Mode        Mode
	Phase       Phase
	Over        bool
	Winner      int8 // the team that won in Versus, or -1
	SuddenDeath bool
	Wave        int
	Bugs        int
	Score       Score
	Players     []PlayerFrame
	Teams       [MaxPlayers]TeamFrame
	Sprites     []Sprite // in drawing order
	Sounds      []Sound
}

// PlayerFrame is what a frame shows about a commander.
type PlayerFrame struct {
	Team      int8
	Grenades  uint8
	Bubble    Bubble
	Commander uint32 // the ID of the sprite, or 0 while the commander is dead
	Suit      uint32
	Ride      uint32 // the machine that the commander is in. Only that is shown then
	Reach     uint32 // the machine that the commander could get into now
	Armour    uint8  // what the machine can still take
}

type TeamFrame struct {
	Stats
	Troops, Reserves int
	Alive            bool
}

// Frame fills in a frame. It reuses the frame's memory.
func (w *World) Frame(f *Frame) {
	*f = Frame{Tick: w.tick, Mode: w.cfg.Mode, Phase: w.Phase, Over: w.Over, Winner: w.Winner, SuddenDeath: w.SuddenDeath(),
		Wave: w.Wave, Bugs: w.Bugs(), Score: w.Score, Players: f.Players[:0], Sprites: w.Sprites(f.Sprites[:0]),
		Sounds: append(f.Sounds[:0], w.sounds...)}
	for i := range w.Players {
		p := &w.Players[i]
		v := PlayerFrame{Team: p.Team, Grenades: uint8(p.Grenades), Bubble: p.Bubble}
		if p.commander != nil {
			v.Commander = p.commander.ID
			if p.ride != nil {
				v.Ride, v.Armour = p.ride.ID, armour(p.ride)
			} else if o := w.inReach(p.commander); o != nil && p.Bubble != Asking {
				v.Reach = o.ID
			}
		}
		if p.suit != nil {
			v.Suit = p.suit.ID
		}
		f.Players = append(f.Players, v)
	}
	for t := range f.Teams {
		team := int8(t)
		f.Teams[t] = TeamFrame{w.Stats[t], w.troopsOf(team), w.Reserves(team), !w.versus || w.alive(team)}
	}
}

// Result returns how the game went for one player.
func (f *Frame) Result(player int) Phase {
	if f.Mode == Versus && f.Phase == Won && f.Players[player].Team != f.Winner {
		return Lost
	}
	return f.Phase
}

// Team returns the state of a player's team.
func (f *Frame) Team(player int) *TeamFrame { return &f.Teams[f.Players[player].Team] }

// Find returns the sprite with an ID, or nil.
func (f *Frame) Find(id uint32) *Sprite {
	if id == 0 {
		return nil
	}
	for i := range f.Sprites {
		if f.Sprites[i].ID == id {
			return &f.Sprites[i]
		}
	}
	return nil
}

// Body returns the sprite that a player moves: the commander or the machine around them. It is nil
// while the commander is dead.
func (f *Frame) Body(player int) *Sprite {
	if p := &f.Players[player]; p.Ride == 0 {
		return f.Find(p.Commander)
	} else {
		return f.Find(p.Ride)
	}
}

// Own is the exact state of a player's own commander, or of the machine around them, from which the client can go on by itself.
type Own struct {
	Alive        bool
	Kind         Kind   // Commander, Tank or Cannon
	ID           uint32 // of the sprite
	X, Y         int32  // fixed point
	Speed        int32
	Heading, Dir uint8
}

func (w *World) Own(player int) Own {
	e := w.Players[player].body()
	if e == nil {
		return Own{}
	}
	return Own{true, e.Kind, e.ID, e.x, e.y, e.speed, e.heading, e.Dir}
}

// Predictor moves a player's own commander before the server has answered. It follows the same rules,
// with walls and obstacles as they were in the latest frame.
type Predictor struct {
	w     *World
	e     *Entity
	walls []uint32 // the barriers in the mask
}

func NewPredictor(r *Rules, l *level.Level) *Predictor {
	solid := l.Solid.Clone()
	w := &World{level: l, solid: &solid}
	for _, k := range [...]Kind{Commander, Tank, Cannon, Suit} {
		w.defs[k] = r.defs[objectNames[k]]
	}
	return &Predictor{w: w, e: &Entity{Kind: Commander, def: w.defs[Commander]}}
}

// See takes over walls and obstacles from a frame, and the state that the server sent with it.
func (p *Predictor) See(f *Frame, o Own) {
	p.set(o)
	for k := range p.w.units {
		p.w.units[k] = p.w.units[k][:0]
	}
	var walls []uint32
	for i := range f.Sprites {
		s := &f.Sprites[i]
		switch {
		case !s.Solid, s.ID == o.ID:
		case slices.Contains(barriers[:], s.Kind):
			walls = append(walls, s.ID)
		default:
			p.w.units[s.Kind] = append(p.w.units[s.Kind], &Entity{Kind: s.Kind, picture: s.Image, x: int32(s.X * one),
				y: int32(s.Y * one)})
		}
	}
	if slices.Equal(walls, p.walls) {
		return
	}
	p.walls = walls
	p.w.solid.CopyFrom(&p.w.level.Solid)
	for _, id := range walls {
		s := f.Find(id)
		p.w.solid.Stamp(&s.Image.Mask, int(s.X)-s.Image.HotX, int(s.Y)-s.Image.HotY)
	}
}

func (p *Predictor) set(o Own) {
	if o.Kind != p.e.Kind {
		p.e = &Entity{Kind: o.Kind, def: p.w.defs[o.Kind]}
		if o.Kind == Cannon {
			p.e.play(standing)
		}
	}
	p.e.x, p.e.y, p.e.speed, p.e.heading, p.e.Dir = o.X, o.Y, o.Speed, o.Heading, o.Dir
}

// Move applies one tick of input.
func (p *Predictor) Move(in Input) { p.w.lead(p.e, in) }

// Animate advances the commander's animation by one tick.
func (p *Predictor) Animate() { p.w.animate(p.e) }

// Place returns where the commander is, and its picture.
func (p *Predictor) Place() (x, y float64, i *level.Image) {
	return float64(p.e.x) / one, float64(p.e.y) / one, p.w.image(p.e)
}

// Suit turns a picture of the commander's armour to where the commander looks.
func (p *Predictor) Suit(i *level.Image) *level.Image {
	a := p.w.defs[Suit].anims[stopped]
	for _, s := range a {
		if n := slices.Index(s.Images, i); n >= 0 {
			return a[p.e.Dir].Images[n]
		}
	}
	return i
}
