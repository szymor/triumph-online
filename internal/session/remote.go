package session

import (
	"errors"
	"math"

	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/sim"
)

const (
	inputsPerMessage = 2
	maxPending       = 250 // inputs without an answer
	minBuffer        = 3   // ticks that the picture is behind the newest frame
	maxBuffer        = 15
	jump             = 30 // pixels per tick. Whatever moves farther was teleported
	correction       = 0.85
)

var errSlot = errors.New("the server sent a strange frame")

type point struct{ x, y float64 }

// Remote is a game on a server. Frames arrive unevenly, so it shows everything a little late and moves
// it smoothly from one frame to the next. Only the player's own commander reacts at once.
type Remote struct {
	slot    int
	send    func([]byte)
	decoder *protocol.Decoder

	updates []*protocol.Update // the one on the screen, and later ones
	fresh   []sim.Sound        // of updates that were reached in this tick
	playing float64            // the tick on the screen
	buffer  float64            // how far that should be behind the newest update
	frame   sim.Frame
	shown   map[uint32]point // positions in the last frame

	predictor *sim.Predictor
	alive     bool        // there is a commander to predict
	body      uint32      // the sprite that is predicted: the commander or their machine
	pending   []sim.Input // that the server has not used yet
	sent      uint32      // the number of the last input in pending
	unsent    int         // how many of them are not sent yet
	off       point       // from the predicted place to the one on the screen. It shrinks quickly
}

// NewRemote prepares to show a game on a server. send gets the packed inputs.
func NewRemote(a *level.Assets, r *sim.Rules, l *level.Level, slot int, send func([]byte)) *Remote {
	return &Remote{slot: slot, send: send, decoder: protocol.NewDecoder(a), predictor: sim.NewPredictor(r, l),
		buffer: minBuffer, shown: map[uint32]point{}}
}

// Ready reports whether there is something to show.
func (r *Remote) Ready() bool { return len(r.updates) > 0 }

func (r *Remote) Frame() *sim.Frame { return &r.frame }

func (r *Remote) Slot() int { return r.slot }

// Here is always one, because a server gives every connection one commander.
func (r *Remote) Here() int { return 1 }

// Receive takes a packed frame from the server.
func (r *Remote) Receive(data []byte) error {
	u, err := r.decoder.Decode(data)
	if err != nil {
		return err
	}
	if r.slot >= len(u.Frame.Players) {
		return errSlot
	}
	first := !r.Ready()
	r.updates = append(r.updates, u)
	r.predict(u)
	if first {
		r.playing = float64(u.Frame.Tick)
		r.show()
	}
	return nil
}

// predict goes on from the server's state with the inputs that it has not seen yet.
func (r *Remote) predict(u *protocol.Update) {
	used := len(r.pending) - int(int32(r.sent-u.Ack))
	r.pending = r.pending[max(0, min(used, len(r.pending))):]
	if !u.Own.Alive {
		r.alive = false
		return
	}
	x, y, _ := r.predictor.Place()
	r.predictor.See(&u.Frame, u.Own)
	for _, in := range r.pending {
		r.predictor.Move(in)
	}
	nx, ny, _ := r.predictor.Place()
	r.off.x += x - nx
	r.off.y += y - ny
	if !r.alive || r.body != u.Own.ID || math.Hypot(r.off.x, r.off.y) > 80 {
		r.off = point{}
	}
	r.alive, r.body = true, u.Own.ID
}

func (r *Remote) Step(inputs ...sim.Input) {
	var in sim.Input
	if len(inputs) > 0 {
		in = inputs[0]
	}
	r.sent++
	r.pending = append(r.pending, in)
	if len(r.pending) > maxPending {
		r.pending = r.pending[1:]
	}
	if r.unsent++; r.unsent >= inputsPerMessage {
		first := r.sent - uint32(r.unsent) + 1
		r.send(protocol.EncodeInputs(first, r.pending[len(r.pending)-r.unsent:]))
		r.unsent = 0
	}
	if r.alive {
		r.predictor.Move(in)
		r.predictor.Animate()
		r.off.x *= correction
		r.off.y *= correction
	}
	if r.Ready() {
		r.advance()
		r.show()
	}
}

// advance moves the clock on by one tick, a little more or less to stay near the newest update.
func (r *Remote) advance() {
	newest := float64(r.updates[len(r.updates)-1].Frame.Tick)
	target := newest - r.buffer
	switch late := target - r.playing; {
	case late > 100:
		r.playing = target
	default:
		r.playing += 1 + max(-0.2, min(late*0.05, 0.5))
	}
	r.buffer = max(minBuffer, r.buffer-0.002)
	if r.playing > newest {
		// Nothing has arrived in time. A larger buffer makes this less likely.
		r.playing = newest
		r.buffer = min(maxBuffer, r.buffer+0.5)
	}
	for len(r.updates) > 1 && float64(r.updates[1].Frame.Tick) <= r.playing {
		r.updates = r.updates[1:]
		r.fresh = append(r.fresh, r.updates[0].Frame.Sounds...)
	}
}

// show builds the frame for the current time.
func (r *Remote) show() {
	u := &r.updates[0].Frame
	sprites := r.frame.Sprites[:0]
	r.frame = *u
	r.frame.Sounds, r.fresh = r.fresh, nil
	later := map[uint32]point{}
	part, ticks := 0.0, 1.0
	if len(r.updates) > 1 {
		next := &r.updates[1].Frame
		ticks = float64(next.Tick - u.Tick)
		part = (r.playing - float64(u.Tick)) / ticks
		for i := range next.Sprites {
			later[next.Sprites[i].ID] = point{next.Sprites[i].X, next.Sprites[i].Y}
		}
	}
	own := uint32(0)
	if r.alive {
		own = r.body
	}
	shown := make(map[uint32]point, len(u.Sprites))
	for _, s := range u.Sprites {
		if p, ok := later[s.ID]; ok && math.Hypot(p.x-s.X, p.y-s.Y) < jump*ticks {
			s.X += (p.x - s.X) * part
			s.Y += (p.y - s.Y) * part
		}
		if s.ID == own && own != 0 {
			s.X, s.Y, s.Image = r.predictor.Place()
			s.X += r.off.x
			s.Y += r.off.y
		}
		s.PrevX, s.PrevY = s.X, s.Y
		if p, ok := r.shown[s.ID]; ok && math.Hypot(p.x-s.X, p.y-s.Y) < 2*jump {
			s.PrevX, s.PrevY = p.x, p.y
		}
		shown[s.ID] = point{s.X, s.Y}
		sprites = append(sprites, s)
	}
	r.frame.Sprites, r.shown = sprites, shown
}
