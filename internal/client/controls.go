package client

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/szymor/triumph-online/internal/sim"
)

// device is what a player holds. Only one player can have the mouse, or the same gamepad.
type device int

const (
	keyboard device = iota
	keyboardAndMouse
	firstGamepad // and the others after it

	devices = int(firstGamepad) + sim.MaxPlayers
)

// gamepad returns the number of the gamepad, or -1.
func (d device) gamepad() int { return max(-1, int(d-firstGamepad)) }

func (d device) String() string {
	switch n := d.gamepad(); {
	case d == keyboard:
		return "Keyboard"
	case d == keyboardAndMouse:
		return "Keyboard and mouse"
	case !pads[n].connected:
		return fmt.Sprintf("Gamepad %d (not connected)", n+1)
	default:
		return fmt.Sprintf("Gamepad %d", n+1)
	}
}

// action is something that has a key.
type action int

const (
	moveUp action = iota
	moveDown
	moveLeft
	moveRight
	fire
	giveOrders
	throw

	actions = int(throw) + 1
)

var actionNames = [actions]string{"Up", "Down", "Left", "Right", "Fire", "Give orders", "Throw a grenade"}

// buttons are what the rules know. The original throws with both buttons, so the third one is only a shortcut.
var buttons = [actions]sim.Buttons{sim.Up, sim.Down, sim.Left, sim.Right, sim.Shoot, sim.Command, sim.Shoot | sim.Command}

// controls are how one player plays. The keys and the buttons of a gamepad are kept side by side, so that a player
// can go from one to the other and back.
type controls struct {
	Device   device
	Keys     [actions]ebiten.Key
	Pad      [actions]ebiten.StandardGamepadButton // The first four are not used: the stick and the D-pad move.
	StickAim bool                                  // with the right stick
}

var defaultPad = [actions]ebiten.StandardGamepadButton{fire: ebiten.StandardGamepadButtonFrontBottomRight,
	giveOrders: ebiten.StandardGamepadButtonFrontBottomLeft, throw: ebiten.StandardGamepadButtonFrontTopRight}

// defaultControls are the original's for the first three players. It had no key only for grenades. Its fourth player had the
// same keys as the first one.
func defaultControls() [sim.MaxPlayers]controls {
	c := [sim.MaxPlayers]controls{
		{Keys: [actions]ebiten.Key{ebiten.KeyW, ebiten.KeyS, ebiten.KeyA, ebiten.KeyD, ebiten.KeyV, ebiten.KeyB, ebiten.KeyG}},
		{Keys: [actions]ebiten.Key{ebiten.KeyO, ebiten.KeyL, ebiten.KeyK, ebiten.KeySemicolon, ebiten.KeyEnter,
			ebiten.KeyShiftRight, ebiten.KeyP}},
		{Keys: [actions]ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyArrowDown, ebiten.KeyArrowLeft, ebiten.KeyArrowRight,
			ebiten.KeyNumpadMultiply, ebiten.KeyNumpadSubtract, ebiten.KeyNumpadAdd}},
		{Device: firstGamepad, Keys: [actions]ebiten.Key{ebiten.KeyNumpad8, ebiten.KeyNumpad5, ebiten.KeyNumpad4,
			ebiten.KeyNumpad6, ebiten.KeyNumpad0, ebiten.KeyNumpadDecimal, ebiten.KeyNumpad9}},
	}
	for n := range c {
		c[n].Pad, c[n].StickAim = defaultPad, true
	}
	return c
}

// valid reports whether controls that were read from a file make sense.
func (c *controls) valid() bool {
	return c.Device >= 0 && int(c.Device) < devices &&
		!slices.ContainsFunc(c.Keys[:], func(k ebiten.Key) bool { return k < 0 || k > ebiten.KeyMax || reserved(k) }) &&
		!slices.ContainsFunc(c.Pad[fire:], func(b ebiten.StandardGamepadButton) bool {
			return b < 0 || b > ebiten.StandardGamepadButtonMax || reservedButton(b)
		})
}

// reserved keys always do the same.
func reserved(k ebiten.Key) bool {
	return k == ebiten.KeyEscape || k == ebiten.KeyF3 || k == ebiten.KeyF11
}

func reservedButton(b ebiten.StandardGamepadButton) bool {
	return b == ebiten.StandardGamepadButtonCenterRight || b == ebiten.StandardGamepadButtonCenterCenter
}

// typing reports whether the player uses the keys. Somebody who plays alone can always use them.
func (c *controls) typing(alone bool) bool { return alone || c.Device.gamepad() < 0 }

var arrows = [...]ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyArrowDown, ebiten.KeyArrowLeft, ebiten.KeyArrowRight}

// read collects what a player does, except with the mouse. The arrow keys move somebody who plays alone, too.
func (c *controls) read(down func(ebiten.Key) bool, pads *padSet, alone bool) sim.Input {
	var in sim.Input
	if c.typing(alone) {
		for a, k := range c.Keys {
			if down(k) {
				in.Buttons |= buttons[a]
			}
		}
		for a, k := range arrows {
			if alone && down(k) && !slices.Contains(c.Keys[:], k) {
				in.Buttons |= buttons[a]
			}
		}
	}
	n := c.Device.gamepad()
	if n < 0 || !pads[n].connected {
		return in
	}
	p := &pads[n]
	in.Buttons |= p.heading()
	for a := fire; int(a) < actions; a++ {
		if p.held[c.Pad[a]] > 0 {
			in.Buttons |= buttons[a]
		}
	}
	if c.StickAim {
		in.Aim = p.aim()
	}
	return in
}

// playing returns the controls of everybody at this computer. Only one of them can play online.
func (g *Game) playing() []controls {
	if g.net != nil {
		return g.settings.Controls[:1]
	}
	return g.settings.Controls[:g.settings.Players]
}

// mouseUser returns the player who has the mouse, or -1.
func (g *Game) mouseUser() int {
	return slices.IndexFunc(g.playing(), func(c controls) bool { return c.Device == keyboardAndMouse })
}

// give hands a device to a player. Whoever had it before gets another one.
func (s *settings) give(player int, d device) {
	s.Controls[player].Device = d
	for n := range s.Controls {
		c := &s.Controls[n]
		if n == player || c.Device != d || d == keyboard {
			continue
		}
		if c.Device = keyboard; d.gamepad() < 0 {
			continue
		}
		for other := firstGamepad; int(other) < devices; other++ {
			if !slices.ContainsFunc(s.Controls[:], func(c controls) bool { return c.Device == other }) {
				c.Device = other
				break
			}
		}
	}
}

// toggleMouse takes the mouse away, or gives it to the first player who uses the keyboard.
func (g *Game) toggleMouse() {
	n, d := g.mouseUser(), keyboard
	if n < 0 {
		n, d = slices.IndexFunc(g.playing(), func(c controls) bool { return c.Device == keyboard }), keyboardAndMouse
	}
	if n >= 0 {
		g.settings.give(n, d)
	}
}

// free reports whether nobody plays with a key. Then it can be a shortcut.
func (g *Game) free(k ebiten.Key) bool {
	all := g.playing()
	return !slices.ContainsFunc(all, func(c controls) bool { return c.typing(len(all) == 1) && slices.Contains(c.Keys[:], k) })
}

// chatKey returns the key that opens the chat during a battle. Players at the same computer can simply talk.
func (g *Game) chatKey() (ebiten.Key, bool) {
	if len(g.playing()) > 1 {
		return 0, false
	}
	for _, k := range [...]ebiten.Key{ebiten.KeyEnter, ebiten.KeyT, ebiten.KeyTab} {
		if g.free(k) {
			return k, true
		}
	}
	return 0, false
}

// missing returns the first player whose gamepad is not connected, or -1.
func (g *Game) missing() int {
	return slices.IndexFunc(g.playing(), func(c controls) bool {
		n := c.Device.gamepad()
		return n >= 0 && !pads[n].connected
	})
}

// clashes describes keys that have more than one meaning.
func (g *Game) clashes() []string {
	type use struct {
		player int
		action action
	}
	all := g.playing()
	uses := map[ebiten.Key][]use{}
	var order []ebiten.Key
	var out []string
	for n, c := range all {
		if c.typing(len(all) == 1) {
			for a, k := range c.Keys {
				if uses[k] == nil {
					order = append(order, k)
				}
				uses[k] = append(uses[k], use{n, action(a)})
			}
		}
		if c.Device.gamepad() < 0 {
			continue
		}
		for a := fire; int(a) < actions; a++ {
			for b := a + 1; int(b) < actions; b++ {
				if c.Pad[a] == c.Pad[b] {
					out = append(out, fmt.Sprintf("%s: player %d uses it twice.", padButtonName(c.Pad[a]), n+1))
				}
			}
		}
	}
	for _, k := range order {
		u := uses[k]
		switch {
		case len(u) < 2:
		case u[0].player == u[1].player:
			out = append(out, fmt.Sprintf("%s: player %d uses it twice.", keyName(k), u[0].player+1))
		default:
			out = append(out, fmt.Sprintf("%s: players %d and %d use it.", keyName(k), u[0].player+1, u[1].player+1))
		}
	}
	return out
}

var keyNames = map[ebiten.Key]string{ebiten.KeyArrowUp: "Up arrow", ebiten.KeyArrowDown: "Down arrow",
	ebiten.KeyArrowLeft: "Left arrow", ebiten.KeyArrowRight: "Right arrow", ebiten.KeySemicolon: ";", ebiten.KeyQuote: "'",
	ebiten.KeyComma: ",", ebiten.KeyPeriod: ".", ebiten.KeySlash: "/", ebiten.KeyBackslash: "\\", ebiten.KeyMinus: "-",
	ebiten.KeyEqual: "=", ebiten.KeyBracketLeft: "[", ebiten.KeyBracketRight: "]", ebiten.KeyBackquote: "`",
	ebiten.KeyNumpadMultiply: "Numpad *", ebiten.KeyNumpadSubtract: "Numpad -", ebiten.KeyNumpadAdd: "Numpad +",
	ebiten.KeyNumpadDivide: "Numpad /", ebiten.KeyNumpadDecimal: "Numpad .", ebiten.KeyShiftLeft: "Left Shift",
	ebiten.KeyShiftRight: "Right Shift", ebiten.KeyControlLeft: "Left Ctrl", ebiten.KeyControlRight: "Right Ctrl",
	ebiten.KeyAltLeft: "Left Alt", ebiten.KeyAltRight: "Right Alt"}

// keyName returns what is written on a key, on a keyboard with the American layout.
func keyName(k ebiten.Key) string {
	if s := keyNames[k]; s != "" {
		return s
	}
	var out strings.Builder
	for i, r := range strings.TrimPrefix(k.String(), "Digit") {
		if i > 1 && (unicode.IsUpper(r) || unicode.IsDigit(r)) {
			out.WriteByte(' ')
		}
		out.WriteRune(r)
	}
	return out.String()
}

// padButtonName names a button by its place, because gamepads have different letters on them.
func padButtonName(b ebiten.StandardGamepadButton) string {
	return [...]string{"Lower button (A, cross)", "Right button (B, circle)", "Left button (X, square)", "Upper button (Y, triangle)",
		"Left shoulder", "Right shoulder", "Left trigger", "Right trigger", "Back", "Start", "Left stick pressed",
		"Right stick pressed", "D-pad up", "D-pad down", "D-pad left", "D-pad right", "Home"}[b]
}
