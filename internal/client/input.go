package client

import (
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/szymor/triumph-online/internal/sim"
)

// readInputs collects what everybody at this computer does. With the mouse, a commander aims at the pointer.
func (g *Game) readInputs() []sim.Input {
	all := g.playing()
	in := make([]sim.Input, len(all))
	for n := range all {
		in[n] = all[n].read(ebiten.IsKeyPressed, &pads, len(all) == 1)
	}
	n := g.mouseUser()
	if n < 0 {
		return in
	}
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		in[n].Buttons |= sim.Shoot
	}
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight) {
		in[n].Buttons |= sim.Command
	}
	f := g.game.Frame()
	if s := f.Body(g.game.Slot() + n); s != nil {
		mx, my := ebiten.CursorPosition()
		in[n].Aim = aim(float64(mx-PanelWidth)-s.X, float64(my)-s.Y)
	}
	return in
}

// orderButton names what a player at this computer gives orders with.
func (g *Game) orderButton(n int) string {
	c := &g.playing()[n]
	if c.Device.gamepad() >= 0 {
		name, _, _ := strings.Cut(padButtonName(c.Pad[giveOrders]), " (")
		return name
	}
	return keyName(c.Keys[giveOrders])
}

// aim turns an offset from the commander into the value for sim.Input.Aim.
func aim(dx, dy float64) uint8 {
	if math.Hypot(dx, dy) < 8 {
		return 0
	}
	return uint8(int(math.Round(math.Atan2(-dy, dx)*16/math.Pi))&31) + 1
}

// The menus work with every keyboard, mouse and gamepad, whoever plays with them.

// repeats turns the time for which something has been held into a first push, and then more of them.
func repeats(held int) bool { return held == 1 || held > 20 && held%2 == 0 }

// repeating also notices a key that is already up again, as a quick tap can be shorter than a tick.
func repeating(k ebiten.Key) bool {
	return inpututil.IsKeyJustPressed(k) || repeats(inpututil.KeyPressDuration(k))
}

// steered reports a step in a menu. a is one of the four directions.
func steered(a action) bool {
	arrows := [...]ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyArrowDown, ebiten.KeyArrowLeft, ebiten.KeyArrowRight}
	letters := [...]ebiten.Key{ebiten.KeyW, ebiten.KeyS, ebiten.KeyA, ebiten.KeyD}
	return repeating(arrows[a]) || repeating(letters[a]) || pads.repeating(a)
}

func accepted() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeySpace) || inpututil.IsKeyJustPressed(ebiten.KeyEnter) ||
		pads.pressed(ebiten.StandardGamepadButtonRightBottom)
}

func escaped() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyEscape) || pads.pressed(ebiten.StandardGamepadButtonRightRight)
}

func started() bool { return pads.pressed(ebiten.StandardGamepadButtonCenterRight) }

func confirmed() bool {
	return accepted() || started() || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
}

func anyKey() bool {
	return len(inpututil.AppendJustPressedKeys(nil)) > 0 || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) ||
		pads.anyPressed()
}

// continueKey is what ends the finale. It should not be a key that somebody still fires with.
func (g *Game) continueKey() ebiten.Key {
	if !g.free(ebiten.KeySpace) && g.free(ebiten.KeyEnter) {
		return ebiten.KeyEnter
	}
	return ebiten.KeySpace
}

func (g *Game) continued() bool {
	enter := g.free(ebiten.KeyEnter) && inpututil.IsKeyJustPressed(ebiten.KeyEnter)
	return enter || inpututil.IsKeyJustPressed(g.continueKey()) || started() || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
}
