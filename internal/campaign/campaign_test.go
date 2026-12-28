package campaign

import (
	"testing"

	"github.com/szymor/triumph-online/internal/sim"
)

func TestCampaign(t *testing.T) {
	s := New(3, 50)
	if !s.Valid() {
		t.Fatal("a new campaign is not valid")
	}
	s.Lose()
	if s.Retry() {
		t.Fatal("a retry without merits")
	}
	s = New(3, 50)
	s.Win(sim.Score{Kills: 40, TroopsLost: 5, CommandersLost: 1})
	if s.Mission != 2 || s.Merits != 154 {
		t.Fatalf("mission %d with %d merits, want 2 with 154", s.Mission, s.Merits)
	}
	if s.Retry() {
		t.Fatal("a retry of a mission that was not lost")
	}
	s.Lose()
	if !s.Retry() || s.Merits != 54 || s.Mission != 2 || s.Failed {
		t.Fatalf("after a retry: %+v", s)
	}
	s.Lose()
	if s.Retry() {
		t.Fatal("a second retry with 54 merits")
	}
	for !s.Finished() {
		s.Win(sim.Score{})
	}
	if s.Mission != Missions+1 || !s.Valid() {
		t.Errorf("finished: %+v", s)
	}
	if s.Mission++; s.Valid() {
		t.Errorf("mission %d is valid", s.Mission)
	}
}
