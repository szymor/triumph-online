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

// Every original level fills one screen of this size. The window can be any
// size; Ebitengine scales the picture and keeps its proportions.
const (
	ScreenWidth  = 1024
	ScreenHeight = 768
)

type screen int

const (
	starting screen = iota // waits for a key, because browsers allow no sound before that
	titled
	optioned
	helped
	briefed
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
	opened opened
	menu   menu
	back   func() // leaves the options
	page   int    // of the instructions
	orders string // the text of the briefing
	ending ending
	quit   bool
	err    error

	net        *online // nil when not connected
	muted      map[int]bool
	prompt     prompt
	reading    bool // the briefing of a room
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
	view       *ebiten.Image // the battlefield during the finale
	edges      *ebiten.Image
	scenes     map[string]*ebiten.Image
	pages      []*ebiten.Image
	pictures   map[*level.Image]*ebiten.Image
	uniforms   map[uniform]*ebiten.Image
	text       fonts
	wrapped    map[string][]line
}

// New loads the game. A mission other than 0 starts a new campaign there, for testing.
func New(files storage.Storage, mission int) (*Game, error) {
	a, err := level.LoadAssets(assets.FS)
	if err != nil {
		return nil, err
	}
	g := &Game{assets: a, rules: sim.NewRules(a), store: store{files}, sound: newSound(),
		pictures: map[*level.Image]*ebiten.Image{}, scenes: map[string]*ebiten.Image{}, wrapped: map[string][]line{},
		uniforms: map[uniform]*ebiten.Image{}, muted: map[int]bool{}, levelNames: map[int]string{}, records: map[string]int{}, skirmish: defaultSkirmish()}
	if g.text, err = loadFonts(); err != nil {
		return nil, err
	}
	for _, p := range a.Pages {
		g.pages = append(g.pages, ebiten.NewImageFromImage(p))
	}
	g.settings = g.store.settings()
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
		if !g.campaign.Valid() {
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
	g.start(sim.Config{Players: 1, Difficulty: g.campaign.Difficulty, Cap: g.campaign.Cap})
}

// How long the original takes to close a briefing and to open a level, from and to the middle.
const (
	closingTicks = 340 * sim.TicksPerSecond / 1000
	openingTicks = 4060 * sim.TicksPerSecond / 1000
)

// opened is how far a level has opened.
type opened struct {
	from  screen       // what closes before
	next  session.Game // nil once the level is seen
	ticks int
}

// start opens the loaded level and then begins a game on it.
func (g *Game) start(c sim.Config) {
	c.Seed = rand.Uint64()
	g.opened = opened{from: g.screen, next: session.NewLocal(g.rules, g.level, c)}
	g.screen = opening
}

// open lets the music play alone while the level opens. Everything else waits until it is open.
func (g *Game) open(skip bool) {
	g.opened.ticks++
	if g.opened.next != nil && (skip || g.opened.ticks >= closingTicks) {
		g.show(g.opened.next)
		g.opened.next = nil
		g.sound.playMusic(g.level.Music, true)
	}
	if skip || g.opened.ticks >= closingTicks+openingTicks {
		g.screen = playing
	}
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
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		g.settings.Fullscreen = !ebiten.IsFullscreen()
		g.remember()
	}
	if !g.chat.open && g.screen != prompted {
		if inpututil.IsKeyJustPressed(ebiten.KeyM) {
			g.settings.Mouse = !g.settings.Mouse
			g.remember()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyN) {
			g.settings.Muted = !g.settings.Muted
			g.remember()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyF3) {
			g.fps = !g.fps
		}
	}
	g.updated = time.Now()
	g.updateTest()
	if g.net != nil {
		g.updateOnline()
	}

	escape := inpututil.IsKeyJustPressed(ebiten.KeyEscape)
	switch g.screen {
	case starting:
		if anyKey() {
			g.title()
		}
	case titled, failed, reported:
		g.menu.update()
	case optioned, arranged:
		if escape {
			g.back()
		} else {
			g.menu.update()
		}
	case helped:
		g.updateHelp()
	case briefed:
		if escape {
			g.title()
		} else if anyKey() {
			g.begin()
		}
	case opening:
		g.open(escape || confirmed())
	case playing:
		g.play()
	case paused:
		if escape {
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
	if g.err != nil {
		return g.err
	}
	if g.quit {
		return ebiten.Termination
	}
	return nil
}

// remember applies and saves settings that a key has changed.
func (g *Game) remember() {
	g.applySettings()
	g.store.save("settings", g.settings)
}

func confirmed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeySpace) || inpututil.IsKeyJustPressed(ebiten.KeyEnter) ||
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
}

func (g *Game) play() {
	var in sim.Input
	switch {
	case g.chat.open:
		g.say(g.chat.update())
	case g.skippable() && confirmed():
		g.skip()
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		if g.pause(); g.net != nil {
			break // nobody can stop an online game
		}
		g.sound.pause(true)
		return
	case entered():
		g.chat.open = true
	default:
		in = g.readInput()
	}
	if g.net == nil || g.net.alive() {
		g.step(in)
	}
}

// step runs one tick of the game and moves on when it is over.
func (g *Game) step(in sim.Input) {
	if g.tick() {
		g.game.Step(in)
		for _, s := range g.game.Frame().Sounds {
			g.sound.play(string(s))
		}
	}
	f := g.game.Frame()
	result := f.Result(g.game.Slot())
	if f.Phase != g.phase {
		g.phase = f.Phase
		g.conclude()
		if result == sim.Won {
			g.sound.playMusic("blz-s1", false)
		} else {
			g.sound.playMusic("wrvu23", false)
		}
	}
	if !f.Over && (g.net != nil || g.finale.ticks < sim.BannerTicks) {
		return
	}
	if g.net != nil {
		g.debrief()
		return
	}
	if f.Mode != sim.Campaign {
		g.report()
		return
	}
	if result == sim.Lost {
		g.campaign.Lose()
	} else {
		g.campaign.Win(f.Score)
	}
	if g.campaign.Finished() {
		g.end()
	} else {
		g.resume()
	}
}

func (g *Game) pause() {
	g.screen = paused
	leave := item{label: "Quit to the title", act: g.title}
	if g.net != nil {
		leave = item{label: "Leave the game", act: g.leaveRoom}
	}
	g.menu = menu{top: 320, items: []item{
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
