package client

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/szymor/triumph-online/internal/campaign"
)

const planText = "Nine missions against the bugs. Your progress is saved before each of them."

// plan is the page on which a new campaign begins.
func (g *Game) plan() {
	g.screen = planned
	s := &g.settings
	number := func(label string, v *int, step, low, high int, show func(int) string, hint string) item {
		return item{label: label, hint: hint, value: func() string { return show(*v) }, change: func(by int) {
			*v = clamp(*v+by*step, low, high)
			g.sound.play("menu")
		}}
	}
	plain := func(v int) string { return fmt.Sprint(v) }
	items := []item{
		number("Difficulty", &s.Difficulty, 1, campaign.MinDifficulty, campaign.MaxDifficulty,
			func(v int) string { return difficultyNames[v-1] },
			"How dangerous the bugs are. You cannot change it during the campaign."),
		number("Army size (craze-o-meter)", &s.Cap, 5, campaign.MinCap, campaign.MaxCap, plain,
			"How many units may fight at the same time. You cannot change it during the campaign."),
		{label: "Players at this computer", value: func() string { return plain(s.Players) }, change: func(by int) {
			g.sound.play("menu")
			g.setPlayers(s.Players + by)
		}, hint: "They play together on the same screen. The options show and change their keys."},
		{label: "Begin", hint: planText, act: func() {
			g.store.save("settings", g.settings)
			g.sound.play("joint3")
			g.newCampaign()
		}},
		{label: "Back", hint: planText, act: func() { g.back() }},
	}
	g.back = func() {
		g.store.save("settings", g.settings)
		g.sound.play("joint4")
		g.title()
	}
	g.menu = menu{top: pageTop, left: pageLeft, width: mainWidth, dense: true, apart: 2, items: items, chosen: 3}
	g.givenUp = ""
	if saved := g.store.campaign(); saved != nil {
		// Two quick presses of Enter must not throw a campaign away.
		g.givenUp, g.menu.chosen = g.whereabouts(saved), 0
	}
}

func (g *Game) drawPlan(dst *ebiten.Image) {
	g.frame(dst, "TRIUMPH ONLINE", "NEW CAMPAIGN", orbit)
	g.drawMenu(dst, &g.menu)
	y := g.drawPreview(dst, 1, sideLeft, pageTop+5, sideWidth)
	if m := &g.menu; m.chosen < len(m.items) {
		g.paragraph(dst, m.items[m.chosen].hint, g.text.body, sideLeft, y, sideWidth)
	}
	if g.givenUp != "" {
		y := float64(g.menu.bottom() + 24)
		pen(dst, "This replaces your saved campaign:", g.text.body, pageLeft+18, y, text.AlignStart, yellow)
		pen(dst, fit(g.givenUp, g.text.body, mainWidth-36), g.text.body, pageLeft+18, y+26, text.AlignStart, yellow)
	}
	g.foot(dst, "Up, Down: choose     Left, Right: change     Esc: back")
}
