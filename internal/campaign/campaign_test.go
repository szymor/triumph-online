package campaign

import (
	"encoding/json"
	"testing"

	"github.com/szymor/triumph-online/internal/sim"
)

func TestCampaign(t *testing.T) {
	s := New(3, 50)
	if !s.Valid() {
		t.Fatal("a new campaign is not valid")
	}
	s.Lose(0)
	if s.Retry() {
		t.Fatal("a retry without merits")
	}
	s = New(3, 50)
	s.Win(sim.Score{Kills: 40, TroopsLost: 5, CommandersLost: 1}, 0)
	if s.Mission != 2 || s.Merits != 154 {
		t.Fatalf("mission %d with %d merits, want 2 with 154", s.Mission, s.Merits)
	}
	if s.Retry() {
		t.Fatal("a retry of a mission that was not lost")
	}
	s.Lose(0)
	if !s.Retry() || s.Merits != 54 || s.Mission != 2 || s.Failed {
		t.Fatalf("after a retry: %+v", s)
	}
	s.Lose(0)
	if s.Retry() {
		t.Fatal("a second retry with 54 merits")
	}
	for !s.Finished() {
		s.Win(sim.Score{}, 0)
	}
	if s.Mission != Missions+1 || !s.Valid() {
		t.Errorf("finished: %+v", s)
	}
	if s.Mission++; s.Valid() {
		t.Errorf("mission %d is valid", s.Mission)
	}
}

func TestSupplies(t *testing.T) {
	s := New(3, 50)
	if s.CanShop() || s.Buy(sim.GrenadePack, false) {
		t.Error("something can be bought without merits")
	}
	s.Merits = 180
	for range 5 {
		s.Buy(sim.ReserveSquad, false)
	}
	if s.Supplies[sim.ReserveSquad] != 3 || s.Merits != 30 {
		t.Fatalf("after buying squads: %+v", s)
	}
	if s.Buy(sim.ExtraTank, false) || !s.Buy(sim.GrenadePack, false) || !s.Buy(sim.GrenadePack, true) || s.Buy(sim.GrenadePack, true) || s.Merits != 30 {
		t.Fatalf("after changing my mind: %+v", s)
	}
	if s.Buy(100, false) || s.Buy(100, true) {
		t.Error("an unknown supply was sold")
	}

	// Only reserve squads that have not come go on to the next mission.
	s.Buy(sim.GrenadePack, false)
	s.Win(sim.Score{Kills: 30}, 2)
	if s.Supplies != (sim.Supplies{sim.ReserveSquad: 2}) || s.Merits != 130 || !s.Valid() {
		t.Fatalf("after a won mission: %+v", s)
	}
	s.Buy(sim.StartingGun, false)
	s.Merits = 130
	s.Lose(1)
	if s.Supplies != (sim.Supplies{sim.ReserveSquad: 1}) {
		t.Fatalf("after a lost mission: %+v", s)
	}
	// The next try has to be paid first.
	if s.Buy(sim.ExtraSquad, false) || !s.Buy(sim.GrenadePack, false) || !s.Retry() || s.Merits != 10 {
		t.Errorf("after a retry: %+v", s)
	}
	if s.Supplies[sim.ReserveSquad] = 4; s.Valid() {
		t.Error("too many squads are valid")
	}
}

// TestOldCampaign reads a campaign that was saved before there were supplies.
func TestOldCampaign(t *testing.T) {
	var s State
	err := json.Unmarshal([]byte(`{"Mission":4,"Merits":300,"Difficulty":3,"Cap":50,"Failed":false,"Last":{"TroopsLost":1,"CommandersLost":0,"Kills":9}}`), &s)
	if err != nil || !s.Valid() || s.Mission != 4 || s.Merits != 300 || s.Supplies != (sim.Supplies{}) {
		t.Errorf("%+v, %v", s, err)
	}
	s.Supplies[sim.ExtraSquad] = 2
	b, _ := json.Marshal(s)
	var again State
	if err := json.Unmarshal(b, &again); err != nil || again != s {
		t.Errorf("%s became %+v, %v", b, again, err)
	}
}
