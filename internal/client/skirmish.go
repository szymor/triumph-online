package client

import (
	"fmt"
	"image"
	"image/color"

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
	Team       int                     // the player's, against other armies
	Rivals     [sim.MaxPlayers - 1]int // the teams of the other commanders. 0 is nobody, 1 is the first team
}

func defaultSkirmish() skirmish {
	return skirmish{Mode: sim.Extermination, Level: 1, Difficulty: 3, Cap: 50, Rivals: [...]int{2, 0, 0}}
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
	}
}

// nextLevel goes on to a level that suits the mode.
func (s *skirmish) nextLevel(by int) {
	for {
		s.Level = (s.Level-1+by+campaign.Missions)%campaign.Missions + 1
		if s.Mode != sim.Versus || sim.Bases(s.Level) > 0 {
			return
		}
	}
}

// config returns the rules for this game. The player always comes first and bots play the others.
func (s *skirmish) config() sim.Config {
	c := sim.Config{Mode: s.Mode, Players: 1, Difficulty: s.Difficulty, Cap: s.Cap}
	if s.Mode != sim.Versus {
		c.Players += s.Allies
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
	g.screen = arranged
	g.sound.playMusic("ncar-mix", true)
	g.arrange(0)
}

// arrange builds the menu of the setup screen. It depends on the mode.
func (g *Game) arrange(chosen int) {
	s := &g.skirmish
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
	}
	if s.Mode == sim.Versus {
		items = append(items, round("Your team", &s.Team, sim.MaxPlayers, func(v int) string { return teams[v].name }))
		for i := range s.Rivals {
			items = append(items, round(fmt.Sprintf("Commander %d", i+2), &s.Rivals[i], sim.MaxPlayers+1,
				func(v int) string {
					if v == 0 {
						return "nobody"
					}
					return teams[v-1].name + " bot"
				}))
		}
	} else {
		items = append(items, number("Allied bots", &s.Allies, 1, 0, sim.MaxPlayers-1, plain))
	}
	items = append(items, item{label: "Start", act: g.fight}, item{label: "Back", act: func() { g.back() }})
	g.back = func() {
		g.store.save("skirmish", g.skirmish)
		g.sound.play("joint4")
		g.title()
	}
	g.menu = menu{top: 165, left: 220, items: items, chosen: chosen}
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
	g.heading(dst, "SKIRMISH")
	write(dst, modeGoals[s.Mode], g.text.body, ScreenWidth/2, 130, text.AlignCenter, white)
	g.drawMenu(dst, &g.menu)

	const scale = 0.17
	bottom := float64(g.menu.rect(len(g.menu.items) - 1).Max.Y)
	y := max(bottom+6, 540)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(220, y)
	op.Filter = ebiten.FilterLinear
	dst.DrawImage(g.background, op)
	note, c := "", color.Color(white)
	switch {
	case !s.ready():
		note, c = "Choose a commander for another team first.", yellow
	case s.Mode == sim.Versus:
		note = "Difficulty is how well bots shoot."
	case s.Mode == sim.Survival && g.records[s.record()] > 0:
		note = fmt.Sprintf("Your record here: wave %d", g.records[s.record()])
	}
	write(dst, note, g.text.small, 220+scale*ScreenWidth+20, y+20, text.AlignStart, c)
	write(dst, "Up, Down: choose     Left, Right: change     Esc: back", g.text.small, ScreenWidth/2, 742,
		text.AlignCenter, grey)
}

// report shows how a skirmish went.
func (g *Game) report() {
	f := g.game.Frame()
	if s := &g.skirmish; s.Mode == sim.Survival {
		if g.best = g.records[s.record()]; f.Wave > g.best {
			g.records[s.record()] = f.Wave
			g.store.save("records", g.records)
		}
	}
	g.screen = reported
	g.sound.playMusic("thewait-3", true)
	g.menu = menu{top: 580, items: []item{
		{label: "Play again", act: g.fight}, {label: "Change the setup", act: g.setup}, {label: "Title", act: g.title}}}
}

func (g *Game) drawReport(dst *ebiten.Image) {
	f := g.game.Frame()
	title := "DEFEAT"
	switch {
	case f.Mode == sim.Survival:
		title = fmt.Sprintf("WAVE %d", f.Wave)
	case f.Mode == sim.Versus && f.Winner < 0:
		title = "DRAW"
	case f.Result(g.game.Slot()) == sim.Won:
		title = "VICTORY"
	}
	g.heading(dst, title)
	s := f.Tick / sim.TicksPerSecond
	line := fmt.Sprintf("%s, %s, %d:%02d", modeNames[f.Mode], g.level.Name, s/60, s%60)
	write(dst, line, g.text.normal, ScreenWidth/2, 130, text.AlignCenter, white)
	switch f.Mode {
	case sim.Versus:
		row := func(y float64, c color.Color, cells ...any) {
			for i, v := range cells {
				align := text.AlignEnd
				if i == 0 {
					align = text.AlignStart
				}
				write(dst, fmt.Sprint(v), g.text.normal, [...]float64{190, 460, 640, 850}[i], y, align, c)
			}
		}
		row(210, grey, "Team", "Kills", "Troops lost", "Commanders lost")
		y := 260.0
		for t, team := range teams {
			if !g.plays(t) {
				continue
			}
			name := team.name
			if int8(t) == f.Winner {
				name += " (winner)"
			}
			row(y, team.colour, name, f.Teams[t].Kills, f.Teams[t].TroopsLost, f.Teams[t].CommandersLost)
			y += 44
		}
	default:
		g.results(dst, 312, 220, f.Score, 0, 4)
		if g.net != nil {
			break // records are for games on this computer
		}
		if f.Mode == sim.Survival && f.Wave > g.best {
			write(dst, "A new record!", g.text.menu, ScreenWidth/2, 420, text.AlignCenter, yellow)
		} else if f.Mode == sim.Survival {
			write(dst, fmt.Sprintf("Your record: wave %d", g.best), g.text.normal, ScreenWidth/2, 420, text.AlignCenter, grey)
		}
	}
	g.drawMenu(dst, &g.menu)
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

// drawModeStatus adds what the original's display has no place for.
func (g *Game) drawModeStatus(dst *ebiten.Image) {
	f := g.game.Frame()
	switch f.Mode {
	case sim.Survival:
		s := "Get ready"
		if f.Wave > 0 {
			s = fmt.Sprintf("Wave %d", f.Wave)
		}
		write(dst, s, g.text.normal, ScreenWidth/2, 36, text.AlignCenter, yellow)
	case sim.Versus:
		n := 0
		for t := range teams {
			if g.plays(t) {
				n++
			}
		}
		x := ScreenWidth/2 - float64(n-1)*65
		for t, team := range teams {
			if !g.plays(t) {
				continue
			}
			s := fmt.Sprintf("%s %d", team.name, f.Teams[t].Troops)
			if r := f.Teams[t].Reserves; r > 0 {
				s += fmt.Sprintf(" +%d", r)
			}
			write(dst, s, g.text.body, x, 36, text.AlignCenter, team.colour)
			x += 130
		}
		if f.Phase == sim.Playing && !f.Team(g.game.Slot()).Alive {
			write(dst, "Your army is gone. The others fight on. Esc: leave", g.text.normal, ScreenWidth/2, 70,
				text.AlignCenter, white)
		} else if f.Phase == sim.Playing && f.SuddenDeath {
			write(dst, "Sudden death: nobody comes back", g.text.normal, ScreenWidth/2, 70, text.AlignCenter, yellow)
		}
	}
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
