package client

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/colorm"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/szymor/triumph-online/internal/sim"
)

// The finale shows how a game ended: the last moments in slow motion, the result and the most important numbers.
// It replaces the lettering of the original. All times are in seconds.
const (
	slowFor     = 2.4 // not in online games, because all players share the same battle
	slowPace    = 0.3
	titleAt     = 0.55
	numbersAt   = 2.0
	numberDelay = 0.25
	skipAt      = 2.0 // before that, a key was probably meant for the battle
	leaveAt     = 6.3
	finaleEnd   = float64(sim.BannerTicks) / sim.TicksPerSecond
)

type finale struct {
	on     bool
	ticks  int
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

// letter is a letter of the title, coloured from top to bottom.
type letter struct {
	picture *ebiten.Image
	width   float64
}

type look struct {
	top, bottom       color.RGBA // of the title
	label             color.RGBA
	edge              color.RGBA // tints the edges of the picture
	motes             [3]color.RGBA
	rise              bool // embers rise, ash falls
	flash             bool
	saturation, light float64 // of the battlefield
	red, blue         float64
	sound             string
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
	won := f.Result(g.game.Slot()) == sim.Won
	e := finale{on: true, look: defeated, title: "MISSION FAILED"}
	if won {
		e.look, e.title = victorious, "MISSION COMPLETE"
	}
	e.numbers = []number{{"BUG KILLS", f.Score.Kills}, {"TROOPS LOST", f.Score.TroopsLost}, {"MERITS", f.Score.Merits()}}
	switch f.Mode {
	case sim.Survival:
		e.numbers[2] = number{"WAVE", f.Wave}
	case sim.Versus:
		t := f.Team(g.game.Slot())
		e.numbers = []number{{"KILLS", t.Kills}, {"TROOPS LOST", t.TroopsLost}, {"COMMANDERS LOST", t.CommandersLost}}
		switch {
		case f.Winner < 0:
			e.look, e.title = drawn, "DRAW"
		case won:
			e.title = "VICTORY"
		default:
			e.title = "DEFEAT"
		}
	}
	g.finale = e
}

// tick moves the finale on and tells whether the battle moves too.
func (g *Game) tick() bool {
	e := &g.finale
	if !e.on {
		return true
	}
	e.ticks++
	at := func(s float64) bool { return e.ticks == int(math.Round(s*sim.TicksPerSecond)) }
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
		return true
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

// skippable tells whether a key may end the finale. Nobody can skip it for the other players of an online game.
func (g *Game) skippable() bool {
	return g.finale.on && g.net == nil && g.finale.ticks >= skipAt*sim.TicksPerSecond
}

// skip goes to the moment when the result vanishes.
func (g *Game) skip() {
	g.finale.ticks = max(g.finale.ticks, int(leaveAt*sim.TicksPerSecond))
}

// between tells how much of the time from the last tick to the next one has passed.
func (g *Game) between() float64 {
	if g.screen != playing {
		return 1
	}
	t := time.Since(g.updated).Seconds() * sim.TicksPerSecond
	if g.slow() {
		t = g.finale.passed + t*slowPace
	}
	return min(1, t)
}

// part tells how much of the time between two moments has passed.
func part(t, from, to float64) float64 { return max(0, min(1, (t-from)/(to-from))) }

// ease slows down towards the end.
func ease(p float64) float64 { return 1 - math.Pow(1-p, 3) }

// chance is a fixed number from 0 to 1 that looks random.
func chance(n int) float64 {
	h := uint32(n+1) * 0x9E3779B1
	h = (h ^ h>>15) * 0x2C1B3C6D
	return float64(h>>12) / (1 << 20)
}

// drawFinale draws the battlefield and the result over it.
func (g *Game) drawFinale(dst *ebiten.Image) {
	e := &g.finale
	t := float64(e.ticks) / sim.TicksPerSecond
	if g.screen == playing {
		t += min(1.0/sim.TicksPerSecond, time.Since(g.updated).Seconds())
	}
	if g.view == nil {
		g.view = ebiten.NewImage(ScreenWidth, ScreenHeight)
		g.edges = edges()
	}
	g.drawBattle(g.view)
	l, s := e.look, part(t, 0, 0.9)
	leaving := 1 - part(t, leaveAt, finaleEnd)

	// The camera moves closer.
	p := part(t, 0, 2.6)
	zoom := 1 + 0.1*p*p*(3-2*p) + 0.012*max(0, t-2.6)
	op := &colorm.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-ScreenWidth/2, -ScreenHeight/2)
	op.GeoM.Scale(zoom, zoom)
	op.GeoM.Translate(ScreenWidth/2, ScreenHeight/2)
	var c colorm.ColorM
	towards := func(v float64) float64 { return 1 + (v-1)*s }
	c.ChangeHSV(0, towards(l.saturation), towards(l.light))
	c.Scale(towards(l.red), 1, towards(l.blue), 1)
	colorm.DrawImage(dst, g.view, c, op)

	tint := &ebiten.DrawImageOptions{}
	tint.ColorScale.ScaleWithColor(l.edge)
	tint.ColorScale.ScaleAlpha(float32(0.75 * s))
	dst.DrawImage(g.edges, tint)
	if l.flash && t < 0.35 {
		vector.FillRect(dst, 0, 0, ScreenWidth, ScreenHeight, faded(l.top, 0.75*(1-t/0.35)), false)
	}
	for i := range 70 {
		way := chance(i+7)*ScreenHeight + t*(20+50*chance(i))
		y := math.Mod(way, ScreenHeight)
		if l.rise {
			y = ScreenHeight - y
		}
		x := math.Mod(chance(i+99)*ScreenWidth+18*math.Sin(t*1.3+float64(i))+ScreenWidth, ScreenWidth)
		size := float32(1.2 + 2.6*chance(i+50))
		a := part(t, 0.3, 1.4) * (0.35 + 0.6*chance(i+3)) * leaving
		vector.FillRect(dst, float32(x), float32(y), size, size, faded(l.motes[i%3], a), false)
	}

	bar := float32(88 * ease(part(t, 0.1, 0.8)))
	vector.FillRect(dst, 0, 0, ScreenWidth, bar, color.Black, false)
	vector.FillRect(dst, 0, ScreenHeight-bar, ScreenWidth, bar, color.Black, false)

	// A dark band keeps the text readable.
	const bandTop, bandHeight = 270, 250
	dark := 0.6 * part(t, 0.5, 1.3) * leaving
	for y := range bandHeight {
		h := float64(y) / bandHeight
		vector.FillRect(dst, 0, float32(bandTop+y), ScreenWidth, 1,
			faded(color.RGBA{A: 255}, dark*min(1, h/0.35, (1-h)/0.25)), false)
	}
	g.drawTitle(dst, t, leaving)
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
		fade(dst, "Press Space to continue", g.text.small, ScreenWidth/2, ScreenHeight-54, grey, part(t, skipAt, skipAt+0.4)*leaving)
	}
}

// drawTitle lets the letters drift together.
func (g *Game) drawTitle(dst *ebiten.Image, t, leaving float64) {
	e := &g.finale
	if e.letters == nil {
		e.letters = g.cast(e.title, e.look)
	}
	gap := 26 - 22*ease(part(t, titleAt, 2.2))
	width := -gap
	for _, l := range e.letters {
		width += l.width + gap
	}
	x := (ScreenWidth - width) / 2
	for i, l := range e.letters {
		late := titleAt + float64(i)*0.03
		a := float32(part(t, late, late+0.6) * leaving)
		for _, shadow := range []bool{true, false} {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(x, 300)
			if shadow {
				op.GeoM.Translate(3, 4)
				op.ColorScale.Scale(0, 0, 0, 0.6)
			}
			op.ColorScale.ScaleAlpha(a)
			dst.DrawImage(l.picture, op)
		}
		x += l.width + gap
	}
}

// cast makes the letters of a title.
func (g *Game) cast(title string, l *look) []letter {
	var out []letter
	m := g.text.title.Metrics()
	h := int(math.Ceil(m.HAscent + m.HDescent))
	top := m.HAscent - m.CapHeight
	for _, r := range title {
		s := string(r)
		w := text.Advance(s, g.text.title)
		p := ebiten.NewImage(int(math.Ceil(w))+4, h)
		text.Draw(p, s, g.text.title, nil)
		colours := image.NewRGBA(image.Rect(0, 0, p.Bounds().Dx(), h))
		for y := range h {
			c := mix(l.top, l.bottom, part(float64(y), top, m.HAscent))
			for x := range p.Bounds().Dx() {
				colours.SetRGBA(x, y, c)
			}
		}
		p.DrawImage(ebiten.NewImageFromImage(colours), &ebiten.DrawImageOptions{Blend: ebiten.BlendSourceIn})
		out = append(out, letter{p, w})
	}
	return out
}

func mix(a, b color.RGBA, p float64) color.RGBA {
	between := func(a, b uint8) uint8 { return uint8(math.Round(float64(a) + (float64(b)-float64(a))*p)) }
	return color.RGBA{between(a.R, b.R), between(a.G, b.G), between(a.B, b.B), between(a.A, b.A)}
}

// faded makes an opaque colour transparent.
func faded(c color.RGBA, a float64) color.RGBA { return mix(color.RGBA{}, c, a) }

// edges is white and only visible towards the edges of the screen.
func edges() *ebiten.Image {
	p := image.NewRGBA(image.Rect(0, 0, ScreenWidth, ScreenHeight))
	for y := range ScreenHeight {
		for x := range ScreenWidth {
			d := math.Hypot(float64(x)-ScreenWidth/2, float64(y)-ScreenHeight/2)
			p.SetRGBA(x, y, faded(white, part(d, 0.35*ScreenHeight, 0.68*ScreenWidth)))
		}
	}
	return ebiten.NewImageFromImage(p)
}

// fade writes centred text that is partly transparent.
func fade(dst *ebiten.Image, s string, face *text.GoTextFace, x, y float64, c color.RGBA, a float64) {
	for _, shadow := range []bool{true, false} {
		op := &text.DrawOptions{}
		op.PrimaryAlign = text.AlignCenter
		op.GeoM.Translate(x, y)
		if shadow {
			op.GeoM.Translate(2, 2)
			op.ColorScale.Scale(0, 0, 0, 1)
		} else {
			op.ColorScale.ScaleWithColor(c)
		}
		op.ColorScale.ScaleAlpha(float32(a))
		text.Draw(dst, s, face, op)
	}
}
