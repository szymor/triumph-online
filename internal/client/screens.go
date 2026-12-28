package client

import (
	"fmt"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/sim"
)

// scene returns the picture of one of the original's screens.
func (g *Game) scene(name string) *ebiten.Image {
	if g.scenes[name] == nil {
		l, err := g.assets.Load(assets.FS, "screens/"+name+".json")
		if err != nil {
			g.fail(err)
			return ebiten.NewImage(1, 1)
		}
		g.scenes[name] = ebiten.NewImageFromImage(paint(g.assets, l))
	}
	return g.scenes[name]
}

const (
	sceneTitle  = "02-title"
	scenePlanet = "22-continue"
)

// line is a part of a text. The last one of its paragraph is not stretched to the full width.
type line struct {
	text string
	last bool
}

// wrapped splits a text into lines that fit a width.
func wrapped(s string, width float64, measure func(string) float64) []line {
	var lines []line
	for _, paragraph := range strings.Split(s, "\n") {
		now := ""
		for _, word := range strings.Fields(paragraph) {
			switch longer := now + " " + word; {
			case now == "":
				now = word
			case measure(longer) > width:
				lines = append(lines, line{text: now})
				now = word
			default:
				now = longer
			}
		}
		lines = append(lines, line{now, true})
	}
	return lines
}

// paragraph writes a justified text over several lines and returns the position below it.
func (g *Game) paragraph(dst *ebiten.Image, s string, face *text.GoTextFace, x, y, width float64) float64 {
	key := fmt.Sprint(face.Size, width, s)
	lines, ok := g.wrapped[key]
	if !ok {
		lines = wrapped(s, width, func(s string) float64 { return text.Advance(s, face) })
		g.wrapped[key] = lines
	}
	words, bottom := spread(lines, face, x, y, width)
	for _, w := range words {
		write(dst, w.text, face, w.x, w.y, text.AlignStart, green)
	}
	return bottom
}

// word is a part of a text in its place.
type word struct {
	text string
	x, y float64
}

// justified wraps a text and finds the place of every word. It also returns the position below the text.
func justified(s string, face *text.GoTextFace, x, y, width float64) ([]word, float64) {
	return spread(wrapped(s, width, func(s string) float64 { return text.Advance(s, face) }), face, x, y, width)
}

// spread stretches lines to the full width.
func spread(lines []line, face *text.GoTextFace, x, y, width float64) ([]word, float64) {
	var out []word
	for _, l := range lines {
		if words := strings.Fields(l.text); l.last || len(words) < 2 {
			out = append(out, word{l.text, x, y})
		} else {
			free := width
			for _, w := range words {
				free -= text.Advance(w, face)
			}
			at := x
			for _, w := range words {
				out = append(out, word{w, at, y})
				at += text.Advance(w, face) + free/float64(len(words)-1)
			}
		}
		y += face.Size * 1.3
	}
	return out, y
}

func anyKey() bool {
	return len(inpututil.AppendJustPressedKeys(nil)) > 0 || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
}

// The title.

func (g *Game) title() {
	g.screen = titled
	g.sound.playMusic("ncar-mix", true)
	saved := g.store.campaign()
	m := menu{top: 350}
	if saved != nil {
		m.items = append(m.items, item{label: fmt.Sprintf("Continue: mission %d", saved.Mission), act: func() {
			g.campaign = *saved
			g.resume()
		}})
	}
	m.items = append(m.items, item{label: "New campaign", act: func() {
		if saved == nil {
			g.newCampaign()
			return
		}
		g.menu = menu{top: 380, chosen: 1, items: []item{
			{label: "Give up the saved campaign", act: g.newCampaign}, {label: "Back", act: g.title}}}
	}},
		item{label: "Skirmish", act: g.setup},
		item{label: "Online", act: g.online},
		item{label: "Options", act: func() { g.options(g.title) }},
		item{label: "How to play", act: g.help})
	if canQuit {
		m.items = append(m.items, item{label: "Quit", act: func() { g.quit = true }})
	}
	g.menu = m
}

func (g *Game) newCampaign() {
	g.campaign = campaign.New(g.settings.Difficulty, g.settings.Cap)
	g.resume()
}

// resume goes to where the campaign was left.
func (g *Game) resume() {
	g.store.save("campaign", g.campaign)
	if g.campaign.Failed {
		g.askRetry()
	} else {
		g.brief()
	}
}

// The options.

const skirmishHelp = `A skirmish is a single game on any level. You choose the level, the difficulty and who takes part.

EXTERMINATION: destroy every bug and every egg.

SURVIVAL: bugs drop from the sky in waves. Each wave is larger than the last. See how far you get.

ARMY VS ARMY: there are no bugs. Up to four commanders lead their own armies, alone or in teams. Troops take four hits and commanders take six. A commander comes back every 10 seconds while the army has troops. Two squads per commander wait in reserve and arrive when the army is almost gone.

After 8 minutes, sudden death begins: nobody comes back and nothing new arrives. After 12 minutes, the largest army wins.

Bots collect supplies, lead their troops and open doors. As allies they fight the bugs with you.`

var difficultyNames = [...]string{"very easy", "easy", "normal", "hard", "very hard"}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func (g *Game) options(back func()) {
	s := &g.settings
	number := func(label string, v *int, step, low, high int) item {
		return item{label: label, value: func() string { return fmt.Sprint(*v) }, change: func(by int) {
			*v = clamp(*v+by*step, low, high)
			g.applySettings()
			g.sound.play("menu")
		}}
	}
	toggle := func(label string, v *bool) item {
		return item{label: label, value: func() string { return onOff(*v) }, change: func(int) {
			*v = !*v
			g.applySettings()
			g.sound.play("menu")
		}}
	}
	again := func() { g.options(back) }
	difficulty := number("Difficulty", &s.Difficulty, 1, campaign.MinDifficulty, campaign.MaxDifficulty)
	difficulty.value = func() string { return difficultyNames[s.Difficulty-1] }
	g.back = func() {
		g.store.save("settings", g.settings)
		g.sound.play("joint4")
		g.stopTest()
		back()
	}
	g.menu = menu{top: 130, left: 180, items: []item{
		difficulty,
		number("Army size (craze-o-meter)", &s.Cap, 5, campaign.MinCap, campaign.MaxCap),
		number("Sound volume", &s.Sound, 1, 0, maxVolume),
		number("Music volume", &s.Music, 1, 0, maxVolume),
		toggle("Aim with the mouse", &s.Mouse),
		toggle("Full screen", &s.Fullscreen),
		{label: "Name", value: func() string { return s.Name }, act: func() { g.askName(again) }},
		{label: "Server", value: func() string { return s.Server }, act: func() { g.askServer(again) }},
		{label: "Test the connection", value: func() string { return g.tested }, act: g.testServer},
		{label: "Back", act: func() { g.back() }},
	}}
	g.screen = optioned
}

func (g *Game) applySettings() {
	g.sound.setVolume(g.settings.Sound, g.settings.Music, g.settings.Muted)
	if ebiten.IsFullscreen() != g.settings.Fullscreen {
		ebiten.SetFullscreen(g.settings.Fullscreen)
	}
}

func (g *Game) drawOptions(dst *ebiten.Image) {
	g.heading(dst, "OPTIONS")
	g.drawMenu(dst, &g.menu)
	write(dst, "Difficulty and army size count from the next new campaign. A skirmish has its own.", g.text.small, ScreenWidth/2, 650,
		text.AlignCenter, grey)
	write(dst, "Up, Down: choose     Left, Right: change     Esc: back", g.text.small, ScreenWidth/2, 720,
		text.AlignCenter, grey)
}

// planet is the background of all screens with text. The original's is brighter, which hides the letters.
func (g *Game) planet(dst *ebiten.Image) {
	op := &ebiten.DrawImageOptions{}
	op.ColorScale.Scale(0.35, 0.35, 0.35, 1)
	dst.DrawImage(g.scene(scenePlanet), op)
}

func (g *Game) heading(dst *ebiten.Image, title string) {
	g.planet(dst)
	write(dst, title, g.text.large, ScreenWidth/2, 54, text.AlignCenter, green)
}

// The instructions are the original's own, one page for each picture.

const controls = `W A S D or arrow keys: move
V: fire. Hold it to keep firing.
B: give orders. Then W attack, A normal, S defend, D follow.
G: throw a grenade
M: aim with the mouse. The left button fires and the right button gives orders.
Enter: chat     Esc: pause     N: mute     F11: full screen

Troops near you obey an order until you give another one.

To open and close doors and to use computer terminals, walk up to them and press fire. You must touch a terminal, but a door opens from a distance.

Grenades fly over walls. You can carry 8.`

var helpPages = []struct {
	title, object string
	paragraph     int // of the original's instructions
}{
	{"THE GAME", "", 0}, {"STAYING ALIVE", "", 0}, {"CONTROLS", "Commander1", -1}, {"SKIRMISH", "", -2}, {"ONLINE", "", -3},
	{"TROOPS", "Troop", 2}, {"KRATTE GROUND BUG", "Krate Ground Bug", 3},
	{"EGG", "Egg", 4}, {"ADVANCED KRATTE", "Advanced Krate Bug", 5}, {"EVOLVER PLANT", "growplant", 6},
	{"CANNON", "cannon", 7}, {"AUTO GUN", "Auto Gun", 8}, {"PLASMA GUN", "Plasma Gun", 9}, {"FLAME GUN", "Flame Gun", 10},
	{"GRENADE", "1 Grenade", 11}, {"REINFORCEMENTS", "Ground Reinforcements", 12},
	{"AIR STRIKE AND INFILTRATION", "Airial Reinforcements", 13}, {"GROUND SUPPORT", "Ground Support", 14},
	{"BLITZ!", "BLITZ!", 16}, {"EXPLOSIVES", "Large explosive drum", 15}, {"COMPUTER TERMINAL", "computer area 2", 18},
}

func (g *Game) help() {
	g.screen, g.page = helped, 0
	g.sound.play("menu1")
}

func (g *Game) updateHelp() {
	by := 0
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		g.sound.play("joint4")
		g.title()
		return
	case repeating(ebiten.KeyArrowLeft), repeating(ebiten.KeyA),
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight):
		by = -1
	case repeating(ebiten.KeyArrowRight), repeating(ebiten.KeyD), confirmed():
		by = 1
	}
	if by != 0 {
		g.page = (g.page + by + len(helpPages)) % len(helpPages)
		g.sound.play("menu1")
	}
}

func (g *Game) helpText(page int) string {
	p := helpPages[page]
	switch p.paragraph {
	case -1:
		return controls
	case -2:
		return skirmishHelp
	case -3:
		return onlineHelp
	}
	s := g.assets.Objects["center text"].Text[p.paragraph]
	s, _, _ = strings.Cut(s, "\n\nCLICK HERE") // to hear a sound
	if p.paragraph == 0 {
		// The first text is too long for one page.
		first, second, _ := strings.Cut(s, "\n\nAs a Commander")
		if s = first; page > 0 {
			s = "As a Commander" + second
		}
	}
	return s
}

// helpPicture returns a page's picture, or nil.
func (g *Game) helpPicture(page int) *ebiten.Image {
	name := helpPages[page].object
	o := g.assets.Objects[name]
	if o == nil {
		return nil
	}
	if name == terminalInHelp {
		return g.terminalOnWall()
	}
	// Units differ in which animations they have.
	for _, name := range [...]string{"stopped", "walking", "crouch down"} {
		if a := o.Animations[name]; a != nil {
			// What comes before BackTo is only seen once. The evolver plant grows there.
			return g.picture(a[24].Images[a[24].BackTo])
		}
	}
	return nil
}

const terminalInHelp = "computer area 2"

// terminalOnWall returns a piece of a level with a computer terminal. The terminal's own picture is only the screen.
func (g *Game) terminalOnWall() *ebiten.Image {
	const name, w, h = "terminal", 104, 70
	if g.scenes[name] != nil {
		return g.scenes[name]
	}
	l, err := g.assets.Load(assets.FS, "levels/7-inside-1st-level.json")
	if err != nil {
		g.fail(err)
		return ebiten.NewImage(w, h)
	}
	dst := ebiten.NewImage(w, h)
	for _, o := range l.Objects {
		if o.Object == terminalInHelp {
			i := g.first(o.Object, "stopped")
			x, y := o.X-i.HotX+i.Rect.Dx()/2-w/2, o.Y-i.HotY+i.Rect.Dy()/2-h/2
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(-x), float64(-y))
			dst.DrawImage(ebiten.NewImageFromImage(paint(g.assets, l)), op)
			g.put(dst, i, float64(o.X-x), float64(o.Y-y), 1)
		}
	}
	g.scenes[name] = dst
	return dst
}

// helpTop returns where the text of a page begins.
func (g *Game) helpTop(page int) float64 {
	if i := g.helpPicture(page); i != nil {
		return helpPictureTop + float64(2*i.Bounds().Dy()) + 25
	}
	return helpPictureTop + 10
}

const helpPictureTop = 135

func (g *Game) drawHelp(dst *ebiten.Image) {
	g.heading(dst, helpPages[g.page].title)
	y := g.helpTop(g.page)
	if i := g.helpPicture(g.page); i != nil {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Scale(2, 2)
		op.GeoM.Translate(ScreenWidth/2-float64(i.Bounds().Dx()), helpPictureTop)
		dst.DrawImage(i, op)
	}
	g.paragraph(dst, g.helpText(g.page), g.text.body, 120, y, 784)
	write(dst, fmt.Sprintf("Page %d of %d     Left, Right: turn the page     Esc: back", g.page+1, len(helpPages)),
		g.text.small, ScreenWidth/2, 730, text.AlignCenter, grey)
}

// The briefings.

// briefing returns the text that the original shows before a mission.
func (g *Game) briefing(mission int) (string, error) {
	name := "screens/04-new.json"
	if mission > 1 {
		name = fmt.Sprintf("screens/%02d-briefing.json", 2*mission+2)
	}
	l, err := g.assets.Load(assets.FS, name)
	if err != nil {
		return "", err
	}
	for _, o := range l.Objects {
		if s := g.assets.Objects[o.Object].Text; len(s) > 0 && o.Y == 165 {
			return s[0], nil
		}
	}
	return "", fmt.Errorf("%s has no text", name)
}

func (g *Game) brief() {
	var err error
	if g.orders, err = g.briefing(g.campaign.Mission); err != nil {
		g.fail(err)
		return
	}
	if err = g.loadMission(g.campaign.Mission); err != nil {
		g.fail(err)
		return
	}
	g.sheet = g.newSheet()
	g.screen = briefed
	g.sound.playMusic("thewait-3", true)
}

// results writes the first lines of a mission's score.
func (g *Game) results(dst *ebiten.Image, x, y float64, s sim.Score, total, lines int) {
	for i, l := range []struct {
		label string
		value int
	}{{"CASUALTIES:", s.TroopsLost}, {"PLAYER CASUALTIES:", s.CommandersLost}, {"BUG KILLS:", s.Kills},
		{"MERITS THIS MISSION:", s.Merits()}, {"TOTAL MERITS:", total}}[:lines] {
		face := g.text.normal
		if i == 4 {
			face = g.text.menu
		}
		write(dst, l.label, face, x, y+float64(i*42), text.AlignStart, green)
		write(dst, fmt.Sprint(l.value), face, x+400, y+float64(i*42), text.AlignEnd, green)
	}
}

// After a lost mission.

func (g *Game) askRetry() {
	g.screen = failed
	g.sound.stopMusic()
	yes := func() {
		g.campaign.Retry()
		g.sound.play("joint3")
		g.resume()
	}
	no := func() {
		if err := g.store.Remove("campaign"); err != nil {
			g.fail(err)
			return
		}
		g.sound.play("joint4")
		g.title()
	}
	g.menu = menu{top: 420, items: []item{{label: "Yes", act: yes}, {label: "No", act: no}}}
	if !g.campaign.CanRetry() {
		g.menu.items = []item{{label: "Mission aborted", act: no}}
	}
}

func (g *Game) drawRetry(dst *ebiten.Image) {
	g.heading(dst, "MISSION FAILED")
	s := "THE MISSION WAS A FAILURE! THE UNIT WAS LOST. WE STILL HAVE A LOCK ON THEIR LAST POSITION.\n\n"
	s += fmt.Sprintf("LAST MISSION: %d\n\n", g.campaign.Mission)
	if g.campaign.CanRetry() {
		s += fmt.Sprintf("SEND MORE TROOPS FOR %d MERITS?", campaign.RetryCost)
	} else {
		s += fmt.Sprintf("NOT ENOUGH MERITS! MORE TROOPS COST %d.", campaign.RetryCost)
	}
	g.paragraph(dst, s, g.text.normal, 140, 165, 744)
	g.drawMenu(dst, &g.menu)
	write(dst, fmt.Sprintf("TOTAL MERITS: %d", g.campaign.Merits), g.text.menu, 120, 650, text.AlignStart, green)
}
