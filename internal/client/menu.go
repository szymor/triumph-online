package client

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// item is one line of a menu. It either does something or has a value that can be changed.
type item struct {
	label  string
	act    func()
	value  func() string
	change func(by int)
}

type menu struct {
	items  []item
	chosen int
	top    int // of the first line
	left   int // of the labels. 0 centres them
	mx, my int
	opened bool // a pointer that rests on a new menu chooses nothing
}

const lineHeight = 44

func (m *menu) rect(i int) image.Rectangle {
	y := m.top + i*lineHeight
	if m.left == 0 {
		return image.Rect(ScreenWidth/2-200, y, ScreenWidth/2+200, y+lineHeight-4)
	}
	return image.Rect(m.left-10, y, ScreenWidth-m.left+10, y+lineHeight-4)
}

func (m *menu) update() {
	n := len(m.items)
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
	for n, i := range m.items {
		c := color.Color(white)
		if n == m.chosen {
			c = yellow
		}
		r := m.rect(n)
		y := float64(r.Min.Y + 4)
		if m.left == 0 {
			write(dst, i.label, g.text.menu, ScreenWidth/2, y, text.AlignCenter, c)
			continue
		}
		write(dst, i.label, g.text.menu, float64(m.left), y, text.AlignStart, c)
		if i.value != nil {
			v := i.value()
			if i.change != nil {
				v = "‹ " + v + " ›"
			}
			write(dst, v, g.text.menu, float64(ScreenWidth-m.left), y, text.AlignEnd, c)
		}
	}
}
