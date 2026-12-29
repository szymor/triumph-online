package sim

// mission holds how one level differs from the others. The numbers come from the level's own script.
type mission struct {
	earliestWin int // seconds
	itemRolls   int // the item creator rolls below this. More means fewer items
	growplants  bool
	itemsRoam   bool // the item creator passes through walls
	home        [2]int

	doorHealth    map[uint8]int16 // a missing door cannot be broken
	locked        []uint8         // doors that need a terminal
	unlocker      uint8           // the terminal that opens them
	keepOut       [2]int          // where the item creator goes instead of the locked base
	unlockedItems [2]int          // where it goes once the base is open
	goals         []uint8         // terminals that must be used to win

	indoors  bool // troops and ground bots are beamed in, instead of trucks and tanks
	zipline  bool // instead of aircraft
	noTanks  bool // ground support does nothing
	fires    bool // burnt-out drums leave a fire
	jumpers  int  // the most jumping bugs at one time
	crushing bool // bugs that stop inside a wall die
	firm     bool // nothing destroys breakable walls

	alarm                 int // seconds
	siege                 int // when bugs start to arrive, in seconds
	siegeKrates           int
	siegeAdvanced         int
	removeAdvanced        bool // at low difficulties
	aircraftGapX, gapY    int  // between the two aircraft of a BLITZ!
	crystal               bool
	spareTroops           int // room under the cap that is needed before troops are beamed in
	startsWithTransports  bool
	grenadesBounceAtEdges bool
}

func missionFor(number int) mission {
	m := mission{earliestWin: 35, itemRolls: 150, home: [2]int{640, 480}, aircraftGapX: 150, grenadesBounceAtEdges: true}
	weak := func(numbers ...uint8) map[uint8]int16 {
		h := map[uint8]int16{}
		for _, n := range numbers {
			h[n] = 5
		}
		return h
	}
	switch number {
	case 2:
		m.growplants, m.aircraftGapX, m.gapY = true, 0, 150
	case 3:
		m.growplants = true
		m.locked, m.unlocker, m.goals = []uint8{2}, 1, []uint8{2}
		m.unlockedItems = [2]int{705, 243}
	case 4:
		m.locked, m.unlocker = []uint8{2, 4, 5}, 1
		m.fires, m.removeAdvanced, m.firm = true, true, true
		m.keepOut, m.unlockedItems = [2]int{675, 272}, [2]int{705, 243}
	case 5:
		m.earliestWin, m.alarm, m.siege, m.siegeKrates = 30, 22, 25, 200
		m.doorHealth = map[uint8]int16{2: 15, 4: 15, 5: 15}
		m.fires = true
	case 6:
		m.earliestWin = 0
		m.locked, m.unlocker = []uint8{8}, 2
		m.doorHealth = weak(1, 2)
		m.itemsRoam, m.zipline, m.noTanks, m.fires = true, true, true, true
	case 7:
		m.earliestWin = 0
		m.goals = []uint8{2, 3, 4, 5, 6, 7, 8, 9}
		m.doorHealth = weak(1, 2, 3, 5, 6, 7, 8, 9, 10)
		m.itemsRoam, m.zipline, m.indoors, m.fires, m.jumpers = true, true, true, true, 10
	case 8:
		m.earliestWin, m.home = 0, [2]int{484, 234}
		m.goals = []uint8{6}
		m.doorHealth = weak(1, 2, 3)
		m.zipline, m.indoors, m.fires, m.jumpers, m.crushing = true, true, true, 10, true
	case 9:
		m.earliestWin, m.alarm, m.siege = 0, 25, 30
		m.siegeKrates, m.siegeAdvanced, m.crystal = 150, 50, true
		m.goals = []uint8{6, 7}
		m.doorHealth = weak(2, 3, 5, 6, 7, 10, 11, 12, 13, 14, 15)
		m.itemsRoam, m.zipline, m.indoors, m.jumpers = true, true, true, 4
		m.spareTroops, m.removeAdvanced = 4, true
	default:
		m.itemRolls, m.growplants, m.startsWithTransports = 100, true, true
		m.aircraftGapX, m.gapY, m.grenadesBounceAtEdges = 0, 150, false
	}
	return m
}
