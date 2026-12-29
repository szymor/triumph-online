package server

import "github.com/szymor/triumph-online/internal/sim"

const (
	slack       = 25                      // ticks that a frame may take longer than usual
	usualWindow = 10 * sim.TicksPerSecond // for how long the fastest answer counts
	slowest     = 5                       // sends every fifth frame, 5 a second
	calm        = 15 * sim.TicksPerSecond // without a pause, before it tries to send more again
)

// pace decides whether a player gets the next frame. The network takes in much more than it delivers:
// on a slow line, frames would wait there for seconds and arrive when they are old. So the server only
// goes on while the player confirms the frames in time. Leaving some out costs little, because every
// frame says everything that has changed since the last one. If one pause follows another, the line is
// too slow, and fewer frames at an even pace look better than many between pauses.
type pace struct {
	sent   []int // ticks of the frames without an answer
	pause  bool
	paused int // when, or zero
	leave  int // how many frames it leaves out after each one
	left   int // how many of them it has left out

	usual, next int // the fastest answer lately, and in this window, in ticks plus one
	since       int
}

// confirm notes at a tick that the player has got every frame up to another one.
func (p *pace) confirm(frame, now int) {
	n := 0
	for n < len(p.sent) && p.sent[n] <= frame {
		n++
	}
	if n == 0 {
		return
	}
	took := now - p.sent[n-1] + 1
	p.sent = p.sent[n:]
	if p.next == 0 || took < p.next {
		p.next = took
	}
	if now-p.since > usualWindow {
		p.usual, p.next, p.since = p.next, 0, now
	} else if p.usual == 0 || took < p.usual {
		p.usual = took
	}
}

// ready reports whether to send a frame now. After a pause, it waits until everything has arrived. That
// empties the network, so the next answer shows again how fast the line really is.
func (p *pace) ready(now int) bool {
	if p.leave > 0 && now-p.paused > calm {
		p.leave--
		p.paused = now
	}
	if len(p.sent) == 0 {
		p.pause = false
		return p.due()
	}
	usual := p.usual
	if usual == 0 {
		usual = sim.TicksPerSecond / 2 // nothing is known yet
	}
	if now-p.sent[0] > usual+slack && !p.pause {
		p.pause = true
		if p.paused > 0 && now-p.paused < calm {
			p.leave = min(p.leave+1, slowest-1)
		}
		p.paused = now
	}
	return !p.pause && p.due()
}

func (p *pace) due() bool {
	p.left++
	return p.left > p.leave
}

func (p *pace) add(now int) {
	p.sent = append(p.sent, now)
	p.left = 0
}
