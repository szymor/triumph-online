package client

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/szymor/triumph-online/internal/sim"
)

// The panels stand left and right of the battlefield and show what the original wrote over it.

const (
	panelEdge   = 16
	panelInside = PanelWidth - 2*panelEdge
)

// column writes the parts of a panel below each other.
type column struct {
	g    *Game
	dst  *ebiten.Image
	x, y float64
}

func (c *column) label(s string) {
	pen(c.dst, s, c.g.text.small, c.x, c.y, text.AlignStart, orbit.label)
	c.y += 22
}

func (c *column) number(s string, colour color.RGBA) {
	pen(c.dst, s, c.g.text.number, c.x, c.y, text.AlignStart, colour)
	c.y += 62
}

func (c *column) lines(s string, colour color.RGBA) {
	face := c.g.text.small
	for _, l := range wrapped(s, panelInside, func(s string) float64 { return text.Advance(s, face) }) {
		pen(c.dst, l.text, face, c.x, c.y, text.AlignStart, colour)
		c.y += 20
	}
}

func (c *column) row(label, value string, colour color.RGBA) {
	pen(c.dst, label, c.g.text.small, c.x, c.y, text.AlignStart, colour)
	pen(c.dst, value, c.g.text.small, c.x+panelInside, c.y, text.AlignEnd, white)
	c.y += 24
}

func (c *column) line() {
	vector.FillRect(c.dst, float32(c.x), float32(c.y), panelInside, 1, faded(orbit.bottom, 0.5), false)
	c.y += 16
}

// drawPanels draws both panels. push is how far they have moved out of the screen.
func (g *Game) drawPanels(dst *ebiten.Image, push float64) {
	left, right := -push, ScreenWidth-PanelWidth+push
	// The level goes on behind them, dark and out of focus.
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	const scale = float64(ScreenWidth) / (FieldWidth / 2)
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(0, (ScreenHeight-FieldHeight/2*scale)/2)
	op.ColorScale.Scale(0.17, 0.2, 0.26, 1)
	dst.DrawImage(g.preview(g.level.Number), op)
	vector.FillRect(dst, float32(left+PanelWidth-3), 0, 3, ScreenHeight, orbit.bottom, false)
	vector.FillRect(dst, float32(right), 0, 3, ScreenHeight, orbit.bottom, false)

	f := g.game.Frame()
	c := &column{g, dst, left + panelEdge, 22}
	if f.Mode == sim.Campaign {
		c.label(fmt.Sprintf("MISSION %d", g.level.Number))
	} else {
		c.label(strings.ToUpper(modeNames[f.Mode]))
	}
	c.lines(g.level.Name, white)
	c.y += 12
	c.line()
	rivals := g.rivals()
	if !rivals { // otherwise, the armies on the right tell it
		c.label("TROOPS")
		c.number(sprint(f.Team(g.game.Slot()).Troops), white)
		if r := f.Team(g.game.Slot()).Reserves; r > 0 && f.Mode == sim.Campaign {
			c.y -= 10
			squads := "squads"
			if r == 1 {
				squads = "squad"
			}
			c.lines(fmt.Sprintf("+%d %s in reserve", r, squads), grey)
			c.y += 8
		}
		c.line()
	}
	c.label("COMMANDERS")
	c.y += 4
	for n := range f.Players {
		g.drawCommander(c, n)
	}

	c = &column{g, dst, right + panelEdge, 22}
	c.label("TIME")
	s := f.Tick / sim.TicksPerSecond
	clock := fmt.Sprintf("%d:%02d", s/60, s%60)
	if s >= 3600 {
		clock = fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	c.number(clock, white)
	c.line()
	switch f.Mode {
	case sim.Campaign:
		c.label("OBJECTIVES")
		c.y += 2
		for _, s := range goals(g.orders) {
			c.lines(sentences(s), white)
			c.y += 8
		}
		c.y += 4
		c.line()
	case sim.Survival:
		c.label("WAVE")
		c.number(sprint(f.Wave), yellow)
		c.line()
	case sim.Versus:
		c.label("ARMIES")
		c.y += 4
		for t, team := range teams {
			if !g.plays(t) {
				continue
			}
			c.row(team.name, sprint(f.Teams[t].Troops), team.colour)
			if r := f.Teams[t].Reserves; r > 0 {
				c.y -= 4
				c.lines(fmt.Sprintf("+%d in reserve", r), grey)
			}
			c.y += 6
		}
		c.y += 4
		c.line()
	}
	if rivals {
		// Nobody's own numbers would be fair.
	} else if f.Mode == sim.Versus {
		own := f.Team(g.game.Slot())
		c.row("Kills", sprint(own.Kills), grey)
		c.row("Troops lost", sprint(own.TroopsLost), grey)
	} else {
		c.row("Bug kills", sprint(f.Score.Kills), grey)
		c.row("Troops lost", sprint(f.Score.TroopsLost), grey)
		if f.Mode == sim.Campaign {
			c.row("Merits", sprint(f.Score.Merits()), grey)
		}
	}

	var keys [][2]string
	if g.game.Here() == 1 && f.Players[g.game.Slot()].Ride != 0 {
		keys = append(keys, [2]string{"Get out", g.orderButton(0)})
	}
	if k, ok := g.chatKey(); ok {
		keys = append(keys, [2]string{"Chat", keyName(k)})
	}
	if g.net == nil {
		keys = append(keys, [2]string{"Pause", "Esc"})
	} else {
		keys = append(keys, [2]string{"Menu", "Esc"})
	}
	if g.free(ebiten.KeyM) {
		keys = append(keys, [2]string{"Mouse " + onOff(g.mouseUser() >= 0), "M"})
	}
	if g.free(ebiten.KeyN) {
		keys = append(keys, [2]string{"Sound " + onOff(!g.settings.Muted), "N"})
	}
	c.y = ScreenHeight - 30 - 24*float64(len(keys))
	c.line()
	for _, k := range keys {
		c.row(k[0], k[1], grey)
	}
}

var armoured = color.RGBA{130, 210, 255, 255}

// drawCommander shows a commander's sign, name and grenades, or the armour of their machine.
func (g *Game) drawCommander(c *column, n int) {
	f := g.game.Frame()
	p := f.Players[n]
	here := g.game.Here()
	name, colour := fmt.Sprintf("Bot %d", n+1-here), white
	switch i := n - g.game.Slot(); {
	case i == 0 && here == 1:
		name = "You"
	case i >= 0 && i < here:
		name = fmt.Sprintf("Player %d", i+1)
	}
	if g.net != nil && n < len(g.net.names) {
		name, colour = g.net.names[n], g.colourOf(n)
	}
	if f.Mode == sim.Versus {
		colour = teams[p.Team].colour
	}
	if p.Commander == 0 {
		name, colour = name+" (down)", grey
	}
	indent := 0.0
	if g.net == nil {
		sign := g.first(labels[n], "stopped")
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(c.x, c.y)
		c.dst.DrawImage(g.picture(sign), op)
		indent = float64(sign.Rect.Dx()) + 8
	}
	pen(c.dst, fit(name, g.text.small, panelInside-indent), g.text.small, c.x+indent, c.y-2, text.AlignStart, colour)
	c.y += 24
	if p.Ride != 0 {
		// Grenades cannot be thrown from inside, but armour counts there.
		pen(c.dst, "Armour "+sprint(int(p.Armour)), g.text.small, c.x, c.y-6, text.AlignStart, armoured)
		c.y += 24
		return
	}
	for i := range sim.MaxGrenades {
		shell := faded(white, 0.14)
		if i < int(p.Grenades) {
			shell = yellow
		}
		vector.FillRect(c.dst, float32(c.x+float64(i)*17), float32(c.y), 13, 7, shell, false)
	}
	c.y += 24
}

// alive reports whether somebody at this computer still has an army.
func (g *Game) alive() bool {
	f := g.game.Frame()
	for n := range g.game.Here() {
		if f.Team(g.game.Slot() + n).Alive {
			return true
		}
	}
	return false
}

// drawNotes writes over the battlefield what must not be missed.
func (g *Game) drawNotes(dst *ebiten.Image) {
	f := g.game.Frame()
	say := func(s string, c color.Color) { write(dst, s, g.text.normal, ScreenWidth/2, 24, text.AlignCenter, c) }
	switch {
	case f.Phase != sim.Playing:
	case f.Mode == sim.Survival && f.Wave == 0:
		say("Get ready", yellow)
	case f.Mode == sim.Versus && !g.alive():
		say("Your army is gone. The others fight on. Esc: leave", white)
	case f.Mode == sim.Versus && f.SuddenDeath:
		say("Sudden death: nobody comes back", yellow)
	}
	if g.fps {
		s := fmt.Sprintf("%.0f FPS  %.0f TPS  %d bugs", ebiten.ActualFPS(), ebiten.ActualTPS(), f.Bugs)
		if g.net != nil {
			s += fmt.Sprintf("  %d ms", g.net.conn.Delay().Milliseconds())
		}
		write(dst, s, g.text.small, PanelWidth+FieldWidth-12, 8, text.AlignEnd, white)
	}
}
