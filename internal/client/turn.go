package client

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/sim"
)

// The briefing and the supplies look like one page that changes its contents. The background, the frame and the logo stay,
// and the merits move from one place to the other. Going back is the same in reverse, from wherever it is now.
const (
	turnTicks = 30
	turnTime  = float64(turnTicks) / sim.TicksPerSecond
	turnHalf  = 0.2 // seconds until the old contents are gone
)

// updateTurn moves on towards the page that is open. The menu already works meanwhile.
func (g *Game) updateTurn() {
	switch {
	case g.screen == briefed:
		g.turned = max(0, g.turned-1)
	case g.screen == supplied, g.screen == opening && g.intro.from == supplied, g.shopping:
		g.sheet.ticks++ // the briefing may still be appearing
		g.turned = min(turnTicks, g.turned+1)
	}
}

// turning returns the time from 0, the briefing, to turnTime, the supplies.
func (g *Game) turning() float64 {
	since := min(1.0/sim.TicksPerSecond, time.Since(g.updated).Seconds())
	if g.screen == briefed {
		since = -since
	}
	return max(0, min(turnTime, float64(g.turned)/sim.TicksPerSecond+since))
}

func (g *Game) drawBriefing(dst *ebiten.Image) {
	t := float64(g.sheet.ticks) / sim.TicksPerSecond
	if g.screen == briefed {
		t += min(1.0/sim.TicksPerSecond, time.Since(g.updated).Seconds())
	}
	if turn := g.turning(); turn > 0 {
		g.drawTurn(dst, t, turn)
		return
	}
	g.space(dst, orbit, seconds())
	g.briefingFrame(dst, t, 1)
	g.briefingText(dst, t, true)
	g.dawn(dst, t)
}

func (g *Game) drawSupplies(dst *ebiten.Image) {
	if turn := g.turning(); turn < turnTime {
		g.drawTurn(dst, float64(g.sheet.ticks)/sim.TicksPerSecond, turn)
		return
	}
	g.frame(dst, g.suppliesLabel(), suppliesTitle, orbit)
	g.suppliesText(dst, true)
}

const suppliesTitle = "SUPPLIES"

func (g *Game) suppliesLabel() string {
	if g.shopping {
		return "ROOM " + g.net.room.Code
	}
	return fmt.Sprintf("MISSION %d OF %d", g.campaign.Mission, campaign.Missions)
}

// drawTurn draws the way between the two pages. t is the time of the briefing.
func (g *Game) drawTurn(dst *ebiten.Image, t, turn float64) {
	g.space(dst, orbit, seconds())
	if g.layer == nil {
		g.layer = ebiten.NewImage(ScreenWidth, ScreenHeight)
	}
	g.layer.Clear()
	carry := !g.shopping
	if turn < turnHalf {
		gone := part(turn, 0, turnHalf)
		g.briefingFrame(dst, t, 1-gone)
		g.briefingText(g.layer, t, false)
		g.piece(dst, g.layer.Bounds(), -30*gone*gone, 1-gone)
	} else {
		pen(dst, g.suppliesLabel(), g.text.body, pageLeft, 84, text.AlignStart, orbit.label)
		vector.FillRect(dst, pageLeft, 170, pageWidth, 2, orbit.bottom, false)
		g.brand(dst, 1)
		p := part(turn, turnHalf, turnTime)
		letters := g.lettering(suppliesTitle, orbit)
		drawLetters(dst, letters, pageLeft-2, 102, 3, p*(0.6+0.03*float64(len(letters))), 1)

		g.suppliesText(g.layer, !carry)
		come := func(r image.Rectangle, at float64) {
			p := part(turn, at, at+0.2)
			g.piece(dst, r, 40*(1-ease(p)), p)
		}
		const middle, foot = sideLeft - 20, ScreenHeight - pageBar
		for n := range g.menu.items {
			r := g.menu.rect(n)
			below := foot
			if n+1 < len(g.menu.items) {
				below = g.menu.rect(n + 1).Min.Y
			}
			come(image.Rect(0, r.Min.Y, middle, below), turnHalf+0.02*float64(n))
		}
		come(image.Rect(middle, 0, ScreenWidth, foot), 0.35)
		g.piece(dst, image.Rect(0, foot, ScreenWidth, ScreenHeight), 0, p)
	}
	if carry {
		p := part(turn, 0.12, 0.55) // when most of the old text is gone
		g.drawMerits(dst, t, p*p*(3-2*p))
	}
	g.dawn(dst, t)
}

// piece draws a part of the layer, moved to the side.
func (g *Game) piece(dst *ebiten.Image, r image.Rectangle, by, shown float64) {
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(float64(r.Min.X)+by, float64(r.Min.Y))
	op.ColorScale.ScaleAlpha(float32(shown))
	dst.DrawImage(g.layer.SubImage(r).(*ebiten.Image), op)
}

// drawMerits draws the merits on their way from the briefing to the supplies.
func (g *Game) drawMerits(dst *ebiten.Image, t, p float64) {
	value := sprint(g.campaign.Merits)
	right := float64(mapLeft + mapWidth)
	x, y := mapLeft+(sideLeft-mapLeft)*p, float64(meritsTop)
	old, now := 0.0, 1.0
	if g.sheet.total > 0 { // the briefing had them too
		y = g.sheet.total + (y-g.sheet.total)*p
		now = part(p, 0.3, 0.7)
		old = (1 - now) * part(t, 1.32, 1.62)
	} else {
		x = sideLeft
	}
	fadeAt(dst, "Total merits", g.text.body, x, y, text.AlignStart, yellow, old*(1-part(p, 0, 0.3)))
	fadeAt(dst, value, g.text.body, right, y, text.AlignEnd, yellow, old)
	fadeAt(dst, "Merits", g.text.normal, x, y, text.AlignStart, orbit.label, part(now, 0.3, 1))
	fadeAt(dst, value, g.text.normal, right, y, text.AlignEnd, white, now)
	vector.FillRect(dst, float32(x), float32(y+31), float32(right-x), 1, faded(orbit.bottom, 0.35*now), false)
}

// dawn is the darkness from which the briefing appears.
func (g *Game) dawn(dst *ebiten.Image, t float64) {
	if dark := 1 - part(t, 0, 0.35); dark > 0 && !g.shopping {
		vector.FillRect(dst, 0, 0, ScreenWidth, ScreenHeight, faded(color.RGBA{A: 255}, dark), false)
	}
}

// briefingFrame draws the frame with the name of the mission.
func (g *Game) briefingFrame(dst *ebiten.Image, t, shown float64) {
	s := &g.sheet
	if s.letters == nil {
		s.letters = cast(strings.ToUpper(g.level.Name), orbit, g.text.large)
	}
	g.brand(dst, part(t, 0, 0.5))
	fadeAt(dst, g.suppliesLabel(), g.text.body, pageLeft, 84, text.AlignStart, orbit.label, part(t, 0, 0.3))
	drawLetters(dst, s.letters, pageLeft-2, 102, 3+10*(1-ease(part(t, 0.1, 1.2))), t-0.1, shown)
	vector.FillRect(dst, pageLeft, 170, float32(pageWidth*ease(part(t, 0.2, 1))), 2, orbit.bottom, false)
}
