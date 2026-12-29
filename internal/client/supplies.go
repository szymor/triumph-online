package client

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/sim"
)

// Between the briefing and the mission, merits can be spent on supplies.

// shelf lists the supplies in the order of the menu. The object is for the picture.
var shelf = []struct {
	kind               sim.Supply
	name, object, text string
}{
	{sim.GrenadePack, "Grenades", "1 Grenade", "Three more grenades for every commander."},
	{sim.ExtraSquad, "Extra squad", "Troop", "Five more troops, from the start of the mission."},
	{sim.StartingSuit, "SMAC suit", "SMAC", "Every commander starts in armour that takes three hits."},
	{sim.StartingGun, "Plasma gun", "Plasma Gun", "Every commander has a plasma gun, and still has it after coming back."},
	{sim.ExtraTank, "Tank", "Ground Support", "A tank fights for you. Where a tank cannot go, you get a ground bot."},
	{sim.ReserveSquad, "Reserve squad", "Ground Reinforcements",
		"Five troops who come by themselves when you have fewer than five left. Squads that were not needed go with you to the next mission."},
}

const suppliesHelp = `You earn merits in the campaign: four for every bug, less one for every troop and commander that you lose. After the briefing, you can spend them on supplies for the mission. You do not have to buy anything.

Merits and supplies belong to the whole team. If you buy a suit, every commander gets one, for a single price.

Reserve squads wait until you have fewer than five troops. Then one comes, and another no sooner than 10 seconds later. You can have three at most. Those that were not needed go with you to the next mission.

Everything else is for one mission only. After a defeat, another try costs 100 merits, and you have to buy your supplies again. So keep some merits for bad times.

In an online campaign, the host buys for everyone.`

// supplyItems are the lines for buying. buy is nil for those who may only look.
func (g *Game) supplyItems(state func() campaign.State, buy func(k sim.Supply, back bool)) []item {
	var items []item
	for _, s := range shelf {
		o := campaign.Offers[s.kind]
		i := item{label: s.name, note: fmt.Sprintf("%d merits", o.Price), hint: s.text,
			value: func() string { return fmt.Sprintf("%d of %d", state().Supplies[s.kind], o.Most) }}
		if buy != nil {
			i.change = func(by int) {
				if after := state(); after.Buy(s.kind, by < 0) {
					g.sound.play("menu")
					buy(s.kind, by < 0)
				} else {
					g.sound.play("joint4")
				}
			}
		}
		items = append(items, i)
	}
	return items
}

// supply opens the supplies of the campaign, or starts the mission if there is nothing to buy.
func (g *Game) supply() {
	if !g.campaign.CanShop() {
		g.begin()
		return
	}
	items := g.supplyItems(func() campaign.State { return g.campaign }, func(k sim.Supply, back bool) {
		g.campaign.Buy(k, back)
		g.store.save("campaign", g.campaign)
	})
	items = append(items, item{label: "Begin the mission", act: func() {
		g.sound.play("joint3")
		g.begin()
	}})
	g.back = func() {
		g.sound.play("joint4")
		g.screen = briefed
	}
	g.menu = menu{top: pageTop, left: pageLeft, width: mainWidth, dense: true, items: items, chosen: len(items) - 1, apart: true}
	g.screen = supplied
}

// shopMenu is the same for a room.
func (g *Game) shopMenu() {
	buy := func(k sim.Supply, back bool) {
		g.send(protocol.Request{Type: protocol.Buy, Supply: int(k), Back: back})
	}
	if !g.isHost() {
		buy = nil
	}
	items := g.supplyItems(g.roomCampaign, buy)
	g.back = func() {
		g.sound.play("joint4")
		g.shopping, g.menu = false, menu{}
		g.roomMenu()
	}
	g.setItems(append(items, item{label: "Back", act: func() { g.back() }}))
	g.menu.apart = true
}

// roomCampaign returns what a room says about its campaign.
func (g *Game) roomCampaign() campaign.State {
	r := g.net.room
	return campaign.State{Merits: r.Merits, Failed: r.Failed, Supplies: r.Supplies}
}

// bought lists supplies in a few words.
func bought(v sim.Supplies) string {
	n, names := 0, ""
	for _, s := range shelf {
		if v[s.kind] > 0 {
			n += int(v[s.kind])
			names = s.name
		}
	}
	switch n {
	case 0:
		return "none"
	case 1:
		return names
	}
	return fmt.Sprintf("%d bought", n)
}

const meritsTop = pageTop + helpPicture + 50

// suppliesText draws the contents of the page. While it turns, the merits are drawn on their own.
func (g *Game) suppliesText(dst *ebiten.Image, merits bool) {
	s, keys := g.campaign, "Up, Down: choose     Right: buy     Left: give back     Enter: go     Esc: back"
	if g.shopping {
		s = g.roomCampaign()
		if !g.isHost() {
			keys = "The host buys the supplies     Esc: back"
		}
	}
	g.drawMenu(dst, &g.menu)

	y := float64(pageTop)
	if g.menu.chosen < len(shelf) {
		c := shelf[g.menu.chosen]
		g.drawFramed(dst, g.pictureOf(c.object), c.object, sideLeft, pageTop)
		const x = sideLeft + helpPicture + 26
		pen(dst, c.name, g.text.normal, x, y-4, text.AlignStart, orbit.label)
		g.paragraph(dst, c.text, g.text.body, x, y+30, sideWidth-helpPicture-26)
	} else {
		g.paragraph(dst, "Supplies are for the whole team. What you do not spend stays yours.", g.text.body, sideLeft, y, sideWidth)
	}
	if y = meritsTop + 44; merits {
		g.table(dst, []number{{"Merits", s.Merits}}, sideLeft, meritsTop, sideWidth)
	}
	switch {
	case s.Failed:
		g.paragraph(dst, fmt.Sprintf("The next try costs %d merits. They are not for sale.", campaign.RetryCost), g.text.body, sideLeft, y, sideWidth)
	case s.Merits < campaign.RetryCost:
		y = g.warn(dst, fmt.Sprintf("If you lose, another try costs %d merits.", campaign.RetryCost), y)
		g.warn(dst, "You could not pay for it now.", y)
	}
	if g.shopping {
		g.drawFoot(dst, keys)
	} else {
		g.foot(dst, keys)
	}
}

func (g *Game) warn(dst *ebiten.Image, s string, y float64) float64 {
	pen(dst, s, g.text.body, sideLeft, y, text.AlignStart, yellow)
	return y + 26
}
