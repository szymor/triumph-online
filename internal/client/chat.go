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

	// During a battle
	chatShort = 5  // messages
	chatOpen  = 10 // messages while the player writes
	chatFresh = 20 * time.Second
	chatShown = 2 * time.Minute
	chatFades = time.Second // how long each change takes
	chatOld   = 0.75        // how visible a message is that is no longer fresh
)

type chatLine struct {
	id         int // of the player, on a server
	slot       int // of the player, in a room or a game. Otherwise -1
	from, text string
	team       bool
	at         time.Time
}

// visible tells how much of a message can be seen during a battle, from 0 to 1.
func (l *chatLine) visible(now time.Time) float64 {
	age := now.Sub(l.at)
	part := func(from time.Duration) float64 { return min(max(float64(age-from)/float64(chatFades), 0), 1) }
	return (1 - (1-chatOld)*part(chatFresh)) * (1 - part(chatShown-chatFades))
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
