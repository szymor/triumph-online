package client

import (
	"testing"

	"github.com/szymor/triumph-online/internal/sim"
	"github.com/szymor/triumph-online/internal/storage"
)

func TestTitleMenu(t *testing.T) {
	files := storage.Memory{}
	g := newTestGame(t, files)
	g.settings.Muted = true
	line := func() item { return g.menu.items[g.menu.chosen] }
	g.title()
	if line().label != "New campaign" {
		t.Errorf("%q is chosen for a new player", line().label)
	}
	g.choose(t, "New campaign")
	if g.screen != planned || line().label != "Begin" || g.givenUp != "" {
		t.Fatalf("screen %d, line %q, gives up %q", g.screen, line().label, g.givenUp)
	}
	g.change(t, "Difficulty", "hard")
	g.change(t, "Players at this computer", "2")
	g.back()
	if g.screen != titled || line().label != "New campaign" {
		t.Errorf("screen %d, line %q after going back", g.screen, line().label)
	}
	g.choose(t, "New campaign")
	g.choose(t, "Begin")
	if g.screen != briefed || g.campaign.Difficulty != 4 || newTestGame(t, files).settings.Players != 2 {
		t.Errorf("screen %d, %+v", g.screen, g.campaign)
	}

	// With a saved campaign, it comes first, and nobody loses it by pressing Enter twice.
	g.campaign.Win(sim.Score{Kills: 60}, 0)
	g.resume()
	g.title()
	if i := line(); i.label != "Continue" || i.below != "Mission 2: Desert Rocks, hard, 240 merits" {
		t.Errorf("%q, %q", i.label, i.below)
	}
	g.choose(t, "New campaign")
	if line().act != nil || g.givenUp == "" {
		t.Errorf("line %q, gives up %q", line().label, g.givenUp)
	}
	g.back()
	if s := g.store.campaign(); s == nil || s.Mission != 2 {
		t.Errorf("only looking has changed the campaign: %+v", s)
	}
	for n := range g.menu.items {
		r := g.menu.rect(n)
		if n > 0 && r.Min.Y < g.menu.rect(n-1).Max.Y || r.Max.Y > ScreenHeight-54 {
			t.Errorf("line %d is at %v", n, r)
		}
	}
}
