// Package client draws the game, plays its audio and reads player input.
package client

import (
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/session"
	"github.com/szymor/triumph-online/internal/sim"
	"github.com/szymor/triumph-online/internal/storage"
)

// The size of the picture that the game draws, in the shape of a wide screen. The window can have any size; Ebitengine
// scales the picture and keeps its proportions.
const (
	ScreenWidth  = 1366
	ScreenHeight = 768
)

// The battlefield is as large as a level. It fills the height of the screen, between two panels.
const (
	FieldWidth  = 1024
	FieldHeight = 768
	PanelWidth  = (ScreenWidth - FieldWidth) / 2
)

type screen int

const (
	starting screen = iota // waits for a key, because browsers allow no sound before that
	titled
	optioned
	planned // the setup of a new campaign
	helped
	aboutShown
	tuned // the players at this computer and their keys
	briefed
	supplied // what merits buy before a mission
	arranged // the setup of a skirmish
	reported // and its results
	opening  // the level, before the game begins
	playing
	paused
	failed
	ended
	lobbied  // the rooms of a server
	roomed   // one of them
	waited   // for a server
	prompted // for a line of text
)

// Game implements ebiten.Game.
type Game struct {
	assets *level.Assets
	rules  *sim.Rules
	level  *level.Level
	game   session.Game

	store    store
	settings settings
	campaign campaign.State
	skirmish skirmish
	records  map[string]int // the best waves of Survival
	best     int            // the record before the last game

	screen screen
	sheet  sheet
	intro  intro
	menu   menu
	back   func() // leaves the options
	tuning tuning
	// fighting is set while a game waits behind the menus. Then nobody can join or leave.
	fighting  bool
	unplugged bool    // the game has stopped once for a gamepad that is missing
	aims      []uint8 // where gamepads point, to show it
	page      int     // of the instructions
	orders    string  // the text of the briefing
	ending    ending
	quit      bool
	err       error

	net        *online // nil when not connected
	muted      map[int]bool
	prompt     prompt
	reading    bool // the briefing of a room
	shopping   bool // the supplies of a room
	turned     int  // ticks on the way from the briefing to the supplies
	layer      *ebiten.Image
	place      string // the line of the title's menu whose page is open
	givenUp    string // the saved campaign that a new one replaces
	before     screen // the last one
	seen       screen // the one whose time is counted
	entered    int    // ticks since it has opened
	levelNames map[int]string
	test       *session.Conn
	tested     string // what came out

	fps     bool
	chat    chat
	sound   *sound
	phase   sim.Phase
	finale  finale
	updated time.Time

	background *ebiten.Image
	view       *ebiten.Image // the battlefield
	edges      *ebiten.Image
	fading     *ebiten.Image
	previews   map[int]*ebiten.Image
	letters    map[casting][]letter
	scenes     map[string]*ebiten.Image
	pages      []*ebiten.Image
	pictures   map[*level.Image]*ebiten.Image
	uniforms   map[uniform]*ebiten.Image
	text       fonts
	wrapped    map[string][]line

	seed func() uint64 // for the next game

	full    bool // the screen
	left    bool // the full screen, with the browser's own key for that
	started bool // something was drawn
}

// New loads the game. A mission other than 0 starts a new campaign there, for testing.
func New(files storage.Storage, mission int, silent bool) (*Game, error) {
	a, err := level.LoadAssets(assets.FS)
	if err != nil {
		return nil, err
	}
	g := &Game{assets: a, rules: sim.NewRules(a), store: store{files}, sound: newSound(silent), seed: rand.Uint64,
		pictures: map[*level.Image]*ebiten.Image{}, scenes: map[string]*ebiten.Image{}, wrapped: map[string][]line{},
		previews: map[int]*ebiten.Image{}, letters: map[casting][]letter{},
		uniforms: map[uniform]*ebiten.Image{}, muted: map[int]bool{}, levelNames: map[int]string{}, records: map[string]int{}, skirmish: defaultSkirmish()}
	if g.text, err = loadFonts(); err != nil {
		return nil, err
	}
	for _, p := range a.Pages {
		g.pages = append(g.pages, ebiten.NewImageFromImage(p))
	}
	g.settings = g.store.settings()
	if inBrowser {
		g.settings.Fullscreen = false // a page may only ask for it when the player presses something
	}
	if !g.store.load("skirmish", &g.skirmish) {
		g.skirmish = defaultSkirmish()
	}
	g.skirmish.check()
	if !g.store.load("records", &g.records) || g.records == nil {
		g.records = map[string]int{}
	}
	g.applySettings()
	ebiten.SetTPS(sim.TicksPerSecond)
	if mission != 0 {
		g.campaign = campaign.New(g.settings.Difficulty, g.settings.Cap)
		g.campaign.Mission = mission
		if !g.campaign.Valid() || g.campaign.Finished() {
			return nil, fmt.Errorf("there is no mission %d", mission)
		}
		g.resume()
	}
	return g, g.err
}

// fail stops the game with an error at the end of the tick.
func (g *Game) fail(err error) { g.err = err }

func (g *Game) loadMission(n int) error {
	var err error
	if g.level, err = g.assets.LoadNumber(assets.FS, n); err != nil {
		return err
	}
	if g.background != nil {
		g.background.Deallocate()
	}
	g.background = ebiten.NewImageFromImage(paint(g.assets, g.level))
	return nil
}

func (g *Game) begin() {
	g.start(sim.Config{Players: g.settings.Players, Difficulty: g.campaign.Difficulty, Cap: g.campaign.Cap,
		Supplies: g.campaign.Supplies})
}

// enter shows a game that already runs on the loaded level.
func (g *Game) enter(game session.Game) {
	g.show(game)
	g.screen = playing
	g.sound.playMusic(g.level.Music, true)
}

func (g *Game) show(game session.Game) {
	g.game = game
	g.phase = sim.Playing
	g.finale = finale{}
	if g.net == nil {
		g.chat = newChat()
	}
}

func (g *Game) Update() error {
	pads.update()
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		g.settings.Fullscreen = !ebiten.IsFullscreen()
		g.remember()
	}
	if inBrowser {
		g.followBrowser()
	}
	if !g.chat.open && g.screen != prompted && !g.tuning.waiting {
		if inpututil.IsKeyJustPressed(ebiten.KeyM) && g.free(ebiten.KeyM) && g.screen != tuned {
			g.toggleMouse()
			g.remember()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyN) && g.free(ebiten.KeyN) {
			g.settings.Muted = !g.settings.Muted
			g.remember()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyF3) {
			g.fps = !g.fps
		}
	}
	g.updated = time.Now()
	g.updateTurn()
	g.updateTest()
	if g.net != nil {
		g.updateOnline()
	}

	escape := escaped() || g.left
	switch g.screen {
	case starting:
		if anyKey() {
			g.title()
		}
	case titled, failed, reported:
		g.menu.update()
	case optioned, planned, arranged, supplied:
		if escape {
			g.back()
		} else {
			g.menu.update()
		}
	case tuned:
		g.updateTuning()
	case aboutShown:
		g.updateAbout()
	case helped:
		g.updateHelp()
	case briefed:
		g.sheet.ticks++
		if escape {
			g.title()
		} else if inpututil.IsKeyJustPressed(ebiten.KeyP) || pads.pressed(ebiten.StandardGamepadButtonRightTop) {
			g.choosePlayers(g.brief)
		} else if anyKey() {
			g.supply()
		}
	case opening:
		g.open(escape || confirmed())
	case playing:
		g.play()
	case paused:
		if escape || started() {
			g.unpause()
		} else {
			g.menu.update()
		}
	case ended:
		g.updateEnding()
	case lobbied, roomed:
		g.updateRooms()
	case waited:
		if escape {
			g.disconnect()
			g.title()
		}
	case prompted:
		g.prompt.update(g)
	}
	g.follow()
	if g.err != nil {
		return g.err
	}
	if g.quit {
		return ebiten.Termination
	}
	return nil
}

// followBrowser takes notice of what the player does with the browser itself.
func (g *Game) followBrowser() {
	full := ebiten.IsFullscreen()
	// F11 and the options change the setting first. The browser's own way out is Esc, and the game does not hear of that key.
	g.left = g.full && !full && g.settings.Fullscreen && inpututil.KeyPressDuration(ebiten.KeyEscape) == 0
	if full != g.full {
		g.full, g.settings.Fullscreen = full, full
	}
	battle := g.screen == opening || g.screen == playing || g.screen == paused
	warnBeforeLeaving(battle || g.net != nil && g.net.room != nil)
}

// remember applies and saves settings that a key has changed.
func (g *Game) remember() {
	g.applySettings()
	g.store.save("settings", g.settings)
}

func (g *Game) play() {
	var in []sim.Input
	missing := g.missing() >= 0
	stop := (missing && !g.unplugged || pageHidden()) && g.net == nil && !g.finale.on
	g.unplugged = missing
	chatKey, chat := g.chatKey()
	switch {
	case g.chat.open:
		g.say(g.chat.update())
	case g.skippable() && g.continued():
		g.skip()
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape), started(), stop, g.left:
		if g.pause(); g.net != nil {
			break // nobody can stop an online game
		}
		g.sound.pause(true)
		return
	case chat && inpututil.IsKeyJustPressed(chatKey):
		g.chat.open = true
	default:
		in = g.readInputs()
	}
	g.aims = g.aims[:0]
	for n, c := range g.playing() {
		if n < len(in) && c.Device.gamepad() >= 0 {
			g.aims = append(g.aims, in[n].Aim)
		} else {
			g.aims = append(g.aims, 0)
		}
	}
	if g.net == nil || g.net.alive() {
		g.step(in...)
	}
}

// step runs one tick of the game and moves on when it is over.
func (g *Game) step(in ...sim.Input) {
	if g.tick() {
		g.game.Step(in...)
		for _, s := range g.game.Frame().Sounds {
			g.sound.play(string(s))
		}
	}
	f := g.game.Frame()
	if f.Phase != g.phase {
		g.phase = f.Phase
		g.conclude()
		if g.won() {
			g.sound.playMusic("blz-s1", false)
		} else {
			g.sound.playMusic("wrvu23", false)
		}
	}
	if g.net != nil {
		if f.Over {
			g.debrief()
		}
		return
	}
	if !g.finished() {
		return
	}
	if f.Mode != sim.Campaign {
		g.report()
		return
	}
	g.resume()
}

func (g *Game) pause() {
	g.screen, g.fighting = paused, true
	leave := item{label: "Quit to the title", act: g.title}
	if g.net != nil {
		leave = item{label: "Leave the game", act: g.leaveRoom}
	}
	g.menu = menu{top: 330, left: (ScreenWidth - 380) / 2, width: 380, items: []item{
		{label: "Resume", act: g.unpause},
		{label: "Options", act: func() { g.options(g.pause) }},
		leave,
	}}
}

func (g *Game) unpause() {
	g.screen = playing
	g.sound.pause(false)
}

func (g *Game) Layout(_, _ int) (int, int) { return ScreenWidth, ScreenHeight }
