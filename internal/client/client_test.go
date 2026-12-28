package client

import (
	"strings"
	"testing"
)

func TestAim(t *testing.T) {
	for want, d := range map[uint8][2]float64{1: {50, 0}, 9: {0, -50}, 17: {-50, 0}, 25: {0, 50}, 0: {2, 2}} {
		if got := aim(d[0], d[1]); got != want {
			t.Errorf("aim%v = %d, want %d", d, got, want)
		}
	}
}

func TestChatText(t *testing.T) {
	var c chat
	c.typed("Zażółć ")
	c.typed("gęślą jaźń")
	if c.text != "Zażółć gęślą jaźń" {
		t.Errorf("got %q", c.text)
	}
	c.typed(strings.Repeat("ż", 200))
	if n := len([]rune(c.text)); n != chatLength {
		t.Errorf("%d characters, want %d", n, chatLength)
	}
	for range 10 {
		c.add("a", "b")
	}
	if len(c.lines) != chatLines {
		t.Errorf("%d lines, want %d", len(c.lines), chatLines)
	}
}
