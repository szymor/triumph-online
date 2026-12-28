package client

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/szymor/triumph-online/internal/protocol"
)

const (
	chatLines = 30
	chatShort = 6 // during a battle
	chatShown = 8 * time.Second
)

type chatLine struct {
	id         int // of the player, on a server
	from, text string
	team       bool
	at         time.Time
}

// textBox is a line that the player types.
type textBox struct {
	text string
	most int // runes
}

func (b *textBox) update() {
	b.typed(string(ebiten.AppendInputChars(nil)))
	if repeating(ebiten.KeyBackspace) {
		_, size := utf8.DecodeLastRuneInString(b.text)
		b.text = b.text[:len(b.text)-size]
	}
}

func (b *textBox) typed(s string) {
	r := append([]rune(b.text), []rune(s)...)
	b.text = string(r[:min(len(r), b.most)])
}

func entered() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter)
}

// chat is a text box and the last few messages.
type chat struct {
	textBox
	open  bool
	team  bool // write to the own team only
	lines []chatLine
}

func newChat() chat { return chat{textBox: textBox{most: protocol.MaxChat}} }

// update returns a message when the player has finished one.
func (c *chat) update() (message string) {
	c.textBox.update()
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyTab):
		c.team = !c.team
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		c.open, c.text = false, ""
	case entered():
		message = strings.TrimSpace(c.text)
		c.open, c.text = false, ""
	}
	return message
}

func (c *chat) add(l chatLine) {
	l.at = time.Now()
	c.lines = append(c.lines, l)
	c.lines = c.lines[max(0, len(c.lines)-chatLines):]
}

// repeating reports a key press, and then more of them while the key is held.
func repeating(k ebiten.Key) bool {
	d := inpututil.KeyPressDuration(k)
	return d == 1 || d > 20 && d%2 == 0
}
