package client

import (
	"image/color"
	"math"
	"math/rand/v2"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/sim"
)

// The ending has two parts: a short scene and the credits. The lowest difficulties skip the scene.
type ending struct {
	credits bool
	real    bool
	ticks   int
	shake   int // picks which gun flashes in this tick
	grenade *ebiten.Image
	ship    *ebiten.Image
}

func (g *Game) end() {
	if err := g.store.Remove("campaign"); err != nil {
		g.fail(err)
		return
	}
	e := ending{real: g.campaign.Difficulty >= campaign.RealEnding}
	e.credits = !e.real
	var err error
	if e.grenade, err = loadPicture("screens/granade.png"); err == nil {
		e.ship, err = loadPicture("screens/smallship.png")
	}
	if err != nil {
		g.fail(err)
		return
	}
	g.ending, g.screen = e, ended
	g.sound.playMusic("firehawk", true)
}

const (
	sceneEnds   = 1275 // hundredths of a second
	creditsRead = 3800
)

// shipsAt are the times at which ships leave, and showsAt those of the credits' texts.
var (
	shipsAt = [...]int{200, 300, 330, 430, 490}
	showsAt = [...]int{690, 1800, 2600, 3400}
)

// credits are the original's texts with corrected language, without what is out of date, and with the remake's author.
// The heading has its own line break, because a line that wraps is stretched to the full width.
var credits = [len(showsAt)]string{
	"Congratulations! You've destroyed a major part of the bug army, and reclaimed the Plasma Cannon Energy Crystal. " +
		"With this, the United Nations Space Defense Squads can begin the counter-offensive on the Brodiaks! " +
		"We can begin to retake our solar system!",
	"GRAPHICS, SOUND, CODING,\nCHARACTER/LEVEL/GRAPHIC DESIGN\n\nAnthony Lopes\n\n" +
		"TRIUMPH ONLINE, THE REMAKE\n\nSzymon Morawski",
	"MUSIC\n\nVarious online sources.",
	"©2001 Anthony Lopes\n\nDarksun Games\n\nThanks for Playing!",
}

// now returns the time since this part began, in hundredths of a second.
func (e *ending) now() int { return e.ticks * 100 / sim.TicksPerSecond }

func (g *Game) updateEnding() {
	e := &g.ending
	before := e.now()
	e.ticks++
	e.shake = rand.IntN(100)
	at := func(t int) bool { return before < t && e.now() >= t }
	skip := confirmed() || escaped()
	if !e.credits {
		switch {
		case e.now() >= 600:
		case e.shake >= 90 && e.ticks%4 == 0:
			g.sound.play("m-162")
		case e.shake >= 80 && e.ticks%8 == 0:
			g.sound.play("plasma3")
		}
		if at(sceneEnds) || skip {
			g.sound.play("bigexp")
			e.credits, e.ticks = true, 0
		}
		return
	}
	if e.real {
		for _, t := range shipsAt {
			if at(t) {
				g.sound.play("woosh5")
			}
		}
	}
	for i := range 5 {
		if at(3600 + i*50) {
			g.sound.play([...]string{"sniper", "sniper", "sniper", "sniper", "exp"}[i])
		}
	}
	if skip {
		if e.now() < creditsRead {
			e.ticks = creditsRead * sim.TicksPerSecond / 100 // show everything first
		} else {
			g.title()
		}
	}
}

// The scenes have the shape of an old screen. A part of them fills the width of the screen.
const (
	endingZoom = float64(ScreenWidth) / FieldWidth
	endingBar  = 76 // the soldiers stand on the lower bar
)

func (g *Game) drawEnding(dst *ebiten.Image) {
	if g.ending.credits {
		g.drawCredits(dst)
		return
	}
	e, now := &g.ending, g.ending.now()
	if g.view == nil {
		g.view = ebiten.NewImage(FieldWidth, FieldHeight)
	}
	view := g.view
	// The view moves from one soldier to the other after six seconds, at 12.5 pixels per tick.
	scroll := clamp((now-600)*sim.TicksPerSecond/100*25/2, 0, FieldWidth)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-float64(scroll), 0)
	view.Fill(color.Black)
	view.DrawImage(g.scene("23-end01"), op)
	show := func(object, animation string, x, y int) {
		g.put(view, g.first(object, animation), float64(x-scroll), float64(y), 1)
	}
	if e.shake >= 90 {
		show("Active 4", "stopped", 188, 508)
	} else if e.shake >= 80 {
		show("Active 3", "stopped", 705, 354)
	}
	pose := "stopped"
	if now >= 1100 {
		pose = "walking"
	}
	show("Active (6)", pose, 1614, 465)
	if t := float64(now-1125) / 100; t >= 0 {
		// The grenade comes at the viewer: it rises, falls, spins and grows.
		n := t * sim.TicksPerSecond
		size := 0.1 + t*1.6
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(-101, -103)
		op.GeoM.Rotate(-n * 6 * math.Pi / 180)
		op.GeoM.Scale(size, size)
		op.GeoM.Translate(float64(1560-scroll), 400-n*20+n*n/2*0.55)
		op.Filter = ebiten.FilterLinear
		view.DrawImage(e.grenade, op)
	}
	g.camera(dst, view, daylight, 0, endingZoom, FieldWidth/2, 380)
	bars(dst, endingBar)
	lines := g.assets.Objects["String (13)"].Text
	say := func(s string, from, to float64) {
		t := float64(now) / 100
		fade(dst, s, g.text.normal, ScreenWidth/2, ScreenHeight-52, white, part(t, from, from+0.3)*(1-part(t, to-0.3, to)))
	}
	say(lines[0], 2, 6)
	say(lines[1], 8, 20)
}

func (g *Game) drawCredits(dst *ebiten.Image) {
	e, now := &g.ending, g.ending.now()
	t := float64(now) / 100
	const width, shipLeft = 390, 70
	left := float64(pageLeft + pageWidth - width)
	// The stars fill the screen, and the ship flies on the left of them.
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(endingZoom, endingZoom)
	op.GeoM.Translate(0, (ScreenHeight-FieldHeight*endingZoom)/2)
	dst.DrawImage(g.scene("25-cheeze-end"), op)
	if e.real {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(-shipLeft, 0)
		dst.DrawImage(g.scene("24-end02"), op)
		for _, t := range shipsAt {
			// Each ship shrinks by a tenth every two ticks on its way from the lower left to the big ship.
			if age := float64(now-t) / 100; age >= 0 && age < 1.5 {
				size := math.Pow(0.9, age*25) * 1.6
				op := &ebiten.DrawImageOptions{}
				op.GeoM.Translate(-190, -115)
				op.GeoM.Scale(size, size)
				op.GeoM.Translate(-shipLeft-60+(375+60)*min(1, age), 566-(566-307)*min(1, age))
				op.Filter = ebiten.FilterLinear
				dst.DrawImage(e.ship, op)
			}
		}
	} else {
		left = (ScreenWidth - width) / 2
	}
	arriving.drift(dst, t, 0.4)
	bars(dst, pageBar)
	dark := faded(color.RGBA{A: 255}, 0.7*part(t, 6.5, 7.2))
	if e.real {
		vector.FillRect(dst, float32(left-24), pageBar, float32(ScreenWidth-left+24), ScreenHeight-2*pageBar, dark, false)
	} else {
		vector.FillRect(dst, float32(left-24), pageBar, width+48, ScreenHeight-2*pageBar, dark, false)
	}
	logo := g.image("ui/logo-small.png")
	if now >= showsAt[0] {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(left, 92)
		op.ColorScale.ScaleAlpha(float32(part(t, 6.9, 7.4)))
		dst.DrawImage(logo, op)
		vector.FillRect(dst, float32(left), 170, float32(width*ease(part(t, 6.9, 7.9))), 2, orbit.bottom, false)
	}
	page := -1
	for i, at := range showsAt {
		if now >= at {
			page = i
		}
	}
	if page >= 0 {
		g.paragraph(dst, credits[page], g.text.body, left, pageTop, width)
	}
	if n := (now-3600)/50 + 1; now >= 3600 {
		rows := append(scored(g.campaign.Last), number{"Merits", g.campaign.Last.Merits()}, number{"Total merits", g.campaign.Merits})
		g.table(dst, rows[:min(n, len(rows))], left, 430, width)
	}
	if now >= creditsRead {
		if !e.real {
			pen(dst, g.assets.Objects["String 4 (2)"].Text[0], g.text.normal, ScreenWidth/2, 652, text.AlignCenter, yellow)
		}
		g.foot(dst, "Press Space to continue")
	}
}
