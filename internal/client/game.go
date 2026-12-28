// Package client draws the game, plays its audio and reads player input.
package client

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

// Every original level fills one screen of this size. The window can be any
// size; Ebitengine scales the picture and keeps its proportions.
const (
	ScreenWidth  = 1024
	ScreenHeight = 768
)

// Game implements ebiten.Game.
type Game struct{}

func New() *Game { return &Game{} }

func (g *Game) Update() error { return nil }

func (g *Game) Draw(screen *ebiten.Image) {
	ebitenutil.DebugPrintAt(screen, "TRIUMPH ONLINE", ScreenWidth/2-42, ScreenHeight/2-8)
}

func (g *Game) Layout(_, _ int) (int, int) { return ScreenWidth, ScreenHeight }
