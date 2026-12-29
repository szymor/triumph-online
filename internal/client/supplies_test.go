package client

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/sim"
	"github.com/szymor/triumph-online/internal/storage"
)

func TestShelf(t *testing.T) {
	g := newTestGame(t, storage.Memory{})
	seen := map[sim.Supply]bool{}
	for _, s := range shelf {
		seen[s.kind] = true
		if g.pictureOf(s.object) == nil {
			t.Errorf("no picture of %s", s.name)
		}
		if _, bottom := justified(s.text, g.text.body, 0, 30, sideWidth-helpPicture-26); bottom > helpPicture+48 {
			t.Errorf("the text about %s ends at %.0f", s.name, bottom)
		}
		if w := text.Advance(s.name, g.text.normal) + text.Advance("60 merits", g.text.body); w > mainWidth*0.58-30 {
			t.Errorf("%s does not fit next to its price", s.name)
		}
	}
	if len(seen) != len(sim.Supplies{}) || len(seen) != len(campaign.Offers) {
		t.Errorf("%d supplies on the shelf, %d offers", len(seen), len(campaign.Offers))
	}
}

func TestSuppliesBeforeMission(t *testing.T) {
	files := storage.Memory{}
	g := newTestGame(t, files)
	g.settings.Muted = true
	g.newCampaign()
	if g.supply(); g.screen != opening {
		t.Fatalf("screen %d: a new campaign has nothing to buy", g.screen)
	}
	g.campaign.Win(sim.Score{Kills: 60}, 0)
	g.resume()
	g.supply()
	if g.screen != supplied || g.menu.items[g.menu.chosen].label != "Begin the mission" {
		t.Fatalf("screen %d, line %d", g.screen, g.menu.chosen)
	}
	change := func(label string, by int) {
		for _, i := range g.menu.items {
			if i.label == label {
				i.change(by)
			}
		}
	}
	change("Reserve squad", 1)
	change("Reserve squad", 1)
	change("Plasma gun", 1)
	change("Tank", 1)
	change("Tank", -1)
	change("Tank", -1)
	change("SMAC suit", 1)
	want := sim.Supplies{sim.ReserveSquad: 2, sim.StartingGun: 1, sim.StartingSuit: 1}
	if s := g.store.campaign(); s == nil || s.Supplies != want || s.Merits != 20 {
		t.Fatalf("saved: %+v", s)
	}
	g.back()
	if g.screen != briefed {
		t.Errorf("screen %d after going back", g.screen)
	}

	g.supply()
	g.choose(t, "Begin")
	g.open(true)
	if f := g.game.Frame(); f.Teams[0].Reserves != 2 || f.Players[0].Suit == 0 {
		t.Errorf("%d squads, suit %d", f.Teams[0].Reserves, f.Players[0].Suit)
	}
	for range 30 * 60 * sim.TicksPerSecond {
		if g.skippable() {
			g.skip()
		}
		if g.step(sim.Input{}); g.screen != playing {
			break
		}
	}
	if g.screen != failed || g.campaign.Supplies != (sim.Supplies{}) {
		t.Errorf("screen %d, supplies %v after a defeat", g.screen, g.campaign.Supplies)
	}
}

// TestSuppliesOfRoom checks who may buy, and that the page closes when the game starts.
func TestSuppliesOfRoom(t *testing.T) {
	for id := 1; id <= 2; id++ {
		g := newTestGame(t, storage.Memory{})
		g.settings.Muted = true
		room := protocol.Room{Merits: 90, Supplies: sim.Supplies{sim.ReserveSquad: 1},
			Settings: protocol.Settings{Mode: sim.Campaign, Level: 2, Difficulty: 3, Cap: 50},
			Seats:    []protocol.Seat{{ID: 1, Name: "Ann", Host: true}, {ID: 2, Name: "Bob"}}}
		g.net = &online{id: id, room: &room}
		g.enterRoom()
		g.choose(t, "Supplies")
		if !g.shopping || len(g.menu.items) != len(shelf)+1 {
			t.Fatalf("shopping: %v, %d lines", g.shopping, len(g.menu.items))
		}
		if may := g.menu.items[0].change != nil; may != (id == 1) {
			t.Errorf("player %d may buy: %v", id, may)
		}
		if s := g.menu.items[len(shelf)-1].value(); s != "1 of 3" {
			t.Errorf("reserve squads: %q", s)
		}
		g.back()
		if g.shopping || g.menu.apart != 0 {
			t.Error("the page is still open")
		}
		g.choose(t, "Supplies")
		room.Playing = true
		if g.roomMenu(); g.shopping {
			t.Error("the page stays open during the game")
		}
	}
	g := newTestGame(t, storage.Memory{})
	g.net = &online{id: 1, room: &protocol.Room{Settings: protocol.Settings{Mode: sim.Campaign, Level: 1, Difficulty: 3, Cap: 50},
		Seats: []protocol.Seat{{ID: 1, Name: "Ann", Host: true}}}}
	g.enterRoom()
	for _, i := range g.menu.items {
		if i.label == "Supplies" {
			t.Error("a room without merits offers supplies")
		}
	}
}

// TestTurn checks the way from the briefing to the supplies and back.
func TestTurn(t *testing.T) {
	g := newTestGame(t, storage.Memory{})
	g.settings.Muted = true
	g.newCampaign()
	g.campaign.Win(sim.Score{Kills: 60}, 0)
	g.resume()
	pass := func(ticks int) {
		for range ticks {
			g.updateTurn()
		}
	}
	g.sheet.ticks = 500
	pass(5)
	if g.turned != 0 {
		t.Errorf("the briefing is at %d", g.turned)
	}
	g.supply()
	pass(turnTicks / 2)
	if g.turned != turnTicks/2 {
		t.Errorf("half way is %d", g.turned)
	}
	g.back() // turns round at once, and the briefing does not start again
	pass(5)
	if g.turned != turnTicks/2-5 || g.sheet.ticks < 500 {
		t.Errorf("on the way back at %d, the briefing at %d", g.turned, g.sheet.ticks)
	}
	g.supply()
	pass(2 * turnTicks)
	if g.turned != turnTicks {
		t.Errorf("the supplies are at %d", g.turned)
	}
	g.back()
	g.supply()
	pass(3)
	g.choose(t, "Begin") // nobody has to wait
	if g.screen != opening {
		t.Errorf("screen %d after beginning early", g.screen)
	}
	g.brief()
	if g.turned != 0 {
		t.Error("a new briefing begins in the middle")
	}
}
