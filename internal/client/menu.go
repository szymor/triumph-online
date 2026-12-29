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
	note   string // in grey, between the label and the value
	below  string // in small letters, under the label
}

type menu struct {
	items  []item
	chosen int
	top    int // of the first line
	left   int
	width  int
	dense  bool // smaller lines, for long menus
	apart  int  // how many of the last lines stand apart from the others
	tall   int  // the height of a line, if it is not the usual one
	mx, my int
	opened bool // a pointer that rests on a new menu chooses nothing
}

func (m *menu) rect(i int) image.Rectangle {
	height := 46
	if m.dense {
		height = 38
	}
	if m.tall > 0 {
		height = m.tall
	}
	y := m.top + i*height
	for n := range m.items[:min(i, len(m.items))] {
		if m.items[n].below != "" {
			y += belowHeight
		}
	}
	if m.apart > 0 && i >= len(m.items)-m.apart {
		y += 18
	}
	if i < len(m.items) && m.items[i].below != "" {
		height += belowHeight
	}
	return image.Rect(m.left, y, m.left+m.width, y+height-4)
}

const belowHeight = 24

// bottom is the position below the last line.
func (m *menu) bottom() int { return m.rect(len(m.items)).Min.Y }

func (m *menu) update() {
	n := len(m.items)
	if n == 0 {
		return
	}
	m.chosen = min(m.chosen, n-1)
	switch {
	case steered(moveUp):
		m.chosen = (m.chosen + n - 1) % n
	case steered(moveDown):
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
	enter := accepted()
	switch {
	case i.change != nil && (steered(moveLeft) || clicked && right):
		i.change(-1)
	case i.change != nil && (steered(moveRight) ||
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
		if i.below != "" {
			h -= belowHeight
			pen(dst, fit(i.below, g.text.small, w-32), g.text.small, x+18, y+h-3, text.AlignStart, v)
		}
		y += (h - face.Size*1.25) / 2
		pen(dst, i.label, face, x+18, y, text.AlignStart, c)
		if i.note != "" {
			pen(dst, i.note, g.text.body, x+w*0.58, y+2, text.AlignEnd, grey)
		}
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
