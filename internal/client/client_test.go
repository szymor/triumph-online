package client

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/sim"
	"github.com/szymor/triumph-online/internal/storage"
)

func TestAim(t *testing.T) {
	for want, d := range map[uint8][2]float64{1: {50, 0}, 9: {0, -50}, 17: {-50, 0}, 25: {0, 50}, 0: {2, 2}} {
		if got := aim(d[0], d[1]); got != want {
			t.Errorf("aim%v = %d, want %d", d, got, want)
		}
	}
}

func TestChatStaysForAWhile(t *testing.T) {
	now := time.Now()
	for age, want := range map[time.Duration]float64{0: 1, chatFresh: 1, 30 * time.Second: chatOld, 110 * time.Second: chatOld, chatShown: 0, time.Hour: 0} {
		l := chatLine{at: now.Add(-age)}
		if got := l.visible(now); math.Abs(got-want) > 1e-6 {
			t.Errorf("after %v, %.2f of a message is visible, want %.2f", age, got, want)
		}
	}
}

func TestChatText(t *testing.T) {
	c := newChat()
	c.typed("Zażółć ")
	c.typed("gęślą jaźń")
	if c.text != "Zażółć gęślą jaźń" {
		t.Errorf("got %q", c.text)
	}
	c.typed(strings.Repeat("ż", 200))
	if n := len([]rune(c.text)); n != protocol.MaxChat {
		t.Errorf("%d characters, want %d", n, protocol.MaxChat)
	}
	for range 2 * chatLines {
		c.add(chatLine{from: "a", text: "b"})
	}
	if len(c.lines) != chatLines {
		t.Errorf("%d lines, want %d", len(c.lines), chatLines)
	}
}

func newTestGame(t *testing.T, files storage.Storage) *Game {
	t.Helper()
	g, err := New(files, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	// The same games every time: some of them would be won without a player, and tests need to lose.
	seed := uint64(0)
	g.seed = func() uint64 { seed++; return seed }
	return g
}

func (g *Game) choose(t *testing.T, label string) {
	t.Helper()
	for _, i := range g.menu.items {
		if strings.HasPrefix(i.label, label) {
			i.act()
			if g.err != nil {
				t.Fatal(g.err)
			}
			return
		}
	}
	t.Fatalf("no %q in the menu", label)
}

// finish idles until the mission is over.
func (g *Game) finish(t *testing.T) {
	t.Helper()
	g.begin()
	g.open(true)
	for range 30 * 60 * sim.TicksPerSecond {
		if g.skippable() {
			g.skip()
		}
		if g.step(sim.Input{}); g.screen != playing {
			return
		}
	}
	t.Fatal("the mission never ended")
}

// TestLevelOpensBeforeTheGame checks that nothing moves until the level is open, as in the original.
func TestLevelOpensBeforeTheGame(t *testing.T) {
	g := newTestGame(t, storage.Memory{})
	g.newCampaign()
	g.begin()
	ticks := 0
	for ; g.screen == opening && ticks < 1000; ticks++ {
		if g.game != nil && g.game.Frame().Tick != 0 {
			t.Fatal("the game runs while the level opens")
		}
		if music := g.sound.tune == g.level.Music; music != (ticks >= closingTicks) {
			t.Fatalf("tick %d: the music is %q", ticks, g.sound.tune)
		}
		g.open(false)
	}
	if s := float64(ticks) / sim.TicksPerSecond; g.screen != playing || math.Abs(s-4.4) > 0.05 {
		t.Errorf("screen %d after %.2f s", g.screen, s)
	}
}

func TestSentences(t *testing.T) {
	got := sentences("THE BRODIAKS LEFT.  IT'S 2 DAYS TO THE ZALA QUADRANT!\n\nTHE 4th LEVEL.")
	if want := "The Brodiaks left.  It's 2 days to the Zala Quadrant!\n\nThe 4th level."; got != want {
		t.Errorf("got %q", got)
	}
}

// TestGoals checks that the intro finds the goals of every mission and that they fit on the screen.
func TestGoals(t *testing.T) {
	g := newTestGame(t, storage.Memory{})
	for n := 1; n <= 9; n++ {
		orders, err := g.briefing(n)
		if err != nil {
			t.Fatal(err)
		}
		found := goals(orders)
		if want := strings.Count(orders, ":::::") / 2; len(found) != want || want < 1 || want > 2 {
			t.Errorf("mission %d: %d goals, want %d", n, len(found), want)
		}
		for _, s := range found {
			if w := text.Advance(s, g.text.normal); w > ScreenWidth-100 {
				t.Errorf("mission %d: %q is %.0f wide", n, s, w)
			}
		}
	}
}

// TestFinale checks the slow motion, and that the result is saved at once and stays until the player presses a key.
func TestFinale(t *testing.T) {
	for _, wait := range []float64{2, 60} {
		g := newTestGame(t, storage.Memory{})
		g.newCampaign()
		g.begin()
		g.open(true)
		for i := 0; !g.finale.on; i++ {
			if g.step(sim.Input{}); i > 30*60*sim.TicksPerSecond {
				t.Fatal("the mission never ended")
			}
		}
		if g.finale.title != "MISSION FAILED" || g.skippable() {
			t.Fatalf("%q, skippable: %v", g.finale.title, g.skippable())
		}
		if saved := g.store.campaign(); saved == nil || !saved.Failed {
			t.Errorf("the lost mission is not saved: %+v", saved)
		}
		from, ticks := g.game.Frame().Tick, 0
		for ; g.screen == playing; ticks++ {
			if battle := g.game.Frame().Tick - from; ticks == 100 && math.Abs(float64(battle)-100*slowPace) > 1 {
				t.Errorf("the battle moved %d ticks in 100", battle)
			}
			if float64(ticks) >= wait*sim.TicksPerSecond {
				if !g.skippable() {
					t.Fatalf("no key ends the finale after %.0f s", wait)
				}
				g.skip()
			}
			battle := g.game.Frame().Tick
			g.step(sim.Input{})
			if g.screen == playing && ticks > 20*sim.TicksPerSecond && (g.game.Frame().Tick != battle || g.between() != 1) {
				t.Fatal("the battle still moves after its end")
			}
		}
		if s := float64(ticks) / sim.TicksPerSecond; math.Abs(s-wait-leaveFor) > 0.05 {
			t.Errorf("the finale took %.2f s with a key after %.0f s", s, wait)
		}
	}
}

func TestCampaignFromStartToEnd(t *testing.T) {
	files := storage.Memory{}
	g := newTestGame(t, files)
	g.settings.Muted = true
	g.applySettings()
	g.title()
	g.choose(t, "New campaign")
	g.choose(t, "Begin")
	if g.screen != briefed || g.level.Name != "Desert Canyon" {
		t.Fatalf("screen %d, level %q", g.screen, g.level.Name)
	}

	// Losing without merits ends the campaign.
	g.finish(t)
	if g.screen != failed || !g.campaign.Failed {
		t.Fatalf("screen %d after an idle game: %+v", g.screen, g.campaign)
	}
	for _, n := range g.finale.numbers {
		if n.label == "MERITS" {
			t.Errorf("the lost mission shows %d merits, which nobody gets", n.value)
		}
	}
	g.choose(t, "Mission aborted")
	if g.store.campaign() != nil {
		t.Fatal("the lost campaign is still saved")
	}

	// Every mission has a briefing that leaves room for the results.
	g.choose(t, "New campaign")
	g.choose(t, "Begin")
	for n := 1; n <= campaign.Missions; n++ {
		if g.screen != briefed || g.campaign.Mission != n || g.level.Number != n {
			t.Fatalf("screen %d, mission %d, level %d; want mission %d", g.screen, g.campaign.Mission, g.level.Number, n)
		}
		if w := g.sheet.words; w[len(w)-1].y+g.sheet.face.Size > pageBottom {
			t.Errorf("the briefing of mission %d ends at %.0f", n, w[len(w)-1].y)
		}
		if len(g.sheet.goals) == 0 || len(g.sheet.marks) == 0 {
			t.Errorf("mission %d has %d goals and %d units on the map", n, len(g.sheet.goals), len(g.sheet.marks))
		}
		if n == 5 {
			// Another program run continues where this one stopped.
			g = newTestGame(t, files)
			g.title()
			g.choose(t, "Continue")
			g.finish(t)
			g.choose(t, "Yes")
			if g.campaign.Merits != 4*50*4-100 {
				t.Errorf("%d merits after a retry", g.campaign.Merits)
			}
		}
		g.campaign.Win(sim.Score{Kills: 50}, 0)
		g.resume()
		if g.err != nil {
			t.Fatal(g.err)
		}
	}
	if g.screen != ended || !g.ending.real || g.store.campaign() != nil {
		t.Errorf("screen %d after the last mission", g.screen)
	}
}

func TestHelpFits(t *testing.T) {
	g := newTestGame(t, storage.Memory{})
	for n, p := range helpPages {
		if p.object != "" && g.pictureOf(p.object) == nil {
			t.Errorf("no picture of %q", p.object)
		}
		words, bottom := justified(g.helpText(n), g.helpFace(n), helpLeft, pageTop, g.helpColumn(n))
		if len(words) < 1 || bottom > pageBottom {
			t.Errorf("page %q ends at %.0f", p.title, bottom)
		}
	}
}

func TestSettingsAreCheckedAndKept(t *testing.T) {
	s := store{storage.Memory{"settings": []byte(`{"Difficulty": 99, "Sound": -3, "Mouse": true}`), "campaign": []byte(`{`)}}
	got := s.settings()
	if got.Difficulty != 5 || got.Sound != 0 || got.Controls[0].Device != keyboardAndMouse || got.Players != 1 || got.Cap != defaults().Cap {
		t.Errorf("got %+v", got)
	}
	got.Music = 7
	s.save("settings", got)
	if s.settings() != got {
		t.Errorf("read %+v, want %+v", s.settings(), got)
	}
	if s.campaign() != nil {
		t.Error("read a broken campaign")
	}
}

// The troops of Desert Canyon win about half of all games at the lowest difficulty without help.
func TestPlayedWinCounts(t *testing.T) {
	g := newTestGame(t, storage.Memory{})
	g.settings.Difficulty, g.settings.Muted = campaign.MinDifficulty, true
	g.applySettings()
	for range 25 {
		g.newCampaign()
		g.finish(t)
		if g.screen == failed {
			continue
		}
		if s := g.campaign; g.screen != briefed || s.Mission != 2 || s.Last.Kills == 0 || s.Merits != s.Last.Merits() {
			t.Errorf("screen %d after a win: %+v", g.screen, s)
		}
		if n := g.finale.numbers[2]; n.label != "MERITS" || n.value != g.campaign.Merits {
			t.Errorf("the result shows %+v, want %d merits", n, g.campaign.Merits)
		}
		if saved := g.store.campaign(); saved == nil || *saved != g.campaign {
			t.Errorf("saved %+v, want %+v", saved, g.campaign)
		}
		return
	}
	t.Fatal("never won")
}

// change moves the value of a line in the menu until it is the wanted one.
func (g *Game) change(t *testing.T, label, want string) {
	t.Helper()
	for range 20 {
		for _, i := range g.menu.items {
			if i.label != label {
				continue
			}
			if i.value() == want {
				return
			}
			i.change(1)
			break
		}
	}
	t.Fatalf("%s never became %s", label, want)
}

func TestSkirmishFromSetupToResults(t *testing.T) {
	files := storage.Memory{}
	g := newTestGame(t, files)
	g.settings.Muted = true
	g.applySettings()
	g.title()
	g.choose(t, "Skirmish")
	play := func(mode string) {
		t.Helper()
		g.change(t, "Mode", mode)
		g.choose(t, "Start")
		g.open(true)
		for range 20 * 60 * sim.TicksPerSecond {
			if g.skippable() {
				g.skip()
			}
			if g.step(sim.Input{}); g.screen != playing {
				break
			}
		}
		if g.screen != reported {
			t.Fatalf("screen %d after a game of %s", g.screen, mode)
		}
		g.choose(t, "Change")
	}

	g.change(t, "Difficulty", "very hard")
	play("Extermination")
	play("Survival")
	if g.records["1-5"] < 1 {
		t.Errorf("records %v", g.records)
	}

	g.change(t, "Mode", "Army vs Army")
	g.change(t, "Your team", "Red")
	g.change(t, "Commander 2", "Red bot")
	if g.choose(t, "Start"); g.screen != arranged {
		t.Fatal("started without an enemy")
	}
	g.change(t, "Commander 3", "Blue bot")
	play("Army vs Army")
	if len(g.game.Frame().Players) != 3 || g.game.Frame().Players[0].Team != 1 || g.game.Frame().Players[2].Team != 0 {
		t.Errorf("players %+v", g.game.Frame().Players)
	}

	g = newTestGame(t, files)
	if s := g.skirmish; s.Mode != sim.Versus || s.Team != 1 || s.Rivals != [3]int{2, 1, 0} || g.records["1-5"] < 1 {
		t.Errorf("the choices were not kept: %+v, %v", s, g.records)
	}
}

func TestSetupOffersOnlySuitableLevels(t *testing.T) {
	s := defaultSkirmish()
	s.Mode = sim.Versus
	seen := map[int]bool{}
	for range 20 {
		if s.nextLevel(1); sim.Bases(s.Level) == 0 {
			t.Fatalf("level %d", s.Level)
		}
		seen[s.Level] = true
	}
	if len(seen) != 8 {
		t.Errorf("%d levels", len(seen))
	}
	s.Level = 7
	if s.check(); s.Level == 7 {
		t.Error("kept a level that does not suit the mode")
	}
}

// TestSoundsAreReadyEarly checks that no sound has to be unpacked during a battle.
func TestSoundsAreReadyEarly(t *testing.T) {
	newTestGame(t, storage.Memory{})
	names := soundNames()
	if len(names) < 50 {
		t.Fatalf("only %d sounds", len(names))
	}
	ready := func() (n int) {
		effects.mu.Lock()
		defer effects.mu.Unlock()
		for _, name := range names {
			if len(effects.pcm[name]) > 0 {
				n++
			}
		}
		return n
	}
	for limit := time.Now().Add(30 * time.Second); ready() < len(names); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatalf("%d of %d sounds are ready", ready(), len(names))
		}
	}
}
