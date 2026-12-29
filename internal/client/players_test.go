package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/szymor/triumph-online/internal/sim"
	"github.com/szymor/triumph-online/internal/storage"
)

func holding(keys ...ebiten.Key) func(ebiten.Key) bool {
	return func(k ebiten.Key) bool { return slices.Contains(keys, k) }
}

func TestEveryPlayerHasTheirOwnKeys(t *testing.T) {
	c := defaultControls()
	c[3].Device = keyboard
	seen := map[ebiten.Key]int{}
	for n := range c {
		if !c[n].valid() {
			t.Errorf("the controls of player %d are not valid", n+1)
		}
		for a, k := range c[n].Keys {
			if other, ok := seen[k]; ok {
				t.Errorf("players %d and %d share %v", other+1, n+1, k)
			}
			seen[k] = n
			for m := range c {
				want := sim.Buttons(0)
				if m == n {
					want = buttons[a]
				}
				if got := c[m].read(holding(k), &padSet{}, false).Buttons; got != want {
					t.Errorf("%v: player %d has %b, want %b", k, m+1, got, want)
				}
			}
		}
	}
	if got := c[0].read(holding(ebiten.KeyArrowUp), &padSet{}, true).Buttons; got != sim.Up {
		t.Errorf("an arrow key does %b for somebody who plays alone", got)
	}
}

func TestGamepad(t *testing.T) {
	c := defaultControls()[3]
	s := &padSet{{connected: true}}
	for want, stick := range map[sim.Buttons][2]float64{0: {0.2, 0.2}, sim.Right: {1, 0.1}, sim.Up: {-0.1, -0.9},
		sim.Left | sim.Down: {-0.7, 0.7}, sim.Right | sim.Up: {0.5, -0.4}} {
		s[0].move = stick
		if got := c.read(holding(), s, false).Buttons; got != want {
			t.Errorf("stick %v: %b, want %b", stick, got, want)
		}
	}
	s[0].move = [2]float64{}
	s[0].held[ebiten.StandardGamepadButtonFrontBottomRight] = 5
	s[0].look = [2]float64{0, -1}
	if in := c.read(holding(), s, false); in.Buttons != sim.Shoot || in.Aim != 9 {
		t.Errorf("got %+v, want to fire upwards", in)
	}
	s[0].look = [2]float64{0.1, -0.1}
	if in := c.read(holding(), s, false); in.Aim != 0 {
		t.Errorf("a loose stick aims at %d", in.Aim)
	}
	if s[0].look, c.StickAim = [2]float64{0, -1}, false; c.read(holding(), s, false).Aim != 0 {
		t.Error("aims although the player does not want it")
	}
	s[0].connected = false
	if in := c.read(holding(ebiten.KeyNumpad8), s, false); in != (sim.Input{}) {
		t.Errorf("a gamepad that is gone does %+v", in)
	}

	// Holding, for the menus.
	p, down := &pad{}, [padButtons]bool{ebiten.StandardGamepadButtonLeftBottom: true}
	steps := 0
	for range 30 {
		if p.count(down); repeats(p.towards[moveDown]) {
			steps++
		}
	}
	if steps != 6 || p.towards[moveUp] != 0 {
		t.Errorf("%d steps in 30 ticks, want 6", steps)
	}
}

func TestGamepadsKeepTheirPlaces(t *testing.T) {
	var s padSet
	models := map[ebiten.GamepadID]string{1: "a", 2: "b", 3: "c", 7: "b", 8: "d", 9: "e"}
	check := func(want string, ids ...ebiten.GamepadID) {
		t.Helper()
		s.place(ids, func(id ebiten.GamepadID) string { return models[id] })
		got := ""
		for _, p := range s {
			if p.connected {
				got += p.model
			} else {
				got += "-"
			}
		}
		if got != want {
			t.Errorf("gamepads %v are in %q, want %q", ids, got, want)
		}
	}
	check("ab--", 1, 2)
	check("a---", 1)
	check("a-c-", 1, 3)
	check("abc-", 1, 3, 7) // the same one, with a new number
	check("abcd", 1, 3, 7, 8)
	check("abcd", 1, 3, 7, 8, 9) // there is no place for a fifth one
	check("ab-d", 1, 7, 8)
	check("abed", 1, 7, 8, 9)
}

func TestNobodySharesADevice(t *testing.T) {
	s := defaults()
	s.give(0, keyboardAndMouse)
	s.give(1, keyboardAndMouse)
	s.give(2, firstGamepad)
	if s.Controls[0].Device != keyboard || s.Controls[1].Device != keyboardAndMouse || s.Controls[2].Device != firstGamepad ||
		s.Controls[3].Device != firstGamepad+1 {
		t.Errorf("devices %d %d %d %d", s.Controls[0].Device, s.Controls[1].Device, s.Controls[2].Device, s.Controls[3].Device)
	}
}

func TestBrokenControlsAreReplaced(t *testing.T) {
	s := store{storage.Memory{}}
	v := defaults()
	v.Players = 9
	v.Controls[0].Device = 99
	v.Controls[1].Keys[fire] = ebiten.KeyEscape
	v.Controls[2].Pad[fire] = -4
	v.Controls[3].Keys[fire] = ebiten.KeyQ
	s.save("settings", v)
	want := defaults()
	want.Players = sim.MaxPlayers
	want.Controls[3].Keys[fire] = ebiten.KeyQ
	if got := s.settings(); got != want {
		t.Errorf("got %+v", got)
	}
}

func TestChangingKeys(t *testing.T) {
	files := storage.Memory{}
	g := newTestGame(t, files)
	g.settings.Muted = true
	g.applySettings()
	g.title()
	g.choose(t, "Options")
	g.choose(t, "Players")
	g.change(t, "Players at this computer", "3")
	if w := g.warnings(); len(w) != 0 {
		t.Errorf("warnings without a reason: %v", w)
	}
	g.choose(t, "Player 2")
	g.choose(t, "Fire")
	if g.bind(ebiten.KeyEscape) || g.bind(ebiten.KeyF11) || !g.tuning.waiting {
		t.Error("took a reserved key")
	}
	if g.bind(ebiten.KeyM); g.tuning.waiting || g.free(ebiten.KeyM) || !g.free(ebiten.KeyEnter) {
		t.Error("M is not the new key")
	}
	g.choose(t, "Give orders")
	g.bind(ebiten.KeyV)
	if w := strings.Join(g.warnings(), " "); w != "V: players 1 and 2 use it." {
		t.Errorf("warnings: %q", w)
	}
	g.change(t, "Device", "Gamepad 1 (not connected)")
	g.choose(t, "Fire")
	g.bindButton(ebiten.StandardGamepadButtonCenterRight)
	if !g.tuning.waiting {
		t.Error("took the Start button")
	}
	g.bindButton(ebiten.StandardGamepadButtonRightBottom)
	if g.missing() != 1 || g.settings.Controls[3].Device == firstGamepad {
		t.Errorf("player %d has no gamepad, devices %+v", g.missing(), g.settings.Controls)
	}
	if again := newTestGame(t, files); again.settings.Controls != g.settings.Controls || again.settings.Players != 3 {
		t.Error("the controls were not kept")
	}
	g.choose(t, "Reset")
	if c, d := g.settings.Controls[1], defaultControls()[1]; c.Keys != d.Keys || c.Pad != d.Pad || c.Device != firstGamepad {
		t.Errorf("reset to %+v", c)
	}
	g.choose(t, "Back")
	g.choose(t, "Back")
	if g.choose(t, "Back"); g.screen != titled || g.menu.items[g.menu.chosen].label != "Options" {
		t.Errorf("screen %d", g.screen)
	}
}

func TestPlayersMoveTheirOwnCommanders(t *testing.T) {
	g := newTestGame(t, storage.Memory{})
	g.settings.Muted, g.settings.Players = true, 3
	g.applySettings()
	g.newCampaign()
	g.begin()
	g.open(true)
	if f := g.game.Frame(); g.game.Here() != 3 || len(f.Players) != 3 {
		t.Fatalf("%d of %d players are here", g.game.Here(), len(f.Players))
	}
	at := func(n int) [2]float64 {
		f := g.game.Frame()
		s := f.Find(f.Players[n].Commander)
		if s == nil {
			t.Fatalf("no commander %d", n)
		}
		return [2]float64{s.X, s.Y}
	}
	for range sim.TicksPerSecond {
		g.step()
	}
	var before [3][2]float64
	for n := range before {
		before[n] = at(n)
	}
	for range 20 {
		g.step(sim.Input{Buttons: sim.Right}, sim.Input{}, sim.Input{Buttons: sim.Right})
	}
	for n, walks := range []bool{true, false, true} {
		if moved := at(n)[0] - before[n][0]; walks != (moved > 10) {
			t.Errorf("commander %d moved by %.0f", n+1, moved)
		}
	}
	g.pause()
	g.choosePlayers(g.pause)
	for _, i := range g.menu.items {
		if i.change != nil {
			t.Errorf("%q can change during a game", i.label)
		}
	}
}

func TestRivalsAtOneComputer(t *testing.T) {
	g := newTestGame(t, storage.Memory{})
	g.settings.Muted = true
	g.applySettings()
	g.setup()
	g.change(t, "Mode", "Army vs Army")
	g.change(t, "Players at this computer", "2")
	g.change(t, "Player 1", "Blue")
	g.change(t, "Player 2", "Red")
	g.change(t, "Commander 3", "Red bot")
	g.choose(t, "Start")
	g.open(true)
	f := g.game.Frame()
	if len(f.Players) != 3 || g.game.Here() != 2 || !g.rivals() {
		t.Fatalf("%d players, %d here", len(f.Players), g.game.Here())
	}
	for i := 0; !g.finale.on; i++ {
		if g.step(); i > 15*60*sim.TicksPerSecond {
			t.Fatal("the match never ended")
		}
	}
	if w := g.game.Frame().Winner; w >= 0 && (!g.won() || g.finale.title != strings.ToUpper(teams[w].name)+" WINS") {
		t.Errorf("team %d: %q, won: %v", w, g.finale.title, g.won())
	}

	// Four people leave no room for bots.
	g.setup()
	g.change(t, "Mode", "Survival")
	g.change(t, "Allied bots", "2")
	g.change(t, "Players at this computer", "3")
	if c := g.skirmish.config(); c.Players != 4 {
		t.Errorf("%d commanders, want 4", c.Players)
	}
	g.change(t, "Players at this computer", "4")
	if c := g.skirmish.config(); c.Players != 4 || slices.ContainsFunc(g.menu.items, func(i item) bool { return i.label == "Allied bots" }) {
		t.Errorf("%d commanders, want 4 without bots", c.Players)
	}
}

func TestBothButtonsThrow(t *testing.T) {
	c := defaultControls()
	if in := c[0].read(holding(ebiten.KeyV, ebiten.KeyB), &padSet{}, true); in.Buttons != sim.Shoot|sim.Command {
		t.Errorf("the keys do %b", in.Buttons)
	}
	s := &padSet{{connected: true}}
	s[0].held[ebiten.StandardGamepadButtonFrontBottomRight], s[0].held[ebiten.StandardGamepadButtonFrontBottomLeft] = 1, 1
	if in := c[3].read(holding(), s, false); in.Buttons != sim.Shoot|sim.Command {
		t.Errorf("the triggers do %b", in.Buttons)
	}
}

// TestOldGrenadeKeyIsForgotten reads settings from when grenades had a key of their own, the seventh one.
func TestOldGrenadeKeyIsForgotten(t *testing.T) {
	files := storage.Memory{}
	s := store{files}
	want := defaults()
	want.Controls[1].Keys[fire] = ebiten.KeyQ
	s.save("settings", want)
	old := string(files["settings"])
	last := `"` + want.Controls[1].Keys[giveOrders].String() + `"`
	if strings.Count(old, last) != 1 {
		t.Fatalf("no %s in %s", last, old)
	}
	files["settings"] = []byte(strings.Replace(old, last, last+`, "P"`, 1))
	if got := s.settings(); got != want {
		t.Errorf("got %+v", got)
	}
}
