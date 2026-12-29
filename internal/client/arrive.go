package client

import (
	"image"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/szymor/triumph-online/internal/sim"
)

// A new page does not appear at once. Its contents fade in, but the menu already works.
const pageFade = 0.22 // seconds

// pages are the screens with the planet behind them, which stays when one follows another.
var pages = map[screen]bool{optioned: true, planned: true, arranged: true, helped: true, aboutShown: true, tuned: true,
	lobbied: true, roomed: true, waited: true, prompted: true}

// follow notices when another screen has opened.
func (g *Game) follow() {
	if g.screen != g.seen {
		g.before, g.seen, g.entered = g.seen, g.screen, 0
		return
	}
	g.entered++
}

// arrived returns the seconds since the screen has opened.
func (g *Game) arrived() float64 {
	return float64(g.entered)/sim.TicksPerSecond + min(1.0/sim.TicksPerSecond, time.Since(g.updated).Seconds())
}

// fadeIn covers what has just opened, less and less.
func (g *Game) fadeIn(dst *ebiten.Image) {
	left := 1 - part(g.arrived(), 0, pageFade)
	if left == 0 || g.screen != g.seen {
		return
	}
	switch {
	case pages[g.screen] && pages[g.before]:
		g.blank()
		g.space(g.layer, orbit, seconds())
		g.piece(dst, g.layer.Bounds(), 0, left)
	case pages[g.screen], g.screen == titled && g.before != starting:
		vector.FillRect(dst, 0, 0, ScreenWidth, ScreenHeight, faded(color.RGBA{A: 255}, left), false)
	}
}

// blank prepares an empty picture for something that is drawn half transparent.
func (g *Game) blank() {
	if g.layer == nil {
		g.layer = ebiten.NewImage(ScreenWidth, ScreenHeight)
	}
	g.layer.Clear()
}

// drawArriving draws the menu of the title, whose lines come in one after another.
func (g *Game) drawArriving(dst *ebiten.Image, m *menu) {
	const each, late = 0.25, 0.035
	t := g.arrived()
	if g.screen != g.seen || t > each+late*float64(len(m.items)) {
		g.drawMenu(dst, m)
		return
	}
	g.blank()
	g.drawMenu(g.layer, m)
	for n := range m.items {
		r, at := m.rect(n), late*float64(n)
		p := part(t, at, at+each)
		g.piece(dst, image.Rect(0, r.Min.Y, m.left+m.width, r.Max.Y), -40*(1-ease(p)), p)
	}
}
