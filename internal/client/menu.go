package client

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// item is one line of a menu. It either does something or has a value that can be changed.
type item struct {
	label  string
	act    func()
	value  func() string
	change func(by int)
	hint   string // explains the line, in the options
}

type menu struct {
	items  []item
	chosen int
	top    int // of the first line
	left   int
	width  int
	dense  bool // smaller lines, for long menus
	mx, my int
	opened bool // a pointer that rests on a new menu chooses nothing
}

func (m *menu) rect(i int) image.Rectangle {
	height := 46
	if m.dense {
		height = 38
	}
	y := m.top + i*height
	return image.Rect(m.left, y, m.left+m.width, y+height-4)
}

// bottom is the position below the last line.
func (m *menu) bottom() int { return m.rect(len(m.items)).Min.Y }

func (m *menu) update() {
	n := len(m.items)
	if n == 0 {
		return
	}
	m.chosen = min(m.chosen, n-1)
	switch {
	case repeating(ebiten.KeyArrowUp), repeating(ebiten.KeyW):
		m.chosen = (m.chosen + n - 1) % n
	case repeating(ebiten.KeyArrowDown), repeating(ebiten.KeyS):
		m.chosen = (m.chosen + 1) % n
	}
	x, y := ebiten.CursorPosition()
	moved := m.opened && (x != m.mx || y != m.my)
	m.mx, m.my, m.opened = x, y, true
	left := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	right := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight)
	clicked := false
	for i := range m.items {
		if image.Pt(x, y).In(m.rect(i)) && (moved || left || right) {
			m.chosen, clicked = i, left || right
		}
	}
	i := m.items[m.chosen]
	enter := inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace)
	switch {
	case i.change != nil && (repeating(ebiten.KeyArrowLeft) || repeating(ebiten.KeyA) || clicked && right):
		i.change(-1)
	case i.change != nil && (repeating(ebiten.KeyArrowRight) || repeating(ebiten.KeyD) ||
		i.act == nil && (clicked && left || enter)):
		i.change(1)
	case i.act != nil && (clicked && left || enter):
		i.act()
	}
}

func (g *Game) drawMenu(dst *ebiten.Image, m *menu) {
	face := g.text.menu
	if m.dense {
		face = g.text.normal
	}
	for n, i := range m.items {
		r := m.rect(n)
		x, y, w, h := float64(r.Min.X), float64(r.Min.Y), float64(r.Dx()), float64(r.Dy())
		c, v := orbit.label, white
		if n == m.chosen {
			c, v = white, yellow
			g.ramp(dst, x, y, w, h, faded(friend, 0.38))
			vector.FillRect(dst, float32(x), float32(y), 4, float32(h), yellow, false)
		}
		y += (h - face.Size*1.25) / 2
		pen(dst, i.label, face, x+18, y, text.AlignStart, c)
		if i.value != nil {
			s := i.value()
			if i.change != nil {
				s = "‹ " + s + " ›"
			}
			free := w - 60 - text.Advance(i.label, face)
			pen(dst, fit(s, face, free), face, x+w-14, y, text.AlignEnd, v)
		}
	}
}
