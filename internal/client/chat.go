package client

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	chatLength = 100 // runes in one message
	chatLines  = 6
	chatShown  = 8 * time.Second
)

type chatLine struct {
	from, text string
	at         time.Time
}

// chat is a text box and the last few messages. For now, messages only go to the player's own screen.
type chat struct {
	open  bool
	text  string
	lines []chatLine
}

func (c *chat) update(name string) {
	c.typed(string(ebiten.AppendInputChars(nil)))
	if repeating(ebiten.KeyBackspace) {
		_, size := utf8.DecodeLastRuneInString(c.text)
		c.text = c.text[:len(c.text)-size]
	}
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		c.open, c.text = false, ""
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter), inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
		if text := strings.TrimSpace(c.text); text != "" {
			c.add(name, text)
		}
		c.open, c.text = false, ""
	}
}

func (c *chat) typed(s string) {
	r := append([]rune(c.text), []rune(s)...)
	c.text = string(r[:min(len(r), chatLength)])
}

func (c *chat) add(from, text string) {
	c.lines = append(c.lines, chatLine{from, text, time.Now()})
	c.lines = c.lines[max(0, len(c.lines)-chatLines):]
}

// repeating reports a key press, and then more of them while the key is held.
func repeating(k ebiten.Key) bool {
	d := inpututil.KeyPressDuration(k)
	return d == 1 || d > 20 && d%2 == 0
}
