package client

import (
	"image/color"
	"image/png"
	"math"
	"math/rand/v2"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/szymor/triumph-online/assets"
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

func loadPicture(name string) (*ebiten.Image, error) {
	f, err := assets.FS.Open("screens/" + name + ".png")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	i, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	return ebiten.NewImageFromImage(i), nil
}

func (g *Game) end() {
	if err := g.store.Remove("campaign"); err != nil {
		g.fail(err)
		return
	}
	e := ending{real: g.campaign.Difficulty >= campaign.RealEnding}
	e.credits = !e.real
	var err error
	if e.grenade, err = loadPicture("granade"); err == nil {
		e.ship, err = loadPicture("smallship")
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

// now returns the time since this part began, in hundredths of a second.
func (e *ending) now() int { return e.ticks * 100 / sim.TicksPerSecond }

func (g *Game) updateEnding() {
	e := &g.ending
	before := e.now()
	e.ticks++
	e.shake = rand.IntN(100)
	at := func(t int) bool { return before < t && e.now() >= t }
	skip := confirmed() || inpututil.IsKeyJustPressed(ebiten.KeyEscape)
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

func (g *Game) drawEnding(dst *ebiten.Image) {
	if g.ending.credits {
		g.drawCredits(dst)
		return
	}
	e, now := &g.ending, g.ending.now()
	// The view moves from one soldier to the other after six seconds, at 12.5 pixels per tick.
	scroll := clamp((now-600)*sim.TicksPerSecond/100*25/2, 0, ScreenWidth)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-float64(scroll), 0)
	dst.Fill(color.Black)
	dst.DrawImage(g.scene("23-end01"), op)
	show := func(object, animation string, x, y int) {
		g.put(dst, g.first(object, animation), float64(x-scroll), float64(y), 1)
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
	lines := g.assets.Objects["String (13)"].Text
	if now >= 200 && now < 600 {
		write(dst, lines[0], g.text.normal, ScreenWidth/2, 630, text.AlignCenter, white)
	} else if now >= 800 {
		write(dst, lines[1], g.text.normal, ScreenWidth/2, 630, text.AlignCenter, white)
	}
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
		dst.DrawImage(e.grenade, op)
	}
}

func (g *Game) drawCredits(dst *ebiten.Image) {
	e, now := &g.ending, g.ending.now()
	scene, x, y := "25-cheeze-end", 330.0, 450.0
	if e.real {
		scene, y = "24-end02", 560
	}
	dst.DrawImage(g.scene(scene), nil)
	if e.real {
		for _, t := range shipsAt {
			// Each ship shrinks by a tenth every two ticks on its way from the lower left to the big ship.
			if age := float64(now-t) / 100; age >= 0 && age < 1.5 {
				size := math.Pow(0.9, age*25) * 1.6
				op := &ebiten.DrawImageOptions{}
				op.GeoM.Translate(-190, -115)
				op.GeoM.Scale(size, size)
				op.GeoM.Translate(-60+(375+60)*min(1, age), 566-(566-307)*min(1, age))
				op.Filter = ebiten.FilterLinear
				dst.DrawImage(e.ship, op)
			}
		}
	}
	page := -1
	for i, t := range showsAt {
		if now >= t {
			page = i
		}
	}
	if page >= 0 {
		top := 330.0
		if !e.real {
			top = 200
		}
		vector.FillRect(dst, 190, float32(top-14), 660, 190, shade, false)
		g.paragraph(dst, g.assets.Objects["String 2 (3)"].Text[page], g.text.body, 210, top, 620)
	}
	if n := (now-3600)/50 + 1; now >= 3600 {
		vector.FillRect(dst, float32(x-20), float32(y-20), 440, 220, shade, false)
		g.results(dst, x, y-10, g.campaign.Last, g.campaign.Merits, min(n, 5))
	}
	if now >= creditsRead {
		if !e.real {
			write(dst, g.assets.Objects["String 4 (2)"].Text[0], g.text.normal, ScreenWidth/2, 680, text.AlignCenter, yellow)
		}
		write(dst, "press Space to continue", g.text.small, ScreenWidth-20, 742, text.AlignEnd, grey)
	}
}
