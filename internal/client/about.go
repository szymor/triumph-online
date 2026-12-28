package client

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// remakeCredit follows the original author's name in the ending.
const remakeCredit = "\n\nTRIUMPH ONLINE, THE REMAKE\n\nSzymon Morawski"

const aboutOriginal = `Triumph! War 2099 is a game from 2001 about full-scale war between man and alien. One to four commanders shared a computer and led an army that did most of the fighting, through nine missions against the Kratte bugs.

Anthony Lopes of Darksun Games made its graphics, sounds, code, characters and levels. The music came from various online sources.`

const aboutRemake = `Triumph Online is a new program that follows the original's rules, and uses its graphics, sounds, music and levels. It adds skirmishes, games over the internet, bots and new screens.

It is an unofficial fan project, not affiliated with or endorsed by the original's author.

The code is free software under the GNU GPL, version 3. The original's material is not covered by it.`

// aboutColumns are the two halves of the page.
var aboutColumns = [...]struct{ label, name, author, role, text string }{
	{"THE ORIGINAL", "Triumph! War 2099", "Anthony Lopes", "Darksun Games, 2001", aboutOriginal},
	{"THE REMAKE", "Triumph Online", "Szymon Morawski", "Unofficial fan project", aboutRemake},
}

const (
	aboutGap   = 66
	aboutWidth = (pageWidth - aboutGap) / 2
	aboutText  = pageTop + 160
)

func (g *Game) about() {
	g.screen = aboutShown
	g.sound.play("menu1")
}

func (g *Game) updateAbout() {
	if anyKey() || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		g.sound.play("joint4")
		g.title()
	}
}

func (g *Game) drawAbout(dst *ebiten.Image) {
	g.frame(dst, "TRIUMPH ONLINE", "ABOUT", orbit)
	for i, c := range aboutColumns {
		x := float64(pageLeft + i*(aboutWidth+aboutGap))
		pen(dst, c.label, g.text.body, x, pageTop+8, text.AlignStart, orbit.label)
		pen(dst, c.name, g.text.menu, x, pageTop+34, text.AlignStart, white)
		pen(dst, c.author, g.text.normal, x, pageTop+82, text.AlignStart, yellow)
		pen(dst, c.role, g.text.body, x, pageTop+114, text.AlignStart, grey)
		vector.FillRect(dst, float32(x), aboutText-14, aboutWidth, 1, faded(orbit.bottom, 0.5), false)
		g.paragraph(dst, c.text, g.text.body, x, aboutText, aboutWidth)
	}
	g.foot(dst, "Press any key to go back")
}
