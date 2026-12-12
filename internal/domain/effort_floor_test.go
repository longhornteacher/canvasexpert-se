package domain

import "testing"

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
