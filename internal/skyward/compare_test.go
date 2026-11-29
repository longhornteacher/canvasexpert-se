package skyward

import "testing"

func TestCompareOnlyComparableValues(t *testing.T) {
	base := Observation{Key: "c", Status: "graded", Value: "80.00", Possible: "100", Scale: "points", Period: "term-1"}
	other := Observation{Key: "s", Status: "graded", Value: "80", Possible: "100.0", Scale: "points", Period: "term-1"}
	pair := []Pair{{StudentRef: "s-synthetic", AssignmentRef: "a-synthetic", CanvasKey: "c", SkywardKey: "s"}}
	tests := []struct {
		name   string
		mutate func(*Observation)
		want   string
	}{
		{"equal decimals", func(*Observation) {}, "match"},
		{"different", func(o *Observation) { o.Value = "81" }, "different"},
		{"blank not zero", func(o *Observation) { o.Value = "" }, "unavailable"},
		{"excused", func(o *Observation) { o.Status = "excused" }, "unavailable"},
		{"different maximum", func(o *Observation) { o.Possible = "50" }, "unavailable"},
		{"different period", func(o *Observation) { o.Period = "term-2" }, "unavailable"},
		{"unknown scale", func(o *Observation) { o.Scale = "" }, "unavailable"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := other
			tc.mutate(&s)
			rows, err := Compare([]Observation{base}, []Observation{s}, pair)
			if err != nil || len(rows) != 1 || rows[0].Status != tc.want {
				t.Fatalf("rows=%+v err=%v", rows, err)
			}
			if rows[0].Canvas.Key != "" || rows[0].Skyward.Key != "" {
				t.Fatal("private source keys leaked into result")
			}
		})
	}
}

func TestCompareRejectsAmbiguousMappingsAndDuplicateObservations(t *testing.T) {
	c := []Observation{{Key: "c1"}, {Key: "c2"}}
	s := []Observation{{Key: "s1"}, {Key: "s2"}}
	p := Pair{StudentRef: "student", AssignmentRef: "assignment", CanvasKey: "c1", SkywardKey: "s1"}
	for _, pairs := range [][]Pair{
		{p, {StudentRef: "other", AssignmentRef: "assignment", CanvasKey: "c1", SkywardKey: "s2"}},
		{p, {StudentRef: "other", AssignmentRef: "assignment", CanvasKey: "c2", SkywardKey: "s1"}},
		{p, {StudentRef: "student", AssignmentRef: "assignment", CanvasKey: "c2", SkywardKey: "s2"}},
	} {
		if _, err := Compare(c, s, pairs); err == nil {
			t.Fatal("ambiguous mapping accepted")
		}
	}
	if _, err := Compare([]Observation{{Key: "c"}, {Key: "c"}}, s, nil); err == nil {
		t.Fatal("duplicate observation accepted")
	}
}

func TestCompareMissingMappedObservationIsUnavailable(t *testing.T) {
	rows, err := Compare(nil, nil, []Pair{{StudentRef: "student", AssignmentRef: "assignment", CanvasKey: "c", SkywardKey: "s"}})
	if err != nil || len(rows) != 1 || rows[0].Status != "unavailable" {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
}

func TestZeroIsAnActualComparableGrade(t *testing.T) {
	c := Observation{Key: "c", Status: "graded", Value: "0", Possible: "100", Scale: "points", Period: "term"}
	s := Observation{Key: "s", Status: "graded", Value: "0.0", Possible: "100", Scale: "points", Period: "term"}
	rows, err := Compare([]Observation{c}, []Observation{s}, []Pair{{StudentRef: "student", AssignmentRef: "assignment", CanvasKey: "c", SkywardKey: "s"}})
	if err != nil || len(rows) != 1 || rows[0].Status != "match" {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
}
