// Package client draws the game, plays its audio and reads player input.
package client

import (
	"math/rand/v2"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/sim"
)

// Every original level fills one screen of this size. The window can be any
// size; Ebitengine scales the picture and keeps its proportions.
const (
	ScreenWidth  = 1024
	ScreenHeight = 768
)

const (
	defaultDifficulty = 3
	defaultCap        = 50
	playerName        = "Commander"
)

type screen int

const (
	starting screen = iota // waits for a key, because browsers allow no sound before that
	playing
	paused
	finished
)

var pauseItems = []string{"Resume", "Restart", "Quit"}

// Game implements ebiten.Game.
type Game struct {
	assets *level.Assets
	rules  *sim.Rules
	level  *level.Level
	world  *sim.World

	screen  screen
	item    int // chosen in the pause menu
	mouse   bool
	fps     bool
	chat    chat
	sound   *sound
	phase   sim.Phase
	updated time.Time

	background *ebiten.Image
	pages      []*ebiten.Image
	pictures   map[*level.Image]*ebiten.Image
	sprites    []sim.Sprite
	text       fonts
}

func New() (*Game, error) {
	a, err := level.LoadAssets(assets.FS)
	if err != nil {
		return nil, err
	}
	l, err := a.Load(assets.FS, "levels/1-desert-canyon.json")
	if err != nil {
		return nil, err
	}
	g := &Game{assets: a, rules: sim.NewRules(a), level: l, sound: newSound(), pictures: map[*level.Image]*ebiten.Image{}}
	if g.text, err = loadFonts(); err != nil {
		return nil, err
	}
	for _, p := range a.Pages {
		g.pages = append(g.pages, ebiten.NewImageFromImage(p))
	}
	g.background = ebiten.NewImageFromImage(paint(a, l))
	g.restart()
	ebiten.SetTPS(sim.TicksPerSecond)
	return g, nil
}

func (g *Game) restart() {
	g.world = sim.New(g.rules, g.level, sim.Config{Players: 1, Difficulty: defaultDifficulty, Cap: defaultCap,
		Seed: rand.Uint64()})
	g.phase = sim.Playing
}

func (g *Game) begin() {
	g.restart()
	g.screen = playing
	g.sound.playMusic(g.level.Music, true)
}

func (g *Game) Update() error {
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	if !g.chat.open {
		if inpututil.IsKeyJustPressed(ebiten.KeyM) {
			g.mouse = !g.mouse
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyN) {
			g.sound.muted = !g.sound.muted
			g.sound.setVolume()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyF3) {
			g.fps = !g.fps
		}
	}
	g.updated = time.Now()

	switch g.screen {
	case starting:
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			return ebiten.Termination
		}
		if confirmed() {
			g.begin()
		}
	case playing:
		g.play()
	case paused:
		return g.pauseMenu()
	case finished:
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			return ebiten.Termination
		}
		if confirmed() {
			g.begin()
		}
	}
	return nil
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
		g.screen, g.item = paused, 0
		g.sound.pause(true)
		return
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter):
		g.chat.open = true
	default:
		in = readInput(g.world, 0, g.mouse)
	}
	g.world.Step([]sim.Input{in})
	for _, s := range g.world.Sounds() {
		g.sound.play(string(s))
	}
	if g.world.Phase != g.phase {
		g.phase = g.world.Phase
		if g.phase == sim.Won {
			g.sound.playMusic("blz-s1", false)
		} else {
			g.sound.playMusic("wrvu23", false)
		}
	}
	if g.world.Over {
		g.screen = finished
		g.chat = chat{}
	}
}

func (g *Game) pauseMenu() error {
	n := len(pauseItems)
	switch {
	case repeating(ebiten.KeyArrowUp), repeating(ebiten.KeyW):
		g.item = (g.item + n - 1) % n
	case repeating(ebiten.KeyArrowDown), repeating(ebiten.KeyS):
		g.item = (g.item + 1) % n
	}
	x, y := ebiten.CursorPosition()
	click := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	hit := false
	for i := range pauseItems {
		if r := menuRect(i); x >= r.Min.X && x < r.Max.X && y >= r.Min.Y && y < r.Max.Y && click {
			g.item, hit = i, true
		}
	}
	choice := -1
	if hit || inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		choice = g.item
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		choice = 0
	}
	switch choice {
	case 0:
		g.screen = playing
		g.sound.pause(false)
	case 1:
		g.begin()
	case 2:
		return ebiten.Termination
	}
	return nil
}

func (g *Game) Layout(_, _ int) (int, int) { return ScreenWidth, ScreenHeight }
