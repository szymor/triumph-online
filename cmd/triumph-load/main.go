// Command triumph-load runs full rooms without graphics, to find out how many a server can hold.
package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/sim"
)

type room struct {
	world  *sim.World
	inputs [sim.MaxPlayers]sim.Input
	rand   *rand.Rand
	seed   uint64
}

func main() {
	rooms := flag.Int("rooms", 100, "rooms to run")
	seconds := flag.Int("seconds", 120, "game time for each room")
	limit := flag.Int("cap", 50, "most troops, and most bugs, in a room")
	file := flag.String("level", "levels/1-desert-canyon.json", "level to play")
	flag.Parse()

	a, err := level.LoadAssets(assets.FS)
	if err != nil {
		log.Fatal(err)
	}
	l, err := a.Load(assets.FS, *file)
	if err != nil {
		log.Fatal(err)
	}
	rules := sim.NewRules(a)
	base := heap()
	fmt.Printf("shared by all rooms: %.1f MB\n", float64(base)/1e6)

	start := func(seed uint64) *sim.World {
		return sim.New(rules, l, sim.Config{Players: sim.MaxPlayers, Difficulty: 5, Cap: *limit, Seed: seed})
	}
	all := make([]room, *rooms)
	for i := range all {
		seed := uint64(i)
		all[i] = room{world: start(seed), rand: rand.New(rand.NewPCG(seed, 1)), seed: seed}
	}

	workers := runtime.GOMAXPROCS(0)
	ticks := *seconds * sim.TicksPerSecond
	slowest := make([][]time.Duration, workers)
	var memory uint64
	var elapsed time.Duration
	// Two halves, so that memory is also measured while the rooms are busy.
	for half := range 2 {
		began := time.Now()
		var wg sync.WaitGroup
		for w := range workers {
			wg.Go(func() {
				for t := range ticks / 2 {
					for i := w; i < len(all); i += workers {
						before := time.Now()
						all[i].step(half*ticks/2+t, len(all), start)
						slowest[w] = append(slowest[w], time.Since(before))
					}
				}
			})
		}
		wg.Wait()
		elapsed += time.Since(began)
		memory = max(memory, heap()-base)
	}

	times := slices.Concat(slowest...)
	var total time.Duration
	for _, t := range times {
		total += t
	}
	slices.Sort(times)
	perTick := total / time.Duration(len(times))
	load := perTick.Seconds() * sim.TicksPerSecond
	fmt.Printf("%d rooms, %d s of play each, %d threads, took %.1f s\n", *rooms, *seconds, workers, elapsed.Seconds())
	fmt.Printf("one tick of one room: average %v, 99%% under %v, slowest %v\n", perTick, times[len(times)*99/100],
		times[len(times)-1])
	fmt.Printf("one room uses %.2f%% of a thread and %.0f kB\n", load*100, float64(memory)/float64(*rooms)/1e3)
	fmt.Printf("rooms per thread at 50%% load: %.0f\n", 0.5/load)
}

// step advances a room by one tick. The players press random buttons, and a finished mission starts again.
func (r *room) step(tick, spacing int, start func(uint64) *sim.World) {
	if tick%25 == 0 {
		for i := range r.inputs {
			r.inputs[i] = sim.Input{Buttons: sim.Buttons(r.rand.IntN(64)), Aim: uint8(r.rand.IntN(33))}
		}
	}
	if r.world.Over {
		r.seed += uint64(spacing)
		r.world = start(r.seed)
	}
	r.world.Step(r.inputs[:])
}

func heap() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}
