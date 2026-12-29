package client

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/szymor/triumph-online/internal/sim"
)

// The finale shows how a game ended: the last moments in slow motion, the result and the most important numbers.
// It replaces the lettering of the original, and stays until the player presses a key. Online games go on by themselves,
// because all players share the same battle. All times are in seconds.
const (
	slowFor     = 2.4 // not in online games, because all players share the same battle
	slowPace    = 0.3
	titleAt     = 0.55
	numbersAt   = 2.0
	numberDelay = 0.25
	skipAt      = 2.0 // before that, a key was probably meant for the battle
	leaveFor    = 0.7
	leaveAt     = float64(sim.BannerTicks)/sim.TicksPerSecond - leaveFor // in online games
)

type finale struct {
	on     bool
	ticks  int
	left   int     // the tick in which the result began to vanish, or 0
	passed float64 // the part of a tick that slow motion has not played yet

	look    *look
	title   string
	numbers []number
	letters []letter
}

type number struct {
	label string
	value int
}

var (
	victorious = &look{top: color.RGBA{255, 246, 208, 255}, bottom: color.RGBA{240, 168, 32, 255},
		label: color.RGBA{243, 207, 122, 255}, edge: color.RGBA{60, 30, 0, 255},
		motes: [3]color.RGBA{{255, 240, 176, 255}, {255, 200, 74, 255}, {255, 200, 74, 255}}, rise: true, flash: true,
		saturation: 1, light: 0.75, red: 1.06, blue: 0.8, sound: "woosh5"}
	defeated = &look{top: white, bottom: color.RGBA{201, 51, 42, 255},
		label: color.RGBA{226, 160, 152, 255}, edge: color.RGBA{70, 0, 0, 255},
		motes:      [3]color.RGBA{{139, 134, 128, 255}, {210, 73, 42, 255}, {139, 134, 128, 255}},
		saturation: 0.1, light: 0.58, red: 1, blue: 1, sound: "lowdrone"}
	drawn = &look{top: white, bottom: color.RGBA{150, 165, 180, 255},
		label: grey, edge: color.RGBA{10, 15, 25, 255},
		motes:      [3]color.RGBA{{139, 134, 128, 255}, {190, 190, 190, 255}, {139, 134, 128, 255}},
		saturation: 0.4, light: 0.6, red: 1, blue: 1, sound: "lowdrone"}
)

// conclude starts the finale.
func (g *Game) conclude() {
	f := g.game.Frame()
	won := g.won()
	e := finale{on: true, look: defeated, title: "MISSION FAILED"}
	if won {
		e.look, e.title = victorious, "MISSION COMPLETE"
	}
	e.numbers = []number{{"BUG KILLS", f.Score.Kills}, {"TROOPS LOST", f.Score.TroopsLost},
		{"COMMANDERS LOST", f.Score.CommandersLost}}
	switch f.Mode {
	case sim.Campaign:
		if won { // a lost mission earns nothing
			e.numbers[2] = number{"MERITS", f.Score.Merits()}
		}
	case sim.Survival:
		e.numbers[2] = number{"WAVE", f.Wave}
	case sim.Versus:
		t := f.Team(g.game.Slot())
		switch {
		case f.Winner < 0:
			e.look, e.title = drawn, "DRAW"
		case g.rivals():
			t = &f.Teams[f.Winner]
			e.title = strings.ToUpper(teams[f.Winner].name) + " WINS"
		case won:
			e.title = "VICTORY"
		default:
			e.title = "DEFEAT"
		}
		e.numbers = []number{{"KILLS", t.Kills}, {"TROOPS LOST", t.TroopsLost}, {"COMMANDERS LOST", t.CommandersLost}}
	}
	g.finale = e
	if g.net == nil {
		g.keep()
	}
}

// keep saves the result at once, because the player may close the game while it is shown.
func (g *Game) keep() {
	f := g.game.Frame()
	switch f.Mode {
	case sim.Campaign:
		if g.won() {
			g.campaign.Win(f.Score, f.Team(g.game.Slot()).Reserves)
		} else {
			g.campaign.Lose(f.Team(g.game.Slot()).Reserves)
		}
		g.store.save("campaign", g.campaign)
	case sim.Survival:
		s := &g.skirmish
		if g.best = g.records[s.record()]; f.Wave > g.best {
			g.records[s.record()] = f.Wave
			g.store.save("records", g.records)
		}
	}
}

// tick moves the finale on and tells whether the battle moves too.
func (g *Game) tick() bool {
	e := &g.finale
	if !e.on {
		return true
	}
	e.ticks++
	at := func(s float64) bool { return e.ticks == int(math.Round(s*sim.TicksPerSecond)) }
	if g.net != nil && at(leaveAt) {
		e.left = e.ticks
	}
	if at(titleAt) {
		g.sound.play(e.look.sound)
	}
	for i := range e.numbers {
		if at(numbersAt + float64(i)*numberDelay) {
			g.sound.play("menu")
		}
	}
	if !g.slow() {
		e.passed = 0
		return !g.game.Frame().Over // then the battle stands still
	}
	e.passed += slowPace
	if e.passed < 1 {
		return false
	}
	e.passed--
	return true
}

func (g *Game) slow() bool {
	return g.finale.on && g.net == nil && g.finale.ticks < slowFor*sim.TicksPerSecond
}

// skippable tells whether a key may end the finale.
func (g *Game) skippable() bool {
	return g.finale.on && g.net == nil && g.finale.ticks >= skipAt*sim.TicksPerSecond
}

// skip lets the result vanish.
func (g *Game) skip() {
	if g.finale.left == 0 {
		g.finale.left = g.finale.ticks
	}
}

// finished tells whether the result has vanished.
func (g *Game) finished() bool {
	e := &g.finale
	return e.left > 0 && e.ticks-e.left >= leaveFor*sim.TicksPerSecond
}

// between tells how much of the time from the last tick to the next one has passed.
func (g *Game) between() float64 {
	if g.screen != playing || g.game.Frame().Over {
		return 1
	}
	t := time.Since(g.updated).Seconds() * sim.TicksPerSecond
	if g.slow() {
		t = g.finale.passed + t*slowPace
	}
	return min(1, t)
}

// drawFinale draws the battlefield and the result over it.
func (g *Game) drawFinale(dst *ebiten.Image) {
	e := &g.finale
	t := float64(e.ticks) / sim.TicksPerSecond
	if g.screen == playing {
		t += min(1.0/sim.TicksPerSecond, time.Since(g.updated).Seconds())
	}
	l := e.look
	leaving := 1.0
	if left := float64(e.left) / sim.TicksPerSecond; left > 0 {
		leaving -= part(t, left, left+leaveFor)
	}

	// The camera moves closer, and slower and slower.
	p := part(t, 0, 2.6)
	g.film(dst, l, part(t, 0, 0.9), 1+0.36*p*p*(3-2*p)+0.2*(1-math.Exp(-max(0, t-2.6)/16)), FieldWidth/2, FieldHeight/2)
	if l.flash && t < 0.35 {
		vector.FillRect(dst, 0, 0, ScreenWidth, ScreenHeight, faded(l.top, 0.75*(1-t/0.35)), false)
	}
	l.drift(dst, t, part(t, 0.3, 1.4)*leaving)
	bars(dst, filmBar*ease(part(t, 0.1, 0.8)))
	band(dst, part(t, 0.5, 1.3)*leaving)
	if e.letters == nil {
		e.letters = cast(e.title, l, g.text.title)
	}
	drawTitle(dst, e.letters, t-titleAt, leaving)
	half := float32(330 * ease(part(t, 1.1, 1.9)))
	vector.FillRect(dst, ScreenWidth/2-half, 398, 2*half, 3, faded(l.bottom, leaving), false)

	for i, n := range e.numbers {
		at := numbersAt + float64(i)*numberDelay
		a := part(t, at, at+0.3) * leaving
		x := ScreenWidth/2 + float64(i-1)*220
		value := math.Round(float64(n.value) * ease(part(t, at, at+1)))
		fade(dst, fmt.Sprintf("%.0f", value), g.text.number, x, 418, white, a)
		fade(dst, n.label, g.text.body, x, 466, l.label, a)
	}
	if g.net == nil {
		fade(dst, "Press "+keyName(g.continueKey())+" to continue", g.text.small, ScreenWidth/2, ScreenHeight-54, grey, part(t, skipAt, skipAt+0.4)*leaving*(0.75+0.25*math.Cos(4*(t-skipAt))))
	}
}
