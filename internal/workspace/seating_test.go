package workspace

import "testing"

func TestSeatingChartsFollowTeacherAuthorityAndStayConsistent(t *testing.T) {
	root, syncRoot := makeRulesInstall(t), t.TempDir()
	store, err := OpenSeating(root)
	if err != nil || store.Version != "" {
		t.Fatal(store.Version, err)
	}
	room := SeatingRoom{ID: "r1", Name: "Room 214", Items: []SeatingItem{{ID: "t1", Type: "quad", X: 60, Y: 120}, {ID: "t2", Type: "pair", X: 300, Y: 120}, {ID: "t3", Type: "desk", X: 800, Y: 560}}}
	if err := ValidateRoom(room); err != nil {
		t.Fatal(err)
	}
	students := map[string]bool{"a/1": true, "a/2": true, "a/3": true}
	chart := SeatingClass{Room: "r1", Seats: map[string]string{"t1:0": "a/1", "t2:1": "a/2"}, Locked: []string{"a/1"},
		Rules: []SeatingRule{{Type: "apart", A: "a/1", B: "a/2", Why: "talk"}, {Type: "front", A: "a/3"}}}
	if err := ValidateClass(chart, room, students); err != nil {
		t.Fatal(err)
	}
	store.PutRoom(room)
	key := SeatingClassKey("https://A/", 11)
	if key != "https://a/11" {
		t.Fatalf("class key %q", key)
	}
	store.Classes[key] = chart
	store.Classes["a/12"] = SeatingClass{Room: "r1", Seats: map[string]string{"t2:0": "a/9"}}
	if err := store.Save(); err != nil || store.Version == "" {
		t.Fatal(err)
	}
	if got := len(store.UsedBy("r1")); got != 2 {
		t.Fatalf("UsedBy = %d", got)
	}

	// Removing furniture drops seats on it for every class using the room.
	room.Items = room.Items[:1]
	store.PutRoom(room)
	if _, ok := store.Classes[key].Seats["t2:1"]; ok {
		t.Fatal("seat on removed pair kept")
	}
	if len(store.Classes["a/12"].Seats) != 0 || store.Classes[key].Seats["t1:0"] != "a/1" {
		t.Fatal("pruning touched the wrong seats", store.Classes)
	}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}

	// The charts move to UserSync with the other private tables.
	if _, err := SetRulesLocation(root, syncRoot, nil, ""); err != nil {
		t.Fatal(err)
	}
	other := makeRulesInstall(t)
	if err := writeRulesBinding(other, syncRoot); err != nil {
		t.Fatal(err)
	}
	again, err := OpenSeating(other)
	if err != nil || len(again.Rooms) != 1 || again.Classes[key].Rules[0].Why != "talk" {
		t.Fatalf("UserSync copy: %+v %v", again, err)
	}
}

func TestSeatingValidationRejectsBadCharts(t *testing.T) {
	room := SeatingRoom{ID: "r1", Name: "Room", Items: []SeatingItem{{ID: "t1", Type: "pair", X: 0, Y: 0}, {ID: "t2", Type: "tri", X: 300, Y: 0}}}
	students := map[string]bool{"a/1": true, "a/2": true}
	for name, bad := range map[string]SeatingRoom{
		"no name":     {ID: "r1", Items: room.Items},
		"bad type":    {ID: "r1", Name: "R", Items: []SeatingItem{{ID: "t1", Type: "sofa"}}},
		"outside":     {ID: "r1", Name: "R", Items: []SeatingItem{{ID: "t1", Type: "pair", X: 5000}}},
		"repeated id": {ID: "r1", Name: "R", Items: []SeatingItem{{ID: "t1", Type: "pair"}, {ID: "t1", Type: "single"}}},
		"bad room id": {ID: "Room 1", Name: "R"},
	} {
		if ValidateRoom(bad) == nil {
			t.Errorf("room %s accepted", name)
		}
	}
	if err := ValidateClass(SeatingClass{Room: "r1", Seats: map[string]string{"t2:2": "a/1"}}, room, students); err != nil {
		t.Fatalf("seat at a table of 3 refused: %v", err)
	}
	for name, bad := range map[string]SeatingClass{
		"seat past table": {Room: "r1", Seats: map[string]string{"t1:2": "a/1"}},
		"past table of 3": {Room: "r1", Seats: map[string]string{"t2:3": "a/1"}},
		"unknown table":   {Room: "r1", Seats: map[string]string{"t9:0": "a/1"}},
		"stranger":        {Room: "r1", Seats: map[string]string{"t1:0": "x/9"}},
		"two seats":       {Room: "r1", Seats: map[string]string{"t1:0": "a/1", "t1:1": "a/1"}},
		"rule stranger":   {Room: "r1", Rules: []SeatingRule{{Type: "apart", A: "a/1", B: "x/9"}}},
		"rule self":       {Room: "r1", Rules: []SeatingRule{{Type: "together", A: "a/1", B: "a/1"}}},
		"unknown rule":    {Room: "r1", Rules: []SeatingRule{{Type: "behind", A: "a/1"}}},
		"other room":      {Room: "r2"},
	} {
		if ValidateClass(bad, room, students) == nil {
			t.Errorf("chart %s accepted", name)
		}
	}
}

func TestSeatingVersionIgnoresOtherClasses(t *testing.T) {
	s := &SeatingStore{Schema: 1, Classes: map[string]SeatingClass{}}
	s.PutRoom(SeatingRoom{ID: "r1", Name: "Room 214"})
	s.Classes["a/1"] = SeatingClass{Room: "r1", Seats: map[string]string{}}
	before := s.VersionFor("a/2")
	s.Classes["a/1"] = SeatingClass{Room: "r1", Seats: map[string]string{"t1:0": "x"}}
	if s.VersionFor("a/2") != before {
		t.Fatal("another class's save changed this class's version")
	}
	s.PutRoom(SeatingRoom{ID: "r1", Name: "Renamed"})
	if s.VersionFor("a/2") == before {
		t.Fatal("a room change did not change the version")
	}
}
