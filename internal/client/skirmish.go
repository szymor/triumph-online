package client

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/sim"
)

// skirmish is what the player chose in the setup screen.
type skirmish struct {
	Mode       sim.Mode
	Level      int
	Difficulty int
	Cap        int
	Allies     int                     // bots that help against the bugs
	Team       int                     // the first player's, against other armies
	Rivals     [sim.MaxPlayers - 1]int // the teams of the other commanders. 0 is nobody, 1 is the first team
	people     int                     // at this computer, or 0 for one. The settings keep it
}

func defaultSkirmish() skirmish {
	return skirmish{Mode: sim.Extermination, Level: 1, Difficulty: 3, Cap: campaign.DefaultCap, Rivals: [...]int{2, 0, 0}}
}

// check repairs a choice that was read from a file or that does not go together.
func (s *skirmish) check() {
	if s.Mode < sim.Extermination || s.Mode > sim.Versus {
		s.Mode = sim.Extermination
	}
	s.Level = clamp(s.Level, 1, campaign.Missions)
	if s.Mode == sim.Versus && sim.Bases(s.Level) == 0 {
		s.nextLevel(1)
	}
	s.Difficulty = clamp(s.Difficulty, campaign.MinDifficulty, campaign.MaxDifficulty)
	s.Cap = clamp(s.Cap, campaign.MinCap, campaign.MaxCap)
	s.Allies = clamp(s.Allies, 0, sim.MaxPlayers-1)
	s.Team = clamp(s.Team, 0, sim.MaxPlayers-1)
	for i := range s.Rivals {
		s.Rivals[i] = clamp(s.Rivals[i], 0, sim.MaxPlayers)
		if s.Rivals[i] == 0 && s.human(i) {
			s.Rivals[i] = i + 2 // a team of their own
		}
	}
}

// human reports whether one of the other commanders is a person at this computer.
func (s *skirmish) human(rival int) bool { return rival+1 < s.people }

// nextLevel goes on to a level that suits the mode.
func (s *skirmish) nextLevel(by int) {
	for {
		s.Level = (s.Level-1+by+campaign.Missions)%campaign.Missions + 1
		if s.Mode != sim.Versus || sim.Bases(s.Level) > 0 {
			return
		}
	}
}

// config returns the rules for this game. The people always come first and bots play the others.
func (s *skirmish) config() sim.Config {
	c := sim.Config{Mode: s.Mode, Players: 1, Difficulty: s.Difficulty, Cap: s.Cap}
	if s.Mode != sim.Versus {
		people := max(1, s.people)
		c.Players = people + min(s.Allies, sim.MaxPlayers-people)
		return c
	}
	c.Teams[0] = s.Team
	for _, r := range s.Rivals {
		if r > 0 {
			c.Teams[c.Players] = r - 1
			c.Players++
		}
	}
	return c
}

// ready reports whether there is somebody to fight.
func (s *skirmish) ready() bool {
	if s.Mode != sim.Versus {
		return true
	}
	for _, r := range s.Rivals {
		if r > 0 && r-1 != s.Team {
			return true
		}
	}
	return false
}

const skirmishModes = 3 // all but the campaign

var modeNames = map[sim.Mode]string{sim.Campaign: "Campaign", sim.Extermination: "Extermination", sim.Survival: "Survival",
	sim.Versus: "Army vs Army"}

var modeGoals = map[sim.Mode]string{
	sim.Extermination: "Destroy every bug and every egg.",
	sim.Survival:      "Hold out against waves of bugs that keep growing.",
	sim.Versus:        "Destroy the other armies. Every commander has two squads in reserve.",
}

var teams = [sim.MaxPlayers]struct {
	name   string
	colour color.RGBA
}{
	{"Blue", color.RGBA{90, 150, 255, 255}}, {"Red", color.RGBA{255, 80, 70, 255}},
	{"Green", color.RGBA{70, 220, 90, 255}}, {"Purple", color.RGBA{215, 100, 255, 255}},
}

func (g *Game) setup() {
	g.screen, g.fighting = arranged, false
	g.sound.playMusic("ncar-mix", true)
	g.arrange(0)
}

// arrange builds the menu of the setup screen. It depends on the mode.
func (g *Game) arrange(chosen int) {
	s := &g.skirmish
	s.people = g.settings.Players
	s.check()
	if g.level == nil || g.level.Number != s.Level {
		if err := g.loadMission(s.Level); err != nil {
			g.fail(err)
			return
		}
	}
	number := func(label string, v *int, step, low, high int, show func(int) string) item {
		return item{label: label, value: func() string { return show(*v) }, change: func(by int) {
			*v = clamp(*v+by*step, low, high)
			g.sound.play("menu")
		}}
	}
	// A choice of teams goes round, so that a click can reach everything.
	round := func(label string, v *int, n int, show func(int) string) item {
		return item{label: label, value: func() string { return show(*v) }, change: func(by int) {
			*v = (*v + by + n) % n
			g.sound.play("menu")
		}}
	}
	plain := func(v int) string { return fmt.Sprint(v) }
	items := []item{
		{label: "Mode", value: func() string { return modeNames[s.Mode] }, change: func(by int) {
			s.Mode = sim.Extermination + sim.Mode((int(s.Mode-sim.Extermination)+by+skirmishModes)%skirmishModes)
			g.sound.play("menu")
			g.arrange(0)
		}},
		{label: "Level", value: func() string { return g.level.Name }, change: func(by int) {
			s.nextLevel(by)
			g.sound.play("menu")
			g.arrange(1)
		}},
		number("Difficulty", &s.Difficulty, 1, campaign.MinDifficulty, campaign.MaxDifficulty,
			func(v int) string { return difficultyNames[v-1] }),
		number("Army size", &s.Cap, 5, campaign.MinCap, campaign.MaxCap, plain),
		{label: "Players at this computer", value: func() string { return plain(s.people) }, change: func(by int) {
			g.sound.play("menu")
			g.setPlayers(s.people + by)
			g.arrange(4)
		}},
	}
	if s.Mode == sim.Versus {
		own := "Your team"
		if s.people > 1 {
			own = "Player 1"
		}
		items = append(items, round(own, &s.Team, sim.MaxPlayers, func(v int) string { return teams[v].name }))
		for i := range s.Rivals {
			if s.human(i) {
				items = append(items, item{label: fmt.Sprintf("Player %d", i+2), value: func() string { return teams[s.Rivals[i]-1].name },
					change: func(by int) {
						s.Rivals[i] = (s.Rivals[i]-1+by+sim.MaxPlayers)%sim.MaxPlayers + 1
						g.sound.play("menu")
					}})
				continue
			}
			items = append(items, round(fmt.Sprintf("Commander %d", i+2), &s.Rivals[i], sim.MaxPlayers+1,
				func(v int) string {
					if v == 0 {
						return "nobody"
					}
					return teams[v-1].name + " bot"
				}))
		}
	} else if most := sim.MaxPlayers - s.people; most > 0 {
		s.Allies = min(s.Allies, most)
		items = append(items, number("Allied bots", &s.Allies, 1, 0, most, plain))
	}
	items = append(items, item{label: "Start", act: g.fight}, item{label: "Back", act: func() { g.back() }})
	g.back = func() {
		g.store.save("skirmish", g.skirmish)
		g.sound.play("joint4")
		g.title()
	}
	g.menu = menu{top: pageTop, left: pageLeft, width: mainWidth, dense: true, items: items, chosen: chosen}
}

func (g *Game) fight() {
	if !g.skirmish.ready() {
		g.sound.play("joint4")
		return
	}
	g.store.save("skirmish", g.skirmish)
	g.sound.play("joint3")
	g.start(g.skirmish.config())
}

// record is the key under which the best wave of Survival is kept.
func (s *skirmish) record() string { return fmt.Sprintf("%d-%d", s.Level, s.Difficulty) }

func (g *Game) drawSetup(dst *ebiten.Image) {
	s := &g.skirmish
	g.frame(dst, strings.ToUpper(modeNames[s.Mode]), "SKIRMISH", orbit)
	g.drawMenu(dst, &g.menu)

	y := g.drawPreview(dst, s.Level, sideLeft, pageTop+5, sideWidth)
	pen(dst, g.level.Name, g.text.normal, sideLeft, y, text.AlignStart, orbit.label)
	y = g.paragraph(dst, modeGoals[s.Mode], g.text.body, sideLeft, y+32, sideWidth)
	note, c := "", white
	switch {
	case !s.ready():
		note, c = "Choose a commander for another team first.", yellow
	case s.Mode == sim.Versus:
		note = "Difficulty is how well bots shoot."
	case s.Mode == sim.Survival && g.records[s.record()] > 0:
		note, c = fmt.Sprintf("Your record here: wave %d", g.records[s.record()]), yellow
	}
	pen(dst, note, g.text.body, sideLeft, y+2, text.AlignStart, c)
	g.foot(dst, "Up, Down: choose     Left, Right: change     Esc: back")
}

// report shows how a skirmish went.
func (g *Game) report() {
	g.screen = reported
	g.sound.playMusic("thewait-3", true)
	g.menu = menu{top: reportMenu, left: pageLeft, width: mainWidth, items: []item{
		{label: "Play again", act: g.fight}, {label: "Change the setup", act: g.setup}, {label: "Title", act: g.title}}}
}

const reportMenu = 500

func (g *Game) drawReport(dst *ebiten.Image) {
	f := g.game.Frame()
	title, l := "DEFEAT", ruins
	switch {
	case f.Mode == sim.Survival:
		title, l = fmt.Sprintf("WAVE %d", f.Wave), orbit
	case f.Mode == sim.Versus && f.Winner < 0:
		title, l = "DRAW", orbit
	case g.rivals():
		title, l = strings.ToUpper(teams[f.Winner].name)+" WINS", orbit
	case g.won():
		title, l = "VICTORY", triumph
	}
	g.frame(dst, strings.ToUpper(modeNames[f.Mode]), title, l)
	y := float64(pageTop)
	if f.Mode == sim.Versus {
		row := func(face *text.GoTextFace, c color.RGBA, cells ...string) {
			for i, v := range cells {
				align := text.AlignEnd
				if i == 0 {
					align = text.AlignStart
				}
				pen(dst, v, face, [...]float64{pageLeft, 350, 510, pageLeft + mainWidth}[i], y, align, c)
			}
		}
		row(g.text.body, orbit.label, "TEAM", "KILLS", "TROOPS LOST", "COMMANDERS LOST")
		y += 34
		for t, team := range teams {
			if !g.plays(t) {
				continue
			}
			name := team.name
			if int8(t) == f.Winner {
				name += " (winner)"
				g.ramp(dst, pageLeft-8, y-5, mainWidth, 38, faded(team.colour, 0.3))
			}
			n := f.Teams[t]
			row(g.text.normal, team.colour, name, sprint(n.Kills), sprint(n.TroopsLost), sprint(n.CommandersLost))
			y += 42
		}
	} else {
		y = g.table(dst, scored(f.Score), pageLeft, y, mainWidth)
		switch {
		case f.Mode != sim.Survival || g.net != nil: // records are for games on this computer
		case f.Wave > g.best:
			pen(dst, "A new record!", g.text.menu, pageLeft, y+14, text.AlignStart, yellow)
		default:
			pen(dst, fmt.Sprintf("Your record: wave %d", g.best), g.text.normal, pageLeft, y+14, text.AlignStart, grey)
		}
	}
	g.drawMenu(dst, &g.menu)

	y = g.drawPreview(dst, g.level.Number, sideLeft, pageTop+5, sideWidth)
	s := f.Tick / sim.TicksPerSecond
	pen(dst, g.level.Name, g.text.normal, sideLeft, y, text.AlignStart, orbit.label)
	pen(dst, fmt.Sprintf("%d:%02d", s/60, s%60), g.text.normal, sideLeft+sideWidth, y, text.AlignEnd, white)
	g.foot(dst, "Up, Down: choose     Enter: go")
}

// won reports whether somebody at this computer has won.
func (g *Game) won() bool {
	f := g.game.Frame()
	for n := range g.game.Here() {
		if f.Result(g.game.Slot()+n) == sim.Won {
			return true
		}
	}
	return false
}

// rivals reports whether people at this computer fight each other.
func (g *Game) rivals() bool {
	f := g.game.Frame()
	for n := range g.game.Here() {
		if f.Mode == sim.Versus && f.Players[g.game.Slot()+n].Team != f.Players[g.game.Slot()].Team {
			return true
		}
	}
	return false
}

// plays reports whether a team takes part.
func (g *Game) plays(team int) bool {
	for _, p := range g.game.Frame().Players {
		if int(p.Team) == team {
			return true
		}
	}
	return false
}

type uniform struct {
	image *level.Image
	team  int8
}

// dressed returns a picture with its green parts in the colour of a team.
func (g *Game) dressed(i *level.Image, team int8) *ebiten.Image {
	key := uniform{i, team}
	if p := g.uniforms[key]; p != nil {
		return p
	}
	page := g.assets.Pages[i.Page]
	out := image.NewNRGBA(image.Rect(0, 0, i.Rect.Dx(), i.Rect.Dy()))
	for y := range i.Rect.Dy() {
		for x := range i.Rect.Dx() {
			c := color.NRGBAModel.Convert(page.At(i.Rect.Min.X+x, i.Rect.Min.Y+y)).(color.NRGBA)
			out.SetNRGBA(x, y, dye(c, teams[team].colour))
		}
	}
	p := ebiten.NewImageFromImage(out)
	g.uniforms[key] = p
	return p
}

// dye gives a green pixel another colour and leaves the others alone.
func dye(c color.NRGBA, to color.RGBA) color.NRGBA {
	if c.A == 0 || int(c.G) < int(c.R)+15 || c.G < c.B {
		return c
	}
	// The uniform is dark. Some extra light makes the teams easy to tell apart.
	part := func(v uint8) uint8 { return uint8(min(255, int(c.G)*int(v)*17/10/255)) }
	return color.NRGBA{part(to.R), part(to.G), part(to.B), c.A}
}

// putSprite draws a sprite, if wanted in its team's colour.
func (g *Game) putSprite(dst *ebiten.Image, s *sim.Sprite, x, y float64, team bool) {
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(x-float64(s.Image.HotX), y-float64(s.Image.HotY))
	op.ColorScale.ScaleAlpha(float32(s.Opacity))
	p := g.picture(s.Image)
	switch s.Kind {
	case sim.Commander, sim.Troop, sim.DropTroop, sim.ZiplineDrop, sim.DeadGunner:
		if team {
			p = g.dressed(s.Image, s.Team)
		}
	case sim.Tank, sim.GroundBot, sim.AirSupport, sim.Cannon:
		if !team {
			break
		}
		c := teams[s.Team].colour
		light := func(v uint8) float32 { return 0.35 + 0.75*float32(v)/255 }
		op.ColorScale.Scale(light(c.R), light(c.G), light(c.B), 1)
	}
	appear(dst, p, op, s.Effect, s.Shown)
}
