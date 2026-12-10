package domain

import "testing"

func TestEnteredGradeRaisesOnlyHonestAttemptsBelowFloor(t *testing.T) {
	half := MustDecimal("50")
	third := MustDecimal("33.333")
	for _, tc := range []struct {
		assessment, points string
		floor              *Decimal
		honest             bool
		want               string
	}{
		{"40", "100", &half, true, "50"},
		{"40", "100", &half, false, "40"},
		{"60", "100", &half, true, "60"},
		{"50", "100", &half, true, "50"},
		{"0", "7", &half, true, "3.5"},
		{"0", "10", &third, true, "3.33"},
		{"40", "100", nil, true, "40"},
	} {
		got := EnteredGrade(MustDecimal(tc.assessment), MustDecimal(tc.points), tc.floor, tc.honest)
		if got.String() != tc.want {
			t.Errorf("EnteredGrade(%s/%s, honest=%v) = %s, want %s", tc.assessment, tc.points, tc.honest, got, tc.want)
		}
	}
}

func TestValidateConfigRejectsOutOfRangeEffortFloor(t *testing.T) {
	for _, raw := range []string{"0", "-5", "100.5"} {
		f := MustDecimal(raw)
		c := CourseConfig{Schema: 1, Instance: "https://canvas.example.edu", Courses: []Course{{Nickname: "ELA", ID: 1, EffortFloor: &f}}}
		if ValidateConfig(c) == nil {
			t.Errorf("floor %s accepted", raw)
		}
	}
	f := MustDecimal("100")
	if e := ValidateConfig(CourseConfig{Schema: 1, Instance: "https://canvas.example.edu", Courses: []Course{{Nickname: "ELA", ID: 1, EffortFloor: &f}}}); e != nil {
		t.Fatal(e)
	}
}

func TestQuizFloorRaisesOnlyByTheShortfall(t *testing.T) {
	d := MustDecimal
	// 35 total (30 earned + 5 existing adjustment), minimum 50 of 100: add 15, keep the 5.
	if min, adj := QuizFloor(d("100"), d("35"), d("5"), d("50")); min.String() != "50" || adj.String() != "20" {
		t.Fatalf("min %s adj %s", min, adj)
	}
	// Recomputed from a total that already holds the raise: nothing more.
	if _, adj := QuizFloor(d("100"), d("50"), d("20"), d("50")); adj.String() != "20" {
		t.Fatalf("retry changed the adjustment: %s", adj)
	}
	// Above the floor: no reduction.
	if _, adj := QuizFloor(d("100"), d("70"), d("0"), d("50")); adj.String() != "0" {
		t.Fatalf("adj %s", adj)
	}
}

func TestGradeMinimumsPickTheMarkedPercent(t *testing.T) {
	floor, blank := MustDecimal("50"), MustDecimal("20")
	m := GradeMinimums{Floor: &floor, Blank: &blank}
	for _, tc := range []struct {
		honest, blank bool
		want          string
	}{
		{true, false, "50"},
		{false, true, "20"},
		{false, false, "10"},
	} {
		if got := m.Entered(MustDecimal("10"), MustDecimal("100"), tc.honest, tc.blank); got.String() != tc.want {
			t.Errorf("honest=%v blank=%v entered %s, want %s", tc.honest, tc.blank, got, tc.want)
		}
	}
	if got := MinimumPoints(MustDecimal("7"), MustDecimal("20")); got.String() != "1.4" {
		t.Errorf("20%% of 7 is %s", got)
	}
}

func TestMinimumGradeConfigLimits(t *testing.T) {
	config := func(floor, minimum string) CourseConfig {
		c := Course{Nickname: "TEST", ID: 1, Current: true}
		if floor != "" {
			f := MustDecimal(floor)
			c.EffortFloor = &f
		}
		if minimum != "" {
			m := MustDecimal(minimum)
			c.MinimumGrade = &m
		}
		return CourseConfig{Schema: 1, Instance: "https://example.instructure.com", Courses: []Course{c}}
	}
	for _, tc := range []struct {
		floor, minimum string
		ok             bool
	}{
		{"", "20", true},
		{"", "0", true},
		{"50", "20", true},
		{"20", "20", true},
		{"10", "20", false},
		{"", "101", false},
		{"", "-1", false},
	} {
		if e := ValidateConfig(config(tc.floor, tc.minimum)); (e == nil) != tc.ok {
			t.Errorf("floor %q minimum %q: %v, want ok=%v", tc.floor, tc.minimum, e, tc.ok)
		}
	}
}
