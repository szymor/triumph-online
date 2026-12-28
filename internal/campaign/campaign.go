// Package campaign keeps track of the nine missions, the merits and the retries.
package campaign

import "github.com/szymor/triumph-online/internal/sim"

const (
	Missions  = 9
	RetryCost = 100 // merits

	MinDifficulty, MaxDifficulty = 1, 5
	MinCap, MaxCap               = 10, 50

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
}

func New(difficulty, limit int) State {
	return State{Mission: 1, Difficulty: difficulty, Cap: limit}
}

// Valid reports whether a state that was read from a file makes sense.
func (s *State) Valid() bool {
	return s.Mission >= 1 && s.Mission <= Missions+1 && s.Difficulty >= MinDifficulty && s.Difficulty <= MaxDifficulty &&
		s.Cap >= MinCap && s.Cap <= MaxCap
}

// Win records a won mission and moves on to the next one.
func (s *State) Win(score sim.Score) {
	s.Last = score
	s.Merits += score.Merits()
	s.Mission++
	s.Failed = false
}

// Lose records a lost mission. Its score does not count.
func (s *State) Lose() { s.Failed = true }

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
