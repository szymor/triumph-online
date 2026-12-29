package client

import (
	"fmt"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/szymor/triumph-online/internal/sim"
)

// The screens for the players at this computer: who plays, and with which keys.

// tuning is what they show.
type tuning struct {
	player  int  // whose keys, or -1 for all players
	waiting bool // for a key
	action  action
}

const everybody = -1

func (g *Game) choosePlayers(back func()) { g.listPlayers(back, 0) }

func (g *Game) listPlayers(back func(), chosen int) {
	g.screen, g.tuning = tuned, tuning{player: everybody}
	var items []item
	if !g.fighting && g.net == nil {
		items = append(items, item{label: "Players at this computer", value: func() string { return fmt.Sprint(g.settings.Players) },
			change: func(by int) {
				g.sound.play("menu")
				g.setPlayers(g.settings.Players + by)
				g.listPlayers(back, 0)
			}, hint: "They play together in the campaign and in skirmishes, on the same screen. Online, only player 1 takes part."})
	}
	first := len(items)
	for n := range g.playing() {
		items = append(items, item{label: fmt.Sprintf("Player %d", n+1),
			value: func() string { return g.settings.Controls[n].Device.String() },
			act:   func() { g.sound.play("menu"); g.tune(n, func() { g.listPlayers(back, first+n) }, 0) },
			hint:  "Press Enter to change the device and the keys."})
	}
	g.back = func() {
		g.sound.play("joint4")
		back()
	}
	items = append(items, item{label: "Back", act: func() { g.back() }})
	g.menu = menu{top: pageTop, left: pageLeft, width: mainWidth, dense: true, items: items, chosen: chosen}
}

func (g *Game) setPlayers(n int) {
	g.settings.Players = clamp(n, 1, sim.MaxPlayers)
	g.store.save("settings", g.settings)
}

// tune shows the controls of one player.
func (g *Game) tune(player int, back func(), chosen int) {
	g.screen, g.tuning = tuned, tuning{player: player}
	c := &g.settings.Controls[player]
	again := func(chosen int) {
		g.store.save("settings", g.settings)
		g.tune(player, back, chosen)
	}
	hint := "The arrow keys work too when you play alone."
	if player > 0 {
		hint = "Many keyboards miss keys when several players hold some at once. Gamepads do not."
	}
	if c.Device == keyboardAndMouse {
		hint = "The commander aims at the pointer. The left button fires, the right button gives orders, and both throw a grenade."
	}
	items := []item{{label: "Device", value: func() string { return c.Device.String() }, hint: hint, change: func(by int) {
		g.sound.play("menu")
		g.settings.give(player, device((int(c.Device)+by+devices)%devices))
		again(0)
	}}}
	from, name := moveUp, func(a action) string { return keyName(c.Keys[a]) }
	if c.Device.gamepad() >= 0 {
		items[0].hint = "The left stick and the D-pad move the commander. Start pauses the game."
		from, name = fire, func(a action) string { return padButtonName(c.Pad[a]) }
	}
	for a := from; int(a) < actions; a++ {
		i := item{label: actionNames[a], value: func() string {
			if g.tuning.waiting && g.tuning.action == a {
				return "press a key" + blink()
			}
			return name(a)
		}, act: func() {
			g.sound.play("menu")
			g.tuning.waiting, g.tuning.action = true, a
		}, hint: "Press Enter, and then the new key. Esc keeps the old one."}
		if a == giveOrders {
			i.hint += "\n\nAfter this key, a direction tells the troops near you what to do. Together with fire, it throws a grenade. " +
				"Next to a tank or a free cannon, it gets you in and out."
		}
		items = append(items, i)
	}
	if c.Device.gamepad() >= 0 {
		row := len(items)
		items = append(items, item{label: "Aim with the right stick", value: func() string { return onOff(c.StickAim) },
			change: func(int) {
				g.sound.play("menu")
				c.StickAim = !c.StickAim
				again(row)
			}, hint: "The commander fires where the stick points, and a dotted line shows it. Without it, shots go where the commander walks, as in the original."})
	}
	row := len(items)
	items = append(items, item{label: "Reset", hint: "Brings back the first keys and buttons of this player.", act: func() {
		g.sound.play("menu")
		d := defaultControls()[player]
		d.Device = c.Device
		*c = d
		again(row)
	}}, item{label: "Back", act: func() { g.back() }})
	g.back = func() {
		g.sound.play("joint4")
		back()
	}
	g.menu = menu{top: pageTop, left: pageLeft, width: mainWidth, dense: true, items: items, chosen: chosen}
}

func (g *Game) updateTuning() {
	switch {
	case g.tuning.waiting:
		g.awaitKey()
	case escaped():
		g.back()
	default:
		g.menu.update()
	}
}

// awaitKey gives an action the next key, or the next button of the player's gamepad.
func (g *Game) awaitKey() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.tuning.waiting = false
		return
	}
	c := &g.settings.Controls[g.tuning.player]
	if n := c.Device.gamepad(); n >= 0 {
		for b, held := range pads[n].held {
			if held == 1 {
				g.bindButton(ebiten.StandardGamepadButton(b))
				return
			}
		}
		return
	}
	for _, k := range inpututil.AppendJustPressedKeys(nil) {
		if g.bind(k) {
			return
		}
	}
}

func (g *Game) bind(k ebiten.Key) bool {
	if reserved(k) {
		return false
	}
	g.settings.Controls[g.tuning.player].Keys[g.tuning.action] = k
	g.bound()
	return true
}

func (g *Game) bindButton(b ebiten.StandardGamepadButton) {
	if !reservedButton(b) {
		g.settings.Controls[g.tuning.player].Pad[g.tuning.action] = b
		g.bound()
	}
}

func (g *Game) bound() {
	g.tuning.waiting = false
	g.sound.play("menu")
	g.store.save("settings", g.settings)
}

func (g *Game) drawTuning(dst *ebiten.Image) {
	title := "PLAYERS"
	if n := g.tuning.player; n >= 0 {
		title = fmt.Sprintf("PLAYER %d", n+1)
	}
	g.frame(dst, "TRIUMPH ONLINE", title, orbit)
	g.drawMenu(dst, &g.menu)
	y := float64(pageTop + 8)
	if m := &g.menu; m.chosen < len(m.items) && m.items[m.chosen].hint != "" {
		y = g.paragraph(dst, m.items[m.chosen].hint, g.text.body, sideLeft+20, y, sideWidth-20) + 20
	}
	for _, l := range wrapped(strings.Join(g.warnings(), "\n"), sideWidth-20, func(s string) float64 { return text.Advance(s, g.text.body) }) {
		pen(dst, l.text, g.text.body, sideLeft+20, y, text.AlignStart, yellow)
		y += g.text.body.Size * 1.3
	}
	foot := "Up, Down: choose     Enter: change     Esc: back"
	if g.tuning.waiting {
		foot = "Press the new key     Esc: keep the old one"
	}
	g.foot(dst, foot)
}

// warnings tells what does not work yet.
func (g *Game) warnings() []string {
	var out []string
	for n, c := range g.playing() {
		if p := c.Device.gamepad(); p >= 0 && !pads[p].connected {
			out = append(out, fmt.Sprintf("Player %d: connect gamepad %d, and press a button on it.", n+1, p+1))
		}
	}
	return append(out, g.clashes()...)
}
