package client

import (
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/szymor/triumph-online/internal/sim"
)

const padButtons = int(ebiten.StandardGamepadButtonMax) + 1

// stickMoves is how far a stick has to be pushed to count. Worn sticks do not return to the exact middle.
const stickMoves = 0.4

// pad is the state of one gamepad.
type pad struct {
	connected bool
	id        ebiten.GamepadID
	model     string

	held       [padButtons]int // for how many ticks
	towards    [4]int          // the same for up, down, left and right, on the stick or the D-pad
	move, look [2]float64      // the sticks
}

// padSet has a fixed place for every gamepad, so that players keep theirs when another one is unplugged.
type padSet [sim.MaxPlayers]pad

// pads are the gamepads of this computer. Like the keyboard, they exist once.
var pads padSet

func (s *padSet) update() {
	s.place(ebiten.AppendGamepadIDs(nil), ebiten.GamepadSDLID)
	for i := range s {
		if p := &s[i]; p.connected {
			p.poll()
		}
	}
}

// place gives new gamepads a free place. One that comes back gets its old place.
func (s *padSet) place(ids []ebiten.GamepadID, model func(ebiten.GamepadID) string) {
	for i := range s {
		if p := &s[i]; p.connected && !slices.Contains(ids, p.id) {
			*p = pad{model: p.model}
		}
	}
	for _, id := range ids {
		if slices.ContainsFunc(s[:], func(p pad) bool { return p.connected && p.id == id }) {
			continue
		}
		name := model(id)
		at := slices.IndexFunc(s[:], func(p pad) bool { return !p.connected && p.model != "" && p.model == name })
		if at < 0 {
			at = slices.IndexFunc(s[:], func(p pad) bool { return !p.connected && p.model == "" })
		}
		if at < 0 {
			at = slices.IndexFunc(s[:], func(p pad) bool { return !p.connected })
		}
		if at >= 0 {
			s[at] = pad{connected: true, id: id, model: name}
		}
	}
}

// poll reads the gamepad. If nobody knows its layout, the buttons are numbered in their own order, and only the first stick
// is used, because the others could be anything.
func (p *pad) poll() {
	var down [padButtons]bool
	if ebiten.IsStandardGamepadLayoutAvailable(p.id) {
		for b := range down {
			down[b] = ebiten.IsStandardGamepadButtonPressed(p.id, ebiten.StandardGamepadButton(b))
		}
		axis := func(a ebiten.StandardGamepadAxis) float64 { return ebiten.StandardGamepadAxisValue(p.id, a) }
		p.move = [2]float64{axis(ebiten.StandardGamepadAxisLeftStickHorizontal), axis(ebiten.StandardGamepadAxisLeftStickVertical)}
		p.look = [2]float64{axis(ebiten.StandardGamepadAxisRightStickHorizontal), axis(ebiten.StandardGamepadAxisRightStickVertical)}
	} else {
		for b := range min(padButtons, ebiten.GamepadButtonCount(p.id)) {
			down[b] = ebiten.IsGamepadButtonPressed(p.id, ebiten.GamepadButton(b))
		}
		if ebiten.GamepadAxisCount(p.id) >= 2 {
			p.move = [2]float64{ebiten.GamepadAxisValue(p.id, 0), ebiten.GamepadAxisValue(p.id, 1)}
		}
	}
	p.count(down)
}

// count notes for how long everything has been held.
func (p *pad) count(down [padButtons]bool) {
	hold := func(n *int, down bool) {
		if *n++; !down {
			*n = 0
		}
	}
	for b := range down {
		hold(&p.held[b], down[b])
	}
	h := p.heading()
	for i := range p.towards {
		hold(&p.towards[i], h&buttons[i] != 0)
	}
}

// heading is where the player wants to walk: one of eight directions.
func (p *pad) heading() sim.Buttons {
	var h sim.Buttons
	for i, b := range [...]ebiten.StandardGamepadButton{ebiten.StandardGamepadButtonLeftTop, ebiten.StandardGamepadButtonLeftBottom,
		ebiten.StandardGamepadButtonLeftLeft, ebiten.StandardGamepadButtonLeftRight} {
		if p.held[b] > 0 {
			h |= buttons[i]
		}
	}
	x, y := p.move[0], p.move[1]
	size := math.Hypot(x, y)
	if h != 0 || size < stickMoves {
		return h
	}
	edge := size * math.Sin(math.Pi/8)
	switch {
	case x < -edge:
		h |= sim.Left
	case x > edge:
		h |= sim.Right
	}
	switch {
	case y < -edge:
		h |= sim.Up
	case y > edge:
		h |= sim.Down
	}
	return h
}

// aim returns where the right stick points, as a value for sim.Input.Aim.
func (p *pad) aim() uint8 {
	if math.Hypot(p.look[0], p.look[1]) < stickMoves {
		return 0
	}
	return aim(p.look[0]*100, p.look[1]*100)
}

// pressed reports whether a button of any gamepad went down in this tick.
func (s *padSet) pressed(b ebiten.StandardGamepadButton) bool {
	return slices.ContainsFunc(s[:], func(p pad) bool { return p.held[b] == 1 })
}

func (s *padSet) anyPressed() bool {
	return slices.ContainsFunc(s[:], func(p pad) bool { return slices.Contains(p.held[:], 1) })
}

// repeating is for menus: it reports a push, and then more of them while it lasts.
func (s *padSet) repeating(a action) bool {
	return slices.ContainsFunc(s[:], func(p pad) bool { return repeats(p.towards[a]) })
}
