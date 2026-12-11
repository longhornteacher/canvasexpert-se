package workflow

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"canvasexpertse/internal/workspace"
)

func calendarReadFixture(t *testing.T) *Service {
	t.Helper()
	svc, _ := workflowFixture(t, nil)
	cal := workspace.SchoolCalendar{Schema: 1, Timezone: "America/Chicago", StartDate: "2026-08-01", EndDate: "2027-06-01",
		NonSchoolDates: []string{"2026-11-03"},
		GradingPeriods: []workspace.GradingPeriod{{Name: "Q2", StartDate: "2026-10-12", EndDate: "2026-12-18"}}}
	if err := workspace.WriteTeacherDocument(svc.Root, "context/school-calendar.md", cal, ""); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestSchoolCalendarShiftAcrossWeekendClosureAndDST(t *testing.T) {
	svc := calendarReadFixture(t)
	two, three, zero, minusOne, minusTwo := 2, 3, 0, -1, -2
	calc := func(id string, start string, days *int, ex ...string) CalendarCalc {
		return CalendarCalc{ID: id, Op: "shift_days", Start: start, Days: days, ExcludeDates: ex}
	}
	res, err := svc.SchoolCalendarRead(SchoolCalendarInput{Math: []CalendarCalc{
		calc("plus2", "2026-10-29T15:00:00-05:00", &two),   // Fri, Mon: wall clock kept across the DST change
		calc("plus3", "2026-10-29T15:00:00-05:00", &three), // Tuesday is closed
		calc("excl", "2026-10-29T15:00:00-05:00", &two, "2026-11-02"),
		calc("zeroSat", "2026-10-31T15:00:00-05:00", &zero), // Saturday moves to Monday
		calc("zeroWeekday", "2026-10-29T15:00:00-05:00", &zero),
		calc("minus1", "2026-11-02T15:00:00-06:00", &minusOne),
		calc("minus2", "2026-11-04T15:00:00-06:00", &minusTwo), // skips the closed Tuesday
	}}, time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"plus2": "2026-11-02T15:00:00-06:00", "plus3": "2026-11-04T15:00:00-06:00", "excl": "2026-11-04T15:00:00-06:00",
		"zeroSat": "2026-11-02T15:00:00-06:00", "zeroWeekday": "2026-10-29T15:00:00-05:00", "minus1": "2026-10-30T15:00:00-05:00",
		"minus2": "2026-10-30T15:00:00-05:00"}
	for _, m := range res.Math {
		id := m["id"].(string)
		if m["result"] != want[id] {
			t.Errorf("%s = %v, want %s (%v)", id, m["result"], want[id], m)
		}
	}
	if res.CurrentPeriod == nil || res.CurrentPeriod.Name != "Q2" || len(res.Closures.Dates) != 1 {
		t.Fatalf("calendar facts = %+v", res)
	}
}

func TestSchoolCalendarSchoolTimeAndDatesHonorExclusions(t *testing.T) {
	svc := calendarReadFixture(t)
	res, err := svc.SchoolCalendarRead(SchoolCalendarInput{Math: []CalendarCalc{
		{ID: "a", Op: "school_time", Start: "2026-10-30T15:00:00-05:00", End: "2026-11-02T09:00:00-06:00"},
		{ID: "b", Op: "school_time", Start: "2026-10-30T15:00:00-05:00", End: "2026-11-02T09:00:00-06:00", ExcludeDates: []string{"2026-11-02"}},
		{ID: "c", Op: "school_dates", Start: "2026-10-30", End: "2026-11-04", ExcludeDates: []string{"2026-11-02"}},
		{ID: "d", Op: "nope"},
	}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if res.Math[0]["seconds_late"] != int64(18*3600) || res.Math[1]["seconds_late"] != int64(9*3600) {
		t.Fatalf("school time with and without the excluded Monday = %v, %v", res.Math[0], res.Math[1])
	}
	dates := res.Math[2]["dates"].([]string)
	if len(dates) != 2 || dates[0] != "2026-10-30" || dates[1] != "2026-11-04" {
		t.Fatalf("c = %v", res.Math[2])
	}
	if _, ok := res.Math[3]["error"]; !ok {
		t.Fatalf("d = %v", res.Math[3])
	}
}

func TestSchoolCalendarStudentsRosterAndPrivacy(t *testing.T) {
	svc := calendarReadFixture(t)
	if err := workspace.WriteTeacherDocument(svc.Root, "context/courses.md", svc.Config, ""); err != nil {
		t.Fatal(err)
	}
	store, err := workspace.OpenStudents(svc.Root)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := store.Upsert(svc.Config.Instance, 9, "Private Name", "Priv", "", "")
	b, _ := store.Upsert(svc.Config.Instance, 10, "Other Private", "Oth", "", "")
	for i := range store.Rows {
		if store.Rows[i].Ref == a.Ref {
			store.Rows[i].ExtraTimeDays = 2
			store.Rows[i].QuizTime = "50%"
			store.Rows[i].ReducedChoices = true
		}
	}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	abs, _ := workspace.OpenAbsences(svc.Root)
	abs.Add(svc.Config.Instance, a.Ref, "2026-11-02")
	abs.Add(svc.Config.Instance, a.Ref, "2026-12-01")
	if err := abs.Save(); err != nil {
		t.Fatal(err)
	}

	// No roster saved: said so, not guessed.
	res, err := svc.SchoolCalendarRead(SchoolCalendarInput{Course: "TEST", Roster: true}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if res.Roster != "roster unavailable" || len(res.Students) != 0 {
		t.Fatalf("roster = %q %+v", res.Roster, res.Students)
	}

	if err := workspace.SaveRosters(svc.Root, []workspace.CourseRoster{{Instance: svc.Config.Instance, CourseID: 1, UpdatedAt: "2026-11-01T00:00:00Z",
		Members: map[string][]string{a.Ref: nil, b.Ref: nil}}}); err != nil {
		t.Fatal(err)
	}
	res, err = svc.SchoolCalendarRead(SchoolCalendarInput{Course: "TEST", Roster: true, From: "2026-11-01", Through: "2026-11-30"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if res.Roster != "saved" || res.RosterAsOf != "2026-11-01T00:00:00Z" || len(res.Students) != 2 {
		t.Fatalf("roster result = %+v", res)
	}
	for _, s := range res.Students {
		switch s.StudentRef {
		case a.Ref:
			if s.ExtraTimeDays == nil || *s.ExtraTimeDays != 2 || len(s.Absences) != 1 || s.Absences[0] != "2026-11-02" {
				t.Fatalf("saved student = %+v", s)
			}
		case b.Ref:
			if s.ExtraTimeDays != nil || s.ExtraTimePercent != nil || len(s.Absences) != 0 {
				t.Fatalf("student with no saved settings = %+v", s)
			}
		}
	}
	raw, _ := json.Marshal(res)
	for _, banned := range []string{"quiz", "Quiz", "50%", "reduced", "Private Name", "Other Private"} {
		if strings.Contains(string(raw), banned) {
			t.Fatalf("output leaks %q: %s", banned, raw)
		}
	}
}
