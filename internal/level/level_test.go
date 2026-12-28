package level

import (
	"io/fs"
	"math/rand/v2"
	"testing"

	"github.com/szymor/triumph-online/assets"
)

func TestOverlapMatchesPixelByPixel(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	random := func() Mask {
		m := NewMask(1+r.IntN(140), 1+r.IntN(30))
		for range r.IntN(60) {
			m.Set(r.IntN(m.W), r.IntN(m.H), true)
		}
		return m
	}
	hits := 0
	for range 20000 {
		a, b := random(), random()
		dx, dy := r.IntN(300)-150, r.IntN(70)-35
		want := false
		for y := range b.H {
			for x := range b.W {
				want = want || b.At(x, y) && a.At(x+dx, y+dy)
			}
		}
		if want {
			hits++
		}
		if got := a.Overlap(&b, dx, dy); got != want {
			t.Fatalf("%dx%d and %dx%d at %d,%d: got %v, want %v", a.W, a.H, b.W, b.H, dx, dy, got, want)
		}
	}
	if hits < 100 {
		t.Errorf("only %d overlapping cases, the test is too weak", hits)
	}
}

func TestEveryLevelLoads(t *testing.T) {
	a, err := LoadAssets(assets.FS)
	if err != nil {
		t.Fatal(err)
	}
	names, _ := fs.Glob(assets.FS, "*/*.json")
	for _, name := range names {
		if _, err := a.Load(assets.FS, name); err != nil {
			t.Error(err)
		}
	}
	l, err := a.Load(assets.FS, "levels/1-desert-canyon.json")
	if err != nil {
		t.Fatal(err)
	}
	// The rock in the middle and the commander's starting point.
	if !l.Solid.At(260, 330) || l.Solid.At(49, 334) {
		t.Error("the walls of Desert Canyon are in the wrong place")
	}
}
