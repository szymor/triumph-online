package session

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/sim"
)

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{
		"example.org": "ws://example.org:2099/play", " 10.0.0.1:80 ": "ws://10.0.0.1:80/play",
		"wss://example.org/": "wss://example.org/play", "[::1]": "ws://[::1]:2099/play",
		"": "", "http://example.org": "", "ws://": "", "a b": "", "me:secret@example.org": "",
	} {
		got, err := Address(in)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("Address(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
}

// TestRemoteIsSmooth plays over a simulated network with 150 ms of delay. The player's own commander
// has to answer at once and must not jump, and the others have to move evenly.
func TestRemoteIsSmooth(t *testing.T) {
	a, err := level.LoadAssets(assets.FS)
	if err != nil {
		t.Fatal(err)
	}
	l, err := a.Load(assets.FS, "levels/1-desert-canyon.json")
	if err != nil {
		t.Fatal(err)
	}
	rules := sim.NewRules(a)
	w := sim.New(rules, l, sim.Config{Mode: sim.Extermination, Players: 2, Difficulty: 1, Cap: 50, Seed: 3})
	bot := sim.NewBot(w, 1)
	r := rand.New(rand.NewPCG(1, 1))

	type packet struct {
		data []byte
		due  int
	}
	var up, down []packet
	push := func(q *[]packet, data []byte, now int) {
		due := now + 3 + r.IntN(2) // ticks: 60 to 80 ms
		if n := len(*q); n > 0 {
			due = max(due, (*q)[n-1].due)
		}
		*q = append(*q, packet{data, due})
	}
	pop := func(q *[]packet, now int) []byte {
		if len(*q) == 0 || (*q)[0].due > now {
			return nil
		}
		data := (*q)[0].data
		*q = (*q)[1:]
		return data
	}
	now := 0
	g := NewRemote(a, rules, l, 0, func(b []byte) { push(&up, b, now) })
	var e protocol.Encoder
	var waiting []sim.Input
	var last sim.Input
	used := uint32(0)

	var worst, sum float64
	steps, wrongImages, frames, jumps := 0, 0, 0, 0
	in := sim.Input{}
	for now = range 60 * sim.TicksPerSecond {
		for b := pop(&up, now); b != nil; b = pop(&up, now) {
			_, more, err := protocol.DecodeInputs(b)
			if err != nil {
				t.Fatal(err)
			}
			waiting = append(waiting, more...)
		}
		if len(waiting) > 0 {
			last, waiting = waiting[0], waiting[1:]
			used++
		}
		w.Step([]sim.Input{last, bot.Play()})
		if now%2 == 0 {
			u := protocol.Update{Own: w.Own(0), Ack: used}
			w.Frame(&u.Frame)
			push(&down, e.Encode(&u), now)
		}
		for b := pop(&down, now); b != nil; b = pop(&down, now) {
			before := g.off
			if err := g.Receive(b); err != nil {
				t.Fatal(err)
			}
			if g.alive {
				d := math.Hypot(g.off.x-before.x, g.off.y-before.y)
				worst, sum, frames = max(worst, d), sum+d, frames+1
			}
		}
		if !g.Ready() {
			continue
		}
		if r.IntN(25) == 0 {
			in = sim.Input{Buttons: sim.Buttons(r.IntN(32)), Aim: uint8(r.IntN(33))}
		}
		g.Step(in)
		f := g.Frame()
		for i := range f.Sprites {
			s := &f.Sprites[i]
			if s.Kind != sim.Troop && s.Kind != sim.Commander {
				continue
			}
			steps++
			if math.Hypot(s.X-s.PrevX, s.Y-s.PrevY) > 9 {
				jumps++
			}
		}
		if own := f.Find(f.Players[0].Commander); own != nil && g.alive && own.Image == nil {
			wrongImages++
		}
	}
	t.Logf("corrections: %.2f pixels on average, %.1f at most; %d jumps in %d steps; buffer %.1f ticks", sum/float64(frames),
		worst, jumps, steps, g.buffer)
	if frames < 100 || sum/float64(frames) > 1 {
		t.Errorf("the prediction is wrong by %.2f pixels in %d frames", sum/float64(frames), frames)
	}
	if jumps*500 > steps {
		t.Errorf("%d jumps in %d steps", jumps, steps)
	}
	if wrongImages > 0 {
		t.Errorf("%d frames without a picture of the commander", wrongImages)
	}
}
