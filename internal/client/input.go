package client

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/szymor/triumph-online/internal/sim"
)

// The keys of player 1 in the original. The arrow keys work too.
var keys = map[ebiten.Key]sim.Buttons{
	ebiten.KeyW: sim.Up, ebiten.KeyS: sim.Down, ebiten.KeyA: sim.Left, ebiten.KeyD: sim.Right,
	ebiten.KeyArrowUp: sim.Up, ebiten.KeyArrowDown: sim.Down,
	ebiten.KeyArrowLeft: sim.Left, ebiten.KeyArrowRight: sim.Right,
	ebiten.KeyV: sim.Shoot, ebiten.KeyB: sim.Command, ebiten.KeyG: sim.Shoot | sim.Command,
}

// readInput collects what the player does. With the mouse, the commander aims at the pointer.
func (g *Game) readInput() sim.Input {
	var in sim.Input
	for key, b := range keys {
		if ebiten.IsKeyPressed(key) {
			in.Buttons |= b
		}
	}
	if !g.settings.Mouse {
		return in
	}
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		in.Buttons |= sim.Shoot
	}
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight) {
		in.Buttons |= sim.Command
	}
	f := g.game.Frame()
	if s := f.Find(f.Players[g.game.Slot()].Commander); s != nil {
		mx, my := ebiten.CursorPosition()
		in.Aim = aim(float64(mx-PanelWidth)-s.X, float64(my)-s.Y)
	}
	return in
}

// aim turns an offset from the commander into the value for sim.Input.Aim.
func aim(dx, dy float64) uint8 {
	if math.Hypot(dx, dy) < 8 {
		return 0
	}
	return uint8(int(math.Round(math.Atan2(-dy, dx)*16/math.Pi))&31) + 1
}
