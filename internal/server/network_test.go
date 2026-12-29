package server

import (
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/session"
	"github.com/szymor/triumph-online/internal/sim"
)

// line simulates one direction of a TCP connection, in ticks. What is lost is sent again, and
// everything behind it has to wait for it.
type line struct {
	delay, jitter float64
	loss          float64 // share of the messages
	speed         float64 // bytes per tick, or 0 for no limit
	rand          *rand.Rand

	queue  []parcel
	free   float64 // when the wire has sent everything
	latest float64
	bytes  int
}

type parcel struct {
	data []byte
	due  float64
}

func (l *line) send(data []byte, now int) {
	const overhead = 50 // headers
	l.bytes += len(data) + overhead
	l.free = max(l.free, float64(now))
	if l.speed > 0 {
		l.free += float64(len(data)+overhead) / l.speed
	}
	due := l.free + l.delay + l.jitter*l.rand.Float64()
	if l.rand.Float64() < l.loss {
		due += 2*l.delay + 10 // at least 200 ms until the sender notices
	}
	l.latest = max(l.latest, due)
	l.queue = append(l.queue, parcel{data, l.latest})
}

// take returns what has arrived. Nothing gets through while the line is frozen.
func (l *line) take(now int, frozen bool) (out [][]byte) {
	for !frozen && len(l.queue) > 0 && l.queue[0].due <= float64(now) {
		out = append(out, l.queue[0].data)
		l.queue = l.queue[1:]
	}
	return out
}

// condition is a kind of connection, and how well the game has to work with it.
type condition struct {
	name               string
	delay, jitter      float64
	loss, speed        float64
	freezes            int // ticks that the connection stands still, every 15 s
	lag, frozen, jumps float64
}

type quality struct {
	lag      float64 // how old the picture is on average, in ms
	worst    float64 // 99 % are not older
	frozen   float64 // share of the time in which the picture stands still
	jumps    float64 // of the player's own commander, per minute
	recovery float64 // ms from the end of a freeze until the picture is as fresh as before
	rate     float64 // kB/s to the player
}

// play runs a real game of the server and a real client, with a simulated connection between them.
func (v condition) play(t *testing.T, a *level.Assets, rules *sim.Rules, l *level.Level, seed uint64) (q quality) {
	w := sim.New(rules, l, sim.Config{Mode: sim.Survival, Players: 2, Difficulty: 1, Cap: 50, Seed: seed})
	g := newGame(w, protocol.Settings{}, make([]string, 2), time.Second/sim.TicksPerSecond)
	c := &client{out: make(chan message, queueLength), cancel: func() { t.Fatal("the server gave up") }}
	g.attach(0, c)
	g.loaded(0, c)

	r := rand.New(rand.NewPCG(seed, 9))
	up := &line{delay: v.delay, jitter: v.jitter, loss: v.loss, rand: r}
	down := &line{delay: v.delay, jitter: v.jitter, loss: v.loss, speed: v.speed, rand: r}
	now := 0
	remote := session.NewRemote(a, rules, l, 0, func(b []byte) { up.send(b, now) })
	var in sim.Input
	var lags []float64
	still, steps, jumps, recovering, recoveries := 0, 0, 0, 0, 0
	usual, last, shownTick := 0.0, 0, 0
	const ticks = 90 * sim.TicksPerSecond
	for now = range ticks {
		frozen := v.freezes > 0 && now%(15*sim.TicksPerSecond) >= 15*sim.TicksPerSecond-v.freezes
		for _, b := range up.take(now, frozen) {
			receive(t, g, c, b)
		}
		g.step()
		// The system takes messages from the server as long as its buffer has room.
		waiting := 0
		for _, p := range down.queue {
			waiting += len(p.data)
		}
		for len(c.out) > 0 && waiting < 200_000 {
			m := <-c.out
			waiting += len(m.data)
			down.send(m.data, now)
		}
		for _, b := range down.take(now, frozen) {
			if err := remote.Receive(b); err != nil {
				t.Fatal(err)
			}
		}
		if !remote.Ready() {
			continue
		}
		if r.IntN(25) == 0 {
			in = sim.Input{Buttons: sim.Buttons(r.IntN(32)), Aim: uint8(r.IntN(33))}
		}
		remote.Step(in)
		f := remote.Frame()
		if s := f.Body(0); s != nil {
			if math.Hypot(s.X-s.PrevX, s.Y-s.PrevY) > 9 {
				jumps++
			}
		}
		lag := float64(now + 1 - f.Tick)
		if now > 5*sim.TicksPerSecond {
			steps++
			lags = append(lags, lag)
			if now-last > 4 { // two frames are missing
				still++
			}
			if usual == 0 || !frozen && recovering == 0 {
				usual += (lag - usual) * 0.02
			}
			if frozen {
				recovering = 1
			} else if recovering > 0 {
				if recovering++; lag <= usual+5 {
					q.recovery += float64(recovering)
					recoveries++
					recovering = 0
				}
			}
		}
		if f.Tick != shownTick {
			shownTick, last = f.Tick, now
		}
	}
	const ms = 1000 / sim.TicksPerSecond
	for _, v := range lags {
		q.lag += v * ms / float64(len(lags))
	}
	slices.Sort(lags)
	q.worst = lags[len(lags)*99/100] * ms
	q.frozen = float64(still) / float64(steps)
	q.jumps = float64(jumps) / (ticks / sim.TicksPerSecond / 60.0)
	if recoveries > 0 {
		q.recovery *= ms / float64(recoveries)
	}
	q.rate = float64(down.bytes) / (ticks / sim.TicksPerSecond) / 1000
	return q
}

func (q quality) String() string {
	return fmt.Sprintf("%4.0f ms late, 99%% under %5.0f ms; still for %4.1f%% of the time; %4.1f jumps a minute; %4.0f ms to recover; %.1f kB/s",
		q.lag, q.worst, 100*q.frozen, q.jumps, q.recovery, q.rate)
}

// The limits are what the game reached when this was written, with some room.
var conditions = []condition{
	{name: "good", delay: 1, jitter: 0.5, lag: 150, frozen: 0.01},
	{name: "far away", delay: 5, jitter: 1, lag: 240, frozen: 0.01},
	{name: "jitter", delay: 2, jitter: 8, lag: 300, frozen: 0.01},
	{name: "1% loss", delay: 2, jitter: 1, loss: 0.01, lag: 330, frozen: 0.05},
	{name: "5% loss", delay: 2, jitter: 1, loss: 0.05, lag: 480, frozen: 0.1},
	{name: "0.5 s freezes", delay: 2, jitter: 1, freezes: 25, lag: 250, frozen: 0.06},
	{name: "2 s freezes", delay: 2, jitter: 1, freezes: 100, lag: 550, frozen: 0.22},
	{name: "6 kB/s", delay: 2, jitter: 1, speed: 120, lag: 500, frozen: 0.1},
	{name: "4 kB/s", delay: 2, jitter: 1, speed: 80, lag: 900, frozen: 0.25},
	{name: "2 kB/s", delay: 2, jitter: 1, speed: 40, lag: 1300, frozen: 0.7},
}

func TestBadConnections(t *testing.T) {
	a, err := level.LoadAssets(assets.FS)
	if err != nil {
		t.Fatal(err)
	}
	l, err := a.Load(assets.FS, "levels/1-desert-canyon.json")
	if err != nil {
		t.Fatal(err)
	}
	rules := sim.NewRules(a)
	for _, v := range conditions {
		t.Run(v.name, func(t *testing.T) {
			q := v.play(t, a, rules, l, 1)
			t.Log(q)
			if q.lag > v.lag || q.frozen > v.frozen || q.jumps > 3 {
				t.Errorf("too bad: want at most %.0f ms and still for %.0f%% of the time", v.lag, 100*v.frozen)
			}
		})
	}
}

// throttle passes a connection on, but lets only some bytes per second through to the client. What waits
// fills the buffers of the system, as on a real slow line.
func throttle(t *testing.T, address string, speed int) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			a, err := ln.Accept()
			if err != nil {
				return
			}
			b, err := net.Dial("tcp", strings.TrimPrefix(address, "ws://"))
			if err != nil {
				a.Close()
				return
			}
			go func() {
				defer b.Close()
				_, _ = io.Copy(b, a)
			}()
			go func() {
				defer a.Close()
				piece := make([]byte, speed/20)
				for {
					n, err := b.Read(piece)
					if err != nil {
						return
					}
					time.Sleep(time.Duration(n) * time.Second / time.Duration(speed))
					if _, err := a.Write(piece[:n]); err != nil {
						return
					}
				}
			}()
		}
	}()
	return "ws://" + ln.Addr().String()
}

// TestSlowLine plays over real sockets with 2 kB/s, a third of what the game would like to have.
func TestSlowLine(t *testing.T) {
	t.Parallel()
	a, err := level.LoadAssets(assets.FS)
	if err != nil {
		t.Fatal(err)
	}
	s, address := start(t, Defaults(), 1)
	p := connect(t, throttle(t, address, 2000), "Slow", "")
	p.conn.Send(protocol.Request{Type: protocol.Create, Settings: &protocol.Settings{Mode: sim.Survival, Level: 1, Difficulty: 3, Cap: 50}})
	p.wait(protocol.InRoom)
	p.conn.Send(protocol.Request{Type: protocol.Begin})
	slot := p.wait(protocol.Started).Start.Slot
	l, err := a.Load(assets.FS, "levels/1-desert-canyon.json")
	if err != nil {
		t.Fatal(err)
	}
	remote := session.NewRemote(a, sim.NewRules(a), l, slot, p.conn.SendInputs)
	p.conn.Send(protocol.Request{Type: protocol.Loaded})
	var g *game
	s.mu.Lock()
	for _, r := range s.rooms {
		g = r.game
	}
	s.mu.Unlock()
	const seconds = 25
	sum, count, worst := 0, 0, 0
	tick := time.NewTicker(time.Second / sim.TicksPerSecond)
	defer tick.Stop()
	for n := range seconds * sim.TicksPerSecond {
		<-tick.C
		for _, e := range p.conn.Take() {
			if e.Frame != nil {
				if err := remote.Receive(e.Frame); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := p.conn.Err(); err != nil {
			t.Fatal(err)
		}
		if !remote.Ready() {
			continue
		}
		remote.Step(sim.Input{Buttons: sim.Shoot})
		if n > seconds*sim.TicksPerSecond/2 {
			g.mu.Lock()
			lag := g.world.Tick() - remote.Frame().Tick
			g.mu.Unlock()
			sum, count, worst = sum+lag, count+1, max(worst, lag)
		}
	}
	if count == 0 {
		t.Fatal("no game")
	}
	t.Logf("%d ms late, at most %d ms", sum/count*20, worst*20)
	if sum/count > 2*sim.TicksPerSecond {
		t.Error("the picture is too old")
	}
}

func receive(t *testing.T, g *game, c *client, b []byte) {
	v, err := protocol.DecodeInputs(b)
	if err != nil {
		t.Fatal(err)
	}
	g.input(0, c, v)
}
