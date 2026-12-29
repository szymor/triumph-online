package client

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/szymor/triumph-online/assets"
)

// All screens with text look alike: the planet between the bars of a film, a title and a line, and two columns below.
const (
	pageLeft   = 80
	pageWidth  = ScreenWidth - 2*pageLeft
	pageTop    = 194
	pageBottom = 696
	pageBar    = 60

	// The columns of most pages
	mainWidth = 660
	sideLeft  = 790
	sideWidth = pageLeft + pageWidth - sideLeft
)

var began = time.Now()

// seconds is a clock for everything that moves without end.
func seconds() float64 { return time.Since(began).Seconds() }

// image returns a picture file of the assets.
func (g *Game) image(name string) *ebiten.Image {
	if p := g.scenes[name]; p != nil {
		return p
	}
	p, err := loadPicture(name)
	if err != nil {
		g.fail(err)
		p = ebiten.NewImage(1, 1)
	}
	g.scenes[name] = p
	return p
}

func loadPicture(name string) (*ebiten.Image, error) {
	f, err := assets.FS.Open(name)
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

// pen writes text with a soft shadow. write is for text on the battlefield.
func pen(dst *ebiten.Image, s string, face *text.GoTextFace, x, y float64, align text.Align, c color.RGBA) {
	fadeAt(dst, s, face, x, y, align, c, 1)
}

// space draws the planet and the bars. t is in seconds.
func (g *Game) space(dst *ebiten.Image, l *look, t float64) {
	g.camera(dst, g.scene(scenePlanet), l, 1, 1.6+0.08*math.Sin(t*0.07), 540+60*math.Sin(t*0.05), 400)
	l.drift(dst, t, 0.6)
	bars(dst, pageBar)
}

// brand draws the small logo in the upper right corner of a page.
func (g *Game) brand(dst *ebiten.Image, shown float64) {
	p := g.image("ui/logo-small.png")
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(pageLeft+pageWidth-float64(p.Bounds().Dx()), 92)
	op.ColorScale.ScaleAlpha(float32(shown))
	dst.DrawImage(p, op)
}

type casting struct {
	title string
	look  *look
}

// frame draws what all screens with text have in common.
func (g *Game) frame(dst *ebiten.Image, label, title string, l *look) {
	g.space(dst, l, seconds())
	pen(dst, label, g.text.body, pageLeft, 84, text.AlignStart, l.label)
	drawLetters(dst, g.lettering(title, l), pageLeft-2, 102, 3, 10, 1)
	vector.FillRect(dst, pageLeft, 170, pageWidth, 2, l.bottom, false)
	g.brand(dst, 1)
}

// lettering returns the letters of a page's title.
func (g *Game) lettering(title string, l *look) []letter {
	key := casting{title, l}
	if g.letters[key] == nil {
		g.letters[key] = cast(title, l, g.text.large)
	}
	return g.letters[key]
}

// foot writes the keys into the lower bar.
func (g *Game) foot(dst *ebiten.Image, keys string) {
	pen(dst, keys, g.text.small, ScreenWidth/2, ScreenHeight-40, text.AlignCenter, grey)
}

// corners marks a rectangle.
func corners(dst *ebiten.Image, left, top, width, height, out float64, c color.RGBA) {
	x0, y0, x1, y1 := float32(left-out), float32(top-out), float32(left+width+out), float32(top+height+out)
	const long, wide = 22, 2
	for _, p := range [][4]float32{{x0, y0, long, wide}, {x0, y0, wide, long}, {x1 - long, y0, long, wide}, {x1 - wide, y0, wide, long},
		{x0, y1 - wide, long, wide}, {x0, y1 - long, wide, long}, {x1 - long, y1 - wide, long, wide}, {x1 - wide, y1 - long, wide, long}} {
		vector.FillRect(dst, p[0], p[1], p[2], p[3], c, false)
	}
}

// ramp draws a rectangle whose colour vanishes towards the right.
func (g *Game) ramp(dst *ebiten.Image, x, y, width, height float64, c color.RGBA) {
	if g.fading == nil {
		p := image.NewRGBA(image.Rect(0, 0, 256, 1))
		for i := range 256 {
			p.SetRGBA(i, 0, faded(white, 1-float64(i)/255))
		}
		g.fading = ebiten.NewImageFromImage(p)
	}
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(width/256, height)
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(c)
	dst.DrawImage(g.fading, op)
}

// preview returns a level from above in half its size.
func (g *Game) preview(number int) *ebiten.Image {
	if p := g.previews[number]; p != nil {
		return p
	}
	full := g.background
	if g.level == nil || g.level.Number != number || full == nil {
		l, err := g.assets.LoadNumber(assets.FS, number)
		if err != nil {
			g.fail(err)
			return ebiten.NewImage(1, 1)
		}
		full = ebiten.NewImageFromImage(paint(g.assets, l))
		defer full.Deallocate()
	}
	p := ebiten.NewImage(FieldWidth/2, FieldHeight/2)
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(0.5, 0.5)
	p.DrawImage(full, op)
	g.previews[number] = p
	return p
}

// drawPreview draws a level in a frame and returns the position below it.
func (g *Game) drawPreview(dst *ebiten.Image, number int, x, y, width float64) float64 {
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(width/(FieldWidth/2), width/(FieldWidth/2))
	op.GeoM.Translate(x, y)
	op.ColorScale.Scale(0.85, 0.84, 0.9, 1)
	dst.DrawImage(g.preview(number), op)
	height := width * FieldHeight / FieldWidth
	corners(dst, x, y, width, height, 5, orbit.bottom)
	return y + height + 20
}

// table writes numbers below each other and returns the position below them.
func (g *Game) table(dst *ebiten.Image, rows []number, x, y, width float64) float64 {
	for _, r := range rows {
		pen(dst, r.label, g.text.normal, x, y, text.AlignStart, orbit.label)
		pen(dst, sprint(r.value), g.text.normal, x+width, y, text.AlignEnd, white)
		vector.FillRect(dst, float32(x), float32(y+31), float32(width), 1, faded(orbit.bottom, 0.35), false)
		y += 40
	}
	return y
}

// fit shortens a text to a width.
func fit(s string, face *text.GoTextFace, width float64) string {
	if text.Advance(s, face) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && text.Advance(string(r)+"…", face) > width {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

// tail returns the end of a text that fits a width.
func tail(s string, face *text.GoTextFace, width float64) string {
	r := []rune(s)
	for len(r) > 0 && text.Advance(string(r), face) > width {
		r = r[1:]
	}
	return string(r)
}

// blink is a cursor.
func blink() string {
	if time.Now().UnixMilli()/500%2 == 0 {
		return "_"
	}
	return " "
}
