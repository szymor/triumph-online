package client

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/colorm"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// What the intro and the finale of a game have in common.

// letter is a letter of the title, coloured from top to bottom.
type letter struct {
	picture *ebiten.Image
	width   float64
}

// look is the style of a finale or an intro.
type look struct {
	top, bottom       color.RGBA // of the title
	label             color.RGBA
	edge              color.RGBA // tints the edges of the picture
	motes             [3]color.RGBA
	rise              bool // embers rise, ash falls
	flash             bool
	hue               float64 // turns the colours of the picture
	saturation, light float64
	red, blue         float64
	sound             string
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

// film draws the battle through a camera. The panels leave the screen when the camera moves closer.
func (g *Game) film(dst *ebiten.Image, l *look, strength, zoom, x, y float64) {
	if side := ScreenWidth/2 - FieldWidth/2*zoom; side > 0 {
		g.drawPanels(dst, PanelWidth-side)
		vector.FillRect(dst, 0, 0, ScreenWidth, ScreenHeight, faded(color.RGBA{A: 255}, 0.5*strength), false)
	}
	g.camera(dst, g.field(), l, strength, zoom, x, y)
}

// camera draws a picture as seen by a camera that looks at a point. A zoom of 1 shows the picture in its own size. strength
// tells how much of the look's colours to use.
func (g *Game) camera(dst, picture *ebiten.Image, l *look, strength, zoom, x, y float64) {
	if g.edges == nil {
		g.edges = edges()
	}
	// The camera shows nothing outside of the picture, unless the picture is smaller than the screen.
	within := func(at, view, size float64) float64 {
		if view >= size {
			return size / 2
		}
		return max(view/2, min(size-view/2, at))
	}
	x = within(x, ScreenWidth/zoom, float64(picture.Bounds().Dx()))
	y = within(y, ScreenHeight/zoom, float64(picture.Bounds().Dy()))
	op := &colorm.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-x, -y)
	op.GeoM.Scale(zoom, zoom)
	op.GeoM.Translate(ScreenWidth/2, ScreenHeight/2)
	var c colorm.ColorM
	towards := func(v float64) float64 { return 1 + (v-1)*strength }
	c.ChangeHSV(l.hue*strength, towards(l.saturation), towards(l.light))
	c.Scale(towards(l.red), 1, towards(l.blue), 1)
	colorm.DrawImage(dst, picture, c, op)

	tint := &ebiten.DrawImageOptions{}
	tint.ColorScale.ScaleWithColor(l.edge)
	tint.ColorScale.ScaleAlpha(float32(0.75 * strength))
	dst.DrawImage(g.edges, tint)
}

// drift draws the embers, ash or dust in the air.
func (l *look) drift(dst *ebiten.Image, t, shown float64) {
	for i := range 70 {
		way := chance(i+7)*ScreenHeight + t*(20+50*chance(i))
		y := math.Mod(way, ScreenHeight)
		if l.rise {
			y = ScreenHeight - y
		}
		x := math.Mod(chance(i+99)*ScreenWidth+18*math.Sin(t*1.3+float64(i))+ScreenWidth, ScreenWidth)
		size := float32(1.2 + 2.6*chance(i+50))
		vector.FillRect(dst, float32(x), float32(y), size, size, faded(l.motes[i%3], shown*(0.35+0.6*chance(i+3))), false)
	}
}

// filmBar is the height of the bars during a battle.
const filmBar = 88

// bars draws the black bars of a film above and below the picture.
func bars(dst *ebiten.Image, height float64) {
	h := float32(height)
	vector.FillRect(dst, 0, 0, ScreenWidth, h, color.Black, false)
	vector.FillRect(dst, 0, ScreenHeight-h, ScreenWidth, h, color.Black, false)
}

// band darkens the middle, which keeps the text readable.
func band(dst *ebiten.Image, shown float64) {
	const top, height = 270, 250
	for y := range height {
		h := float64(y) / height
		vector.FillRect(dst, 0, float32(top+y), ScreenWidth, 1,
			faded(color.RGBA{A: 255}, 0.6*shown*min(1, h/0.35, (1-h)/0.25)), false)
	}
}

// drawTitle lets the letters appear and drift together. shown is less than 1 when the title vanishes.
func drawTitle(dst *ebiten.Image, letters []letter, t, shown float64) {
	gap := 26 - 22*ease(part(t, 0, 1.65))
	width := -gap
	for _, l := range letters {
		width += l.width + gap
	}
	drawLetters(dst, letters, (ScreenWidth-width)/2, 300, gap, t, shown)
}

func drawLetters(dst *ebiten.Image, letters []letter, x, y, gap, t, shown float64) {
	for i, l := range letters {
		late := float64(i) * 0.03
		a := float32(part(t, late, late+0.6) * shown)
		for _, shadow := range []bool{true, false} {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(x, y)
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
func cast(title string, l *look, face *text.GoTextFace) []letter {
	var out []letter
	m := face.Metrics()
	h := int(math.Ceil(m.HAscent + m.HDescent))
	top := m.HAscent - m.CapHeight
	for _, r := range title {
		s := string(r)
		w := text.Advance(s, face)
		p := ebiten.NewImage(int(math.Ceil(w))+4, h)
		text.Draw(p, s, face, nil)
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
			p.SetRGBA(x, y, faded(white, part(d, 0.45*ScreenHeight, 0.62*ScreenWidth)))
		}
	}
	return ebiten.NewImageFromImage(p)
}

// fade writes centred text that is partly transparent.
func fade(dst *ebiten.Image, s string, face *text.GoTextFace, x, y float64, c color.RGBA, a float64) {
	fadeAt(dst, s, face, x, y, text.AlignCenter, c, a)
}

func fadeAt(dst *ebiten.Image, s string, face *text.GoTextFace, x, y float64, align text.Align, c color.RGBA, a float64) {
	for _, shadow := range []bool{true, false} {
		op := &text.DrawOptions{}
		op.PrimaryAlign = align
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
