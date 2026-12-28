// Package client draws the game, plays its audio and reads player input.
package client

import (
	"fmt"
	"io/fs"
	"math/rand/v2"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/sim"
	"github.com/szymor/triumph-online/internal/storage"
)

// Every original level fills one screen of this size. The window can be any
// size; Ebitengine scales the picture and keeps its proportions.
const (
	ScreenWidth  = 1024
	ScreenHeight = 768
)

const playerName = "Commander"

type screen int

const (
	starting screen = iota // waits for a key, because browsers allow no sound before that
	titled
	optioned
	helped
	briefed
	arranged // the setup of a skirmish
	reported // and its results
	playing
	paused
	failed
	ended
)

// Game implements ebiten.Game.
type Game struct {
	assets *level.Assets
	rules  *sim.Rules
	level  *level.Level
	world  *sim.World

	store    store
	settings settings
	campaign campaign.State
	skirmish skirmish
	records  map[string]int // the best waves of Survival
	best     int            // the record before the last game
	bots     []*sim.Bot     // of every player but the first

	screen screen
	menu   menu
	back   func() // leaves the options
	page   int    // of the instructions
	orders string // the text of the briefing
	ending ending
	quit   bool
	err    error

	fps     bool
	chat    chat
	sound   *sound
	phase   sim.Phase
	updated time.Time

	background *ebiten.Image
	scenes     map[string]*ebiten.Image
	pages      []*ebiten.Image
	pictures   map[*level.Image]*ebiten.Image
	uniforms   map[uniform]*ebiten.Image
	sprites    []sim.Sprite
	text       fonts
	wrapped    map[string][]string
}

// New loads the game. A mission other than 0 starts a new campaign there, for testing.
func New(files storage.Storage, mission int) (*Game, error) {
	a, err := level.LoadAssets(assets.FS)
	if err != nil {
		return nil, err
	}
	g := &Game{assets: a, rules: sim.NewRules(a), store: store{files}, sound: newSound(),
		pictures: map[*level.Image]*ebiten.Image{}, scenes: map[string]*ebiten.Image{}, wrapped: map[string][]string{},
		uniforms: map[uniform]*ebiten.Image{}, records: map[string]int{}, skirmish: defaultSkirmish()}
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
	names, err := fs.Glob(assets.FS, fmt.Sprintf("levels/%d-*.json", n))
	if err != nil {
		return err
	}
	if len(names) != 1 {
		return fmt.Errorf("found %d levels for mission %d", len(names), n)
	}
	if g.level, err = g.assets.Load(assets.FS, names[0]); err != nil {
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

// start begins a game on the loaded level.
func (g *Game) start(c sim.Config) {
	c.Seed = rand.Uint64()
	g.world = sim.New(g.rules, g.level, c)
	g.bots = nil
	for n := 1; n < c.Players; n++ {
		g.bots = append(g.bots, sim.NewBot(g.world, n))
	}
	g.phase = sim.Playing
	g.chat = chat{}
	g.screen = playing
	g.sound.playMusic(g.level.Music, true)
}

func (g *Game) Update() error {
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		g.settings.Fullscreen = !ebiten.IsFullscreen()
		g.remember()
	}
	if !g.chat.open {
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
		g.chat.update(playerName)
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		g.sound.pause(true)
		g.pause()
		return
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter):
		g.chat.open = true
	default:
		in = readInput(g.world, 0, g.settings.Mouse)
	}
	g.step(in)
}

// step runs one tick of the game and moves on when it is over.
func (g *Game) step(in sim.Input) {
	inputs := []sim.Input{in}
	for _, b := range g.bots {
		inputs = append(inputs, b.Play())
	}
	g.world.Step(inputs)
	for _, s := range g.world.Sounds() {
		g.sound.play(string(s))
	}
	if g.world.Phase != g.phase {
		g.phase = g.world.Phase
		if g.world.Result(0) == sim.Won {
			g.sound.playMusic("blz-s1", false)
		} else {
			g.sound.playMusic("wrvu23", false)
		}
	}
	if !g.world.Over {
		return
	}
	if g.world.Mode() != sim.Campaign {
		g.report()
		return
	}
	if g.phase == sim.Lost {
		g.campaign.Lose()
	} else {
		g.campaign.Win(g.world.Score)
	}
	if g.campaign.Finished() {
		g.end()
	} else {
		g.resume()
	}
}

func (g *Game) pause() {
	g.screen = paused
	g.menu = menu{top: 320, items: []item{
		{label: "Resume", act: g.unpause},
		{label: "Options", act: func() { g.options(g.pause) }},
		{label: "Quit to the title", act: g.title},
	}}
}

func (g *Game) unpause() {
	g.screen = playing
	g.sound.pause(false)
}

func (g *Game) Layout(_, _ int) (int, int) { return ScreenWidth, ScreenHeight }
