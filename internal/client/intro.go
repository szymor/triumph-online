package client

import (
	"fmt"
	"image/color"
	"math/rand/v2"
	"regexp"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/szymor/triumph-online/internal/session"
	"github.com/szymor/triumph-online/internal/sim"
)

// The intro shows the level before a game: its name and the goals, while the camera moves away from the commander.
// It takes exactly as long as the original's transition. Only the music plays, and then the battle begins at once.
const (
	closingTicks = 340 * sim.TicksPerSecond / 1000
	openingTicks = 4060 * sim.TicksPerSecond / 1000

	// Seconds since the level is seen.
	introTitleAt = 0.4
	introGoalsAt = 1.2
	introLeaveAt = 3.3
	introEnd     = float64(openingTicks) / sim.TicksPerSecond
)

type intro struct {
	from  screen       // what fades out before
	next  session.Game // nil once the level is seen
	ticks int

	above   string // the title
	title   string
	goals   []string
	letters []letter
}

var arriving = &look{top: white, bottom: color.RGBA{130, 185, 225, 255},
	label: color.RGBA{185, 220, 245, 255}, edge: color.RGBA{5, 15, 35, 255},
	motes:      [3]color.RGBA{{230, 220, 190, 255}, {200, 190, 160, 255}, {170, 190, 210, 255}},
	saturation: 0.45, light: 0.7, red: 0.9, blue: 1.12}

// start shows the intro of the loaded level and then begins a game on it. The people at this computer are its first players.
func (g *Game) start(c sim.Config) {
	c.Seed = rand.Uint64()
	i := intro{from: g.screen, next: session.NewLocal(g.rules, g.level, c, g.settings.Players), title: strings.ToUpper(g.level.Name)}
	if c.Mode == sim.Campaign {
		i.above, i.goals = fmt.Sprintf("MISSION %d", g.level.Number), goals(g.orders)
	} else {
		i.above, i.goals = strings.ToUpper(modeNames[c.Mode]), []string{strings.ToUpper(strings.TrimSuffix(modeGoals[c.Mode], "."))}
	}
	g.intro = i
	g.screen = opening
}

var goal = regexp.MustCompile(`:{3,}([^:]+):{3,}`)

// goals finds the goals in the text of a briefing, where they stand between colons.
func goals(orders string) []string {
	var out []string
	for _, m := range goal.FindAllStringSubmatch(orders, -1) {
		out = append(out, strings.TrimSpace(m[1]))
	}
	return out
}

// open moves the intro on. Everything but the music waits until it is over.
func (g *Game) open(skip bool) {
	g.intro.ticks++
	if g.intro.next != nil && (skip || g.intro.ticks >= closingTicks) {
		g.show(g.intro.next)
		g.intro.next = nil
		g.sound.playMusic(g.level.Music, true)
	}
	if skip || g.intro.ticks >= closingTicks+openingTicks {
		g.screen = playing
	}
}

func (g *Game) drawIntro(dst *ebiten.Image) {
	i := &g.intro
	ticks := float64(i.ticks) + min(1, time.Since(g.updated).Seconds()*sim.TicksPerSecond)
	if i.next != nil {
		g.draw(dst, i.from)
		dark := part(ticks, 0, closingTicks)
		vector.FillRect(dst, 0, 0, ScreenWidth, ScreenHeight, faded(color.RGBA{A: 255}, dark), false)
		return
	}
	t := (ticks - closingTicks) / sim.TicksPerSecond

	// In the end the picture is exactly the one with which the game begins.
	x, y := FieldWidth/2.0, FieldHeight/2.0
	f := g.game.Frame()
	if s := f.Find(f.Players[g.game.Slot()].Commander); s != nil {
		x, y = s.X, s.Y
	}
	p := part(t, 0, introEnd-0.1)
	g.film(dst, arriving, 1-part(t, 2.8, introEnd-0.1), 1.45-0.45*p*p*(3-2*p), x, y)

	shown := 1 - part(t, introLeaveAt, introLeaveAt+0.5)
	arriving.drift(dst, t, shown)
	bars(dst, filmBar*(1-ease(part(t, introLeaveAt+0.1, introEnd))))
	band(dst, part(t, 0.3, 1)*shown)
	if i.letters == nil {
		i.letters = cast(i.title, arriving, g.text.title)
	}
	fade(dst, i.above, g.text.normal, ScreenWidth/2, 274, arriving.label, part(t, 0.3, 0.8)*shown)
	drawTitle(dst, i.letters, t-introTitleAt, shown)
	half := float32(330 * ease(part(t, 0.8, 1.6)))
	vector.FillRect(dst, ScreenWidth/2-half, 398, 2*half, 3, faded(arriving.bottom, shown), false)
	for n, s := range i.goals {
		at := introGoalsAt + 0.3*float64(n)
		fade(dst, s, g.text.normal, ScreenWidth/2, 416+34*float64(n), white, part(t, at, at+0.4)*shown)
	}
	fade(dst, "Press Space to skip", g.text.small, ScreenWidth/2, ScreenHeight-54, grey, part(t, 0.8, 1.2)*shown)
	vector.FillRect(dst, 0, 0, ScreenWidth, ScreenHeight, faded(color.RGBA{A: 255}, 1-part(t, 0, 0.7)), false)
}
