package client

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/level"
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

const scenePlanet = "22-continue"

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
		pen(dst, w.text, face, w.x, w.y, text.AlignStart, white)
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

// The title.

func (g *Game) title() {
	g.screen, g.fighting = titled, false
	g.sound.playMusic("ncar-mix", true)
	saved := g.store.campaign()
	m := menu{top: 322, left: titleLeft, width: 440}
	if saved != nil {
		label := fmt.Sprintf("Continue: mission %d", saved.Mission)
		if saved.Finished() {
			label = "Continue: the ending"
		}
		m.items = append(m.items, item{label: label, act: func() {
			g.campaign = *saved
			g.resume()
		}})
	}
	m.items = append(m.items, item{label: "New campaign", act: func() {
		if saved == nil {
			g.newCampaign()
			return
		}
		g.menu = menu{top: 322, left: titleLeft, width: 440, chosen: 1, items: []item{
			{label: "Give up the saved campaign", act: g.newCampaign}, {label: "Back", act: g.title}}}
	}},
		item{label: "Skirmish", act: g.setup},
		item{label: "Online", act: g.online},
		item{label: fmt.Sprintf("Players: %d", g.settings.Players), act: func() { g.choosePlayers(g.title) }},
		item{label: "Options", act: func() { g.options(g.title) }},
		item{label: "How to play", act: g.help},
		item{label: "About", act: g.about})
	if !inBrowser { // the browser closes the page
		m.items = append(m.items, item{label: "Quit", act: func() { g.quit = true }})
	}
	g.menu = m
}

const titleLeft = 64

// daylight leaves the colours of the title's picture as they are.
var daylight = &look{edge: color.RGBA{8, 6, 20, 255}, rise: true,
	motes:      [3]color.RGBA{{255, 240, 176, 255}, {255, 170, 60, 255}, {255, 110, 40, 255}},
	saturation: 1, light: 1, red: 1, blue: 1}

func (g *Game) drawTitle(dst *ebiten.Image) {
	t := seconds()
	// The picture has the shape of an old screen. The camera shows its upper part, where the faces are.
	g.camera(dst, g.image("ui/background.png"), daylight, 1, 1.36+0.02*math.Sin(t*0.2), 512, 300+14*math.Sin(t*0.13))
	g.ramp(dst, 0, 0, 760, ScreenHeight, faded(color.RGBA{4, 10, 24, 255}, 0.94))
	daylight.drift(dst, t, 0.8)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(titleLeft-20, 56)
	dst.DrawImage(g.image("ui/logo.png"), op)
	if g.screen == starting {
		fadeAt(dst, "Press any key", g.text.menu, titleLeft+18, 352, text.AlignStart, yellow, 0.65+0.35*math.Sin(t*4))
	} else {
		g.drawMenu(dst, &g.menu)
	}
	pen(dst, "Remake by Szymon Morawski, after Triumph! War 2099 by Anthony Lopes, 2001", g.text.small, ScreenWidth-24, ScreenHeight-32, text.AlignEnd, grey)
}

func (g *Game) newCampaign() {
	g.campaign = campaign.New(g.settings.Difficulty, g.settings.Cap)
	g.resume()
}

// resume goes to where the campaign was left.
func (g *Game) resume() {
	g.store.save("campaign", g.campaign)
	switch {
	case g.campaign.Failed:
		g.askRetry()
	case g.campaign.Finished():
		g.end()
	default:
		g.brief()
	}
}

// The options.

const skirmishHelp = `A skirmish is a single game on any level. You choose the level, the difficulty and who takes part. Several people can play at the same computer.

EXTERMINATION: destroy every bug and every egg.

SURVIVAL: bugs drop from the sky in waves. Each wave is larger than the last. See how far you get.

ARMY VS ARMY: there are no bugs. Up to four commanders lead their own armies, alone or in teams. Troops take four hits and commanders take six. A commander comes back 10 seconds after death while the army has troops. Two squads per commander wait in reserve and arrive when the army is almost gone.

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
	hinted := func(i item, hint string) item {
		i.hint = hint
		return i
	}
	g.back = func() {
		g.store.save("settings", g.settings)
		g.sound.play("joint4")
		g.stopTest()
		back()
	}
	g.menu = menu{top: pageTop, left: pageLeft, width: mainWidth, dense: true, items: []item{
		hinted(difficulty, "How dangerous the bugs are. It counts from the next new campaign. A skirmish has its own."),
		hinted(number("Army size (craze-o-meter)", &s.Cap, 5, campaign.MinCap, campaign.MaxCap),
			"How many units may fight at the same time. It counts from the next new campaign. A skirmish has its own."),
		number("Sound volume", &s.Sound, 1, 0, maxVolume),
		number("Music volume", &s.Music, 1, 0, maxVolume),
		{label: "Players and controls", value: func() string { return fmt.Sprint(len(g.playing())) },
			act: func() { g.choosePlayers(again) }, hint: "Who plays at this computer, and with which keys, mouse or gamepads."},
		hinted(toggle("Full screen", &s.Fullscreen), "F11 switches it at any time."),
		{label: "Name", value: func() string { return s.Name }, act: func() { g.askName(again) },
			hint: "Other players see it in online games."},
		{label: "Server", value: func() string { return s.Server }, act: func() { g.askServer(again) },
			hint: "The computer that holds the rooms for online games. Anyone can run one."},
		{label: "Test the connection", value: func() string { return g.tested }, act: g.testServer,
			hint: "Tells whether the server answers, and how fast."},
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
	g.frame(dst, "TRIUMPH ONLINE", "OPTIONS", orbit)
	g.drawMenu(dst, &g.menu)
	if m := &g.menu; m.chosen < len(m.items) {
		g.paragraph(dst, m.items[m.chosen].hint, g.text.body, sideLeft+20, pageTop+8, sideWidth-20)
	}
	g.foot(dst, "Up, Down: choose     Left, Right: change     Esc: back")
}

// Most of the instructions are the original's, with corrected language, in assets/help.txt.

const controlsHelp = `These are the first keys of player 1. "Players" in the title menu changes them, and adds up to three more players at the same computer, with keys of their own, a mouse or gamepads.

W A S D or arrow keys: move.
V: fire. Hold it to keep firing.
B: give orders. Then W attack, A normal, S defend, D follow. Next to a tank or a free cannon, B gets you in, and out again.
V and B together: throw a grenade.

On a gamepad, the left stick moves, the right stick aims, the right trigger fires, the left trigger gives orders, and both together throw a grenade.

M: mouse on or off. Enter: chat. Esc: pause. N: mute. F11: full screen.

Troops near you obey an order until you give another one. They step aside when you walk through them, but small bugs slow you down.

To open and close doors and to use computer terminals, walk up to them and press fire. You must touch a terminal, but a door opens from a distance.

Grenades fly over walls. You can carry up to 8.`

// These two replace the original's texts, because commanders could not use the machines there.

const cannonHelp = `This is a mounted one-man plasma cannon. Walk up to it and press the order button to man it yourself. Press the button again to get out. Inside, you can only aim and fire. If the cannon is destroyed, you die with it.

A troop can man it too. Use the follow order to escort the troop to the cannon. After several hits the troop may be lost, but the cannon remains ready for another user.`

const tankHelp = `This is a ground support icon. One tank will be added to your force.

Tanks fight by themselves, but you can also drive one. Walk up to it and press the order button to get in. Press the button again to get out. A tank is slower than you are, but it takes 10 hits, and you survive when it is destroyed.

You cannot give orders, throw grenades or use doors and computer terminals from inside. Troops keep the last order that you gave them, so those who follow you will follow your tank.

Indoors you get a ground bot instead. It is too small to drive.`

// helpPages have an object for the picture, and a text unless it is in the file.
var helpPages = []struct{ title, object, text string }{
	{"THE GAME", "", ""}, {"STAYING ALIVE", "", ""}, {"CONTROLS", "Commander1", controlsHelp}, {"SUPPLIES", "", suppliesHelp},
	{"SKIRMISH", "", skirmishHelp}, {"ONLINE", "", onlineHelp}, {"TROOPS", "Troop", ""}, {"KRATTE GROUND BUG", "Krate Ground Bug", ""}, {"EGG", "Egg", ""},
	{"ADVANCED KRATTE", "Advanced Krate Bug", ""}, {"EVOLVER PLANT", "growplant", ""}, {"CANNON", "cannon", cannonHelp},
	{"AUTO GUN", "Auto Gun", ""}, {"PLASMA GUN", "Plasma Gun", ""}, {"FLAME GUN", "Flame Gun", ""},
	{"GRENADE", "1 Grenade", ""}, {"REINFORCEMENTS", "Ground Reinforcements", ""},
	{"AIR STRIKE AND INFILTRATION", "Airial Reinforcements", ""}, {"GROUND SUPPORT", "Ground Support", tankHelp},
	{"BLITZ!", "BLITZ!", ""}, {"EXPLOSIVES", "Large explosive drum", ""}, {"COMPUTER TERMINAL", terminalInHelp, ""},
}

func (g *Game) help() {
	g.screen, g.page = helped, 0
	g.sound.play("menu1")
}

// The help has the list of its pages on the left, and the text next to it.
const (
	helpLeft    = 420
	helpWidth   = pageLeft + pageWidth - helpLeft
	helpPicture = 150 // the width of the column for the picture
	helpLine    = 23
)

func helpRect(page int) image.Rectangle {
	y := pageTop - 4 + page*helpLine
	return image.Rect(pageLeft, y, helpLeft-40, y+helpLine)
}

func (g *Game) updateHelp() {
	page := g.page
	switch {
	case escaped():
		g.sound.play("joint4")
		g.title()
		return
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft):
		x, y := ebiten.CursorPosition()
		page++
		for i := range helpPages {
			if image.Pt(x, y).In(helpRect(i)) {
				page = i
			}
		}
	case steered(moveLeft), steered(moveUp),
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight):
		page--
	case steered(moveRight), steered(moveDown), confirmed():
		page++
	}
	if page != g.page {
		g.page = (page + len(helpPages)) % len(helpPages)
		g.sound.play("menu1")
	}
}

func (g *Game) helpText(page int) string {
	p := helpPages[page]
	if p.text != "" {
		return p.text
	}
	_, after, _ := strings.Cut("\n"+assets.Help, "\n# "+p.title+"\n")
	s, _, _ := strings.Cut(after, "\n# ")
	return strings.TrimSpace(s)
}

// pictureOf returns an object's picture, or nil.
func (g *Game) pictureOf(name string) *ebiten.Image {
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

// terminalOnWall returns a square piece of a level with a computer terminal in the middle. The terminal is tiny, and its own
// picture is mostly empty.
func (g *Game) terminalOnWall() *ebiten.Image {
	const name, size = "terminal", 25 // fills the frame when each pixel becomes 6 pixels wide
	if g.scenes[name] != nil {
		return g.scenes[name]
	}
	dst := ebiten.NewImage(size, size)
	g.scenes[name] = dst
	l, err := g.assets.Load(assets.FS, "levels/7-inside-1st-level.json")
	if err != nil {
		g.fail(err)
		return dst
	}
	for _, o := range l.Objects {
		if o.Object == terminalInHelp {
			i := g.first(o.Object, "stopped")
			seen := g.visible(i)
			x := o.X - i.HotX + (seen.Min.X+seen.Max.X-size)/2
			y := o.Y - i.HotY + (seen.Min.Y+seen.Max.Y-size)/2
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(-x), float64(-y))
			dst.DrawImage(ebiten.NewImageFromImage(paint(g.assets, l)), op)
			g.put(dst, i, float64(o.X-x), float64(o.Y-y), 1)
		}
	}
	return dst
}

// visible returns the part of a picture that is not transparent.
func (g *Game) visible(i *level.Image) image.Rectangle {
	var seen image.Rectangle
	for y := range i.Rect.Dy() {
		for x := range i.Rect.Dx() {
			if _, _, _, a := g.assets.Pages[i.Page].At(i.Rect.Min.X+x, i.Rect.Min.Y+y).RGBA(); a > 0 {
				seen = seen.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return seen
}

// helpColumn returns the width of a page's text.
func (g *Game) helpColumn(page int) float64 {
	if g.pictureOf(helpPages[page].object) != nil {
		return helpWidth - helpPicture - 30
	}
	return helpWidth
}

// helpFace returns the letters of a page. Long texts have smaller ones.
func (g *Game) helpFace(page int) *text.GoTextFace {
	face := g.text.body
	if _, bottom := justified(g.helpText(page), face, helpLeft, pageTop, g.helpColumn(page)); bottom > pageBottom {
		face = g.text.small
	}
	return face
}

func (g *Game) drawHelp(dst *ebiten.Image) {
	g.frame(dst, "HOW TO PLAY", helpPages[g.page].title, orbit)
	for i, p := range helpPages {
		r, c := helpRect(i), orbit.label
		if i == g.page {
			c = white
			g.ramp(dst, float64(r.Min.X), float64(r.Min.Y), float64(r.Dx()), helpLine-2, faded(friend, 0.38))
			vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), 4, helpLine-2, yellow, false)
		}
		pen(dst, p.title, g.text.small, float64(r.Min.X+14), float64(r.Min.Y+1), text.AlignStart, c)
	}
	if name := helpPages[g.page].object; g.pictureOf(name) != nil {
		g.drawFramed(dst, g.pictureOf(name), name, helpLeft+helpWidth-helpPicture, pageTop)
	}
	g.paragraph(dst, g.helpText(g.page), g.helpFace(g.page), helpLeft, pageTop, g.helpColumn(g.page))
	g.foot(dst, fmt.Sprintf("Page %d of %d     Up, Down: turn the page     Esc: back", g.page+1, len(helpPages)))
}

// drawFramed draws an object's picture in a square frame.
func (g *Game) drawFramed(dst, i *ebiten.Image, object string, left, top float64) {
	w, h := float64(i.Bounds().Dx()), float64(i.Bounds().Dy())
	// Pixels stay sharp when they grow by a whole number.
	size := max(1, math.Floor(min(4, (helpPicture-6)/w, 130/h)))
	if object == terminalInHelp {
		size = helpPicture / w // the wall fills the frame
	}
	vector.FillRect(dst, float32(left), float32(top), helpPicture, helpPicture, faded(color.RGBA{190, 170, 110, 255}, 0.28), false)
	corners(dst, left, top, helpPicture, helpPicture, 5, orbit.bottom)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(size, size)
	op.GeoM.Translate(left+math.Round((helpPicture-w*size)/2), top+math.Round((helpPicture-h*size)/2))
	dst.DrawImage(i, op)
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
	g.sheet, g.turned = g.newSheet(), 0
	g.screen, g.fighting = briefed, false
	g.sound.playMusic("thewait-3", true)
}

// scored lists the numbers of a mission.
func scored(s sim.Score) []number {
	return []number{{"Bug kills", s.Kills}, {"Troops lost", s.TroopsLost}, {"Commanders lost", s.CommandersLost},
		{"Merits", s.Merits()}}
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
	g.menu = menu{top: 400, left: pageLeft, width: mainWidth, items: []item{{label: "Yes", act: yes}, {label: "No", act: no}}}
	if !g.campaign.CanRetry() {
		g.menu.items = []item{{label: "Mission aborted", act: no}}
	}
}

func (g *Game) drawRetry(dst *ebiten.Image) {
	g.frame(dst, fmt.Sprintf("MISSION %d OF %d", g.campaign.Mission, campaign.Missions), "MISSION FAILED", ruins)
	s := "The unit was lost. We still have a lock on their last position.\n\n"
	if g.campaign.CanRetry() {
		s += fmt.Sprintf("Send more troops for %d merits?", campaign.RetryCost)
	} else {
		s += fmt.Sprintf("There are not enough merits. More troops cost %d.", campaign.RetryCost)
	}
	g.paragraph(dst, s, g.text.normal, pageLeft, pageTop+10, mainWidth)
	g.drawMenu(dst, &g.menu)
	y := g.drawPreview(dst, g.campaign.Mission, sideLeft+96, pageTop, 400)
	g.table(dst, []number{{"Total merits", g.campaign.Merits}}, sideLeft+96, y+6, 400)
	g.foot(dst, "Up, Down: choose     Enter: go")
}

// ruins and triumph are the looks of pages after a defeat and a victory.
var (
	ruins   = aftermath(defeated, 0.12)
	triumph = aftermath(victorious, 0.8)
)

func aftermath(result *look, saturation float64) *look {
	l := *result
	l.saturation, l.light, l.edge = saturation, 0.36, result.edge
	if result == victorious {
		l.hue = -60 * math.Pi / 180
	}
	return &l
}
