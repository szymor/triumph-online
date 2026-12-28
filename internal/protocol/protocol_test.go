package protocol

import (
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/sim"
)

var load = sync.OnceValues(func() (*level.Assets, error) { return level.LoadAssets(assets.FS) })

func world(t testing.TB, file string, c sim.Config) (*level.Assets, *sim.World) {
	a, err := load()
	if err != nil {
		t.Fatal(err)
	}
	l, err := a.Load(assets.FS, "levels/"+file+".json")
	if err != nil {
		t.Fatal(err)
	}
	return a, sim.New(sim.NewRules(a), l, c)
}

// TestFramesSurviveTheTrip plays games and compares every frame before and after.
func TestFramesSurviveTheTrip(t *testing.T) {
	for file, c := range map[string]sim.Config{
		"1-desert-canyon":    {Mode: sim.Versus, Players: 4, Teams: [4]int{0, 1, 2, 3}, Difficulty: 3, Cap: 50},
		"8-caves":            {Mode: sim.Campaign, Players: 2, Difficulty: 3, Cap: 50},
		"7-inside-1st-level": {Mode: sim.Survival, Players: 3, Difficulty: 5, Cap: 50},
	} {
		a, w := world(t, file, c)
		var e Encoder
		d := NewDecoder(a)
		bots := []*sim.Bot{}
		for n := range c.Players {
			bots = append(bots, sim.NewBot(w, n))
		}
		in := make([]sim.Input, len(bots))
		bytes, count := 0, 0
		for tick := range 60 * sim.TicksPerSecond {
			for i, b := range bots {
				in[i] = b.Play()
			}
			w.Step(in)
			if tick%2 != 0 {
				continue
			}
			sent := Update{Own: w.Own(1), Ack: uint32(tick)}
			w.Frame(&sent.Frame)
			message := e.Encode(&sent)
			bytes, count = bytes+len(message), count+1
			got, err := d.Decode(message)
			if err != nil {
				t.Fatalf("%s: tick %d: %v", file, tick, err)
			}
			for i := range sent.Frame.Sprites {
				if i >= len(got.Frame.Sprites) {
					t.Fatalf("%s: tick %d: %d of %d sprites", file, tick, len(got.Frame.Sprites), len(sent.Frame.Sprites))
				}
				x, y := &sent.Frame.Sprites[i], &got.Frame.Sprites[i]
				if x.ID != y.ID || x.Kind != y.Kind || x.Image != y.Image || x.Team != y.Team || x.Solid != y.Solid ||
					math.Abs(x.X-y.X) > 0.1 || math.Abs(x.Y-y.Y) > 0.1 || math.Abs(x.Opacity-y.Opacity) > 0.01 ||
					x.Effect != y.Effect || math.Abs(x.Shown-y.Shown) > 0.01 {
					t.Fatalf("%s: tick %d: sent %+v, got %+v", file, tick, *x, *y)
				}
			}
			sent.Frame.Sprites, got.Frame.Sprites = nil, nil
			if len(sent.Frame.Sounds) == 0 {
				sent.Frame.Sounds = nil
			}
			if !reflect.DeepEqual(&sent, got) {
				t.Fatalf("%s: tick %d:\nsent %+v\ngot  %+v", file, tick, sent, *got)
			}
		}
		t.Logf("%s: %d bytes per message", file, bytes/count)
	}
}

func TestInputs(t *testing.T) {
	want := []sim.Input{{Buttons: sim.Up | sim.Shoot, Aim: 32}, {}, {Buttons: 63}}
	first, got, err := DecodeInputs(EncodeInputs(70000, want))
	if err != nil || first != 70000 || !reflect.DeepEqual(got, want) {
		t.Errorf("got %d, %v, %v", first, got, err)
	}
	for _, bad := range [][]byte{{}, {1, 64, 0}, {1, 0, 33}, {1, 0}, make([]byte, 200), {255}} {
		if _, _, err := DecodeInputs(bad); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"  a \n\t b ": "a b", "Zażółć": "Zażółć", "x\x00\x1b[31m": "x[31m", "a\u202eb\u200b": "ab", "\xff\xfe": "",
		strings.Repeat("ż", 20): strings.Repeat("ż", 16), "🙂": "🙂",
	} {
		if got := Clean(in, MaxName); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func samples(t testing.TB) (*level.Assets, [][]byte) {
	a, w := world(t, "1-desert-canyon", sim.Config{Players: 1, Difficulty: 3, Cap: 50})
	var e Encoder
	var out [][]byte
	for range 3 {
		w.Step(nil)
		u := Update{Own: w.Own(0)}
		w.Frame(&u.Frame)
		out = append(out, e.Encode(&u))
	}
	return a, out
}

// TestBrokenFrames changes real messages at random. The decoder may refuse them, but not crash.
func TestBrokenFrames(t *testing.T) {
	a, good := samples(t)
	r := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		d := NewDecoder(a)
		for _, m := range good {
			m = append([]byte{}, m...)
			for range 1 + r.IntN(3) {
				m[r.IntN(min(len(m), 1+r.IntN(len(m))))] = byte(r.Uint32())
			}
			if _, err := d.Decode(m[:r.IntN(len(m)+1)]); err != nil {
				break
			}
		}
	}
}

func FuzzDecode(f *testing.F) {
	a, good := samples(f)
	for _, m := range good {
		f.Add(m)
	}
	f.Fuzz(func(t *testing.T, m []byte) {
		d := NewDecoder(a)
		if _, err := d.Decode(m); err == nil {
			_, _ = d.Decode(m)
		}
	})
}

func FuzzInputs(f *testing.F) {
	f.Add(EncodeInputs(5, []sim.Input{{Buttons: 3, Aim: 4}}))
	f.Fuzz(func(t *testing.T, m []byte) {
		first, in, err := DecodeInputs(m)
		if err != nil {
			return
		}
		if again, back, err := DecodeInputs(EncodeInputs(first, in)); err != nil || again != first || len(back) != len(in) {
			t.Errorf("%v became %v, %v", in, back, err)
		}
	})
}
