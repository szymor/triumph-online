// Package campaign keeps track of the nine missions, the merits and the retries.
package campaign

import "github.com/szymor/triumph-online/internal/sim"

const (
	Missions  = 9
	RetryCost = 100 // merits

	MinDifficulty, MaxDifficulty = 1, 5
	MinCap, MaxCap               = 10, 50
	DefaultCap                   = 25 // as in the options of the original

	// RealEnding is the lowest difficulty that shows the full ending.
	RealEnding = 3
)

// State is one campaign. It is saved between missions.
type State struct {
	Mission    int // 1 to Missions, or one more when the campaign is finished
	Merits     int
	Difficulty int
	Cap        int
	Failed     bool      // the last mission was lost, and the player has not decided what to do next
	Last       sim.Score // of the mission before this one
	Supplies   sim.Supplies
}

func New(difficulty, limit int) State {
	return State{Mission: 1, Difficulty: difficulty, Cap: limit}
}

// Valid reports whether a state that was read from a file makes sense.
func (s *State) Valid() bool {
	return s.Mission >= 1 && s.Mission <= Missions+1 && s.Difficulty >= MinDifficulty && s.Difficulty <= MaxDifficulty &&
		s.Cap >= MinCap && s.Cap <= MaxCap && valid(s.Supplies)
}

// Win records a won mission and moves on to the next one. The reserve squads that are left go along.
func (s *State) Win(score sim.Score, reserves int) {
	s.use(reserves)
	s.Last = score
	s.Merits += score.Merits()
	s.Mission++
	s.Failed = false
}

// Lose records a lost mission. Its score does not count, and the supplies are gone.
func (s *State) Lose(reserves int) {
	s.use(reserves)
	s.Failed = true
}

func (s *State) use(reserves int) {
	s.Supplies = sim.Supplies{}
	s.Supplies[sim.ReserveSquad] = uint8(min(max(reserves, 0), Offers[sim.ReserveSquad].Most))
}

func (s *State) CanRetry() bool { return s.Merits >= RetryCost }

// Retry pays for another try at the lost mission.
func (s *State) Retry() bool {
	if !s.Failed || !s.CanRetry() {
		return false
	}
	s.Merits -= RetryCost
	s.Failed = false
	return true
}

func (s *State) Finished() bool { return s.Mission > Missions }

// Offer says what a supply costs and how many of it a team can have.
type Offer struct{ Price, Most int }

// Offers are the same in every mission.
var Offers = map[sim.Supply]Offer{
	sim.GrenadePack:  {20, 2},
	sim.ExtraSquad:   {40, 2},
	sim.StartingSuit: {40, 1},
	sim.StartingGun:  {80, 1},
	sim.ExtraTank:    {60, 1},
	sim.ReserveSquad: {50, 3},
}

func valid(v sim.Supplies) bool {
	for k, n := range v {
		if int(n) > Offers[sim.Supply(k)].Most {
			return false
		}
	}
	return true
}

// spare returns the merits that supplies can be bought with. After a loss, the next try has to be paid first.
func (s *State) spare() int {
	if s.Failed {
		return s.Merits - RetryCost
	}
	return s.Merits
}

// Buy adds a supply for the next mission, or gives one back for its full price. It reports whether that worked.
func (s *State) Buy(k sim.Supply, back bool) bool {
	o, ok := Offers[k]
	switch {
	case !ok:
		return false
	case back && s.Supplies[k] > 0:
		s.Supplies[k]--
		s.Merits += o.Price
		return true
	case !back && int(s.Supplies[k]) < o.Most && s.spare() >= o.Price:
		s.Supplies[k]++
		s.Merits -= o.Price
		return true
	}
	return false
}

// CanShop reports whether there is anything to buy or to give back.
func (s *State) CanShop() bool {
	if s.Supplies != (sim.Supplies{}) {
		return true
	}
	for _, o := range Offers {
		if s.spare() >= o.Price {
			return true
		}
	}
	return false
}
