package workflow

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"canvasexpertse/internal/workspace"
)

// SchoolCalendarInput is the school_calendar reader's request. Nothing here
// calls Canvas.
type SchoolCalendarInput struct {
	Course   string         `json:"course,omitempty"`   // configured nickname; needed only for roster
	Students []string       `json:"students,omitempty"` // refs or aliases
	Roster   bool           `json:"roster,omitempty"`   // every student the saved roster lists for the course
	From     string         `json:"from,omitempty"`     // YYYY-MM-DD; limits the absences listed
	Through  string         `json:"through,omitempty"`  // YYYY-MM-DD; limits the absences listed
	Math     []CalendarCalc `json:"math,omitempty"`
}

// CalendarCalc is one calculation the Engine does exactly: school_time,
// school_dates or shift_days.
type CalendarCalc struct {
	ID           string   `json:"id"`
	Op           string   `json:"op"`
	Start        string   `json:"start,omitempty"`
	End          string   `json:"end,omitempty"`
	Days         *int     `json:"days,omitempty"`
	ExcludeDates []string `json:"exclude_dates,omitempty"`
}

type SchoolCalendarResult struct {
	Timezone      string            `json:"timezone"`
	StartDate     string            `json:"start_date"`
	EndDate       string            `json:"end_date"`
	GradingPeriod []CalendarPeriod  `json:"grading_periods"`
	CurrentPeriod *CalendarPeriod   `json:"current_period"`
	Closures      CalendarClosures  `json:"closures"`
	Roster        string            `json:"roster,omitempty"`
	RosterAsOf    string            `json:"roster_as_of,omitempty"`
	Students      []CalendarStudent `json:"students,omitempty"`
	Math          []map[string]any  `json:"math,omitempty"`
	Notes         []string          `json:"notes,omitempty"`
}

type CalendarPeriod struct {
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

type CalendarClosures struct {
	Dates  []string        `json:"dates"`
	Ranges []CalendarRange `json:"ranges"`
}

type CalendarRange struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

// CalendarStudent carries only the saved deadline allowances and absences.
// Quiz accommodations and names never appear.
type CalendarStudent struct {
	StudentRef       string   `json:"student_ref"`
	Alias            string   `json:"alias"`
	Absences         []string `json:"absences"`
	ExtraTimeDays    *int     `json:"extra_time_days"`
	ExtraTimePercent *int     `json:"extra_time_percent"`
}

// SchoolCalendarRead answers the school_calendar reader from local files.
func (s *Service) SchoolCalendarRead(in SchoolCalendarInput, now time.Time) (SchoolCalendarResult, error) {
	cal, err := workspace.ReadSchoolCalendar(s.Root)
	if err != nil {
		return SchoolCalendarResult{}, err
	}
	if err := cal.Validate(); err != nil {
		return SchoolCalendarResult{}, err
	}
	out := SchoolCalendarResult{Timezone: cal.Timezone, StartDate: cal.StartDate, EndDate: cal.EndDate,
		GradingPeriod: []CalendarPeriod{}, Closures: CalendarClosures{Dates: append([]string{}, cal.NonSchoolDates...), Ranges: []CalendarRange{}}}
	for _, p := range cal.GradingPeriods {
		out.GradingPeriod = append(out.GradingPeriod, CalendarPeriod{Name: p.Name, StartDate: p.StartDate, EndDate: p.EndDate})
	}
	for _, r := range cal.NonSchoolRanges {
		out.Closures.Ranges = append(out.Closures.Ranges, CalendarRange{StartDate: r.StartDate, EndDate: r.EndDate})
	}
	if p, err := cal.CurrentPeriod(now); err == nil {
		out.CurrentPeriod = &CalendarPeriod{Name: p.Name, StartDate: p.StartDate, EndDate: p.EndDate}
	}
	for _, d := range []string{in.From, in.Through} {
		if d != "" {
			if _, err := time.Parse("2006-01-02", d); err != nil {
				return out, fmt.Errorf("from and through must be YYYY-MM-DD dates")
			}
		}
	}

	refs := append([]string(nil), in.Students...)
	if in.Roster {
		roster, note := s.rosterRefs(in.Course)
		if note != "" {
			out.Roster = note
			out.Notes = append(out.Notes, note)
		} else {
			out.Roster = "saved"
			out.RosterAsOf = roster.UpdatedAt
			for ref := range roster.Members {
				refs = append(refs, ref)
			}
			sort.Strings(refs[len(in.Students):])
		}
	}
	if len(refs) > 0 {
		students, err := workspace.OpenStudents(s.Root)
		if err != nil {
			return out, err
		}
		absences, err := workspace.OpenAbsences(s.Root)
		if err != nil {
			return out, err
		}
		seen := map[string]bool{}
		for _, want := range refs {
			var st *workspace.Student
			for i := range students.Rows {
				r := students.Rows[i]
				if r.Instance == s.Config.Instance && (strings.EqualFold(r.Ref, want) || strings.EqualFold(r.Alias, want)) {
					st = &students.Rows[i]
					break
				}
			}
			if st == nil {
				out.Notes = append(out.Notes, fmt.Sprintf("student %q is not a saved student", want))
				continue
			}
			if seen[st.Ref] {
				continue
			}
			seen[st.Ref] = true
			cs := CalendarStudent{StudentRef: st.Ref, Alias: st.Alias, Absences: []string{}}
			for _, d := range absences.Dates(s.Config.Instance, st.Ref) {
				if (in.From == "" || d >= in.From) && (in.Through == "" || d <= in.Through) {
					cs.Absences = append(cs.Absences, d)
				}
			}
			if st.ExtraTimeDays > 0 {
				v := st.ExtraTimeDays
				cs.ExtraTimeDays = &v
			}
			if st.ExtraTimePercent > 0 {
				v := st.ExtraTimePercent
				cs.ExtraTimePercent = &v
			}
			out.Students = append(out.Students, cs)
		}
	}

	for _, calc := range in.Math {
		out.Math = append(out.Math, runCalendarCalc(cal, calc))
	}
	return out, nil
}

// rosterRefs finds the saved roster for a configured course. It returns a
// note instead of a roster when none is available.
func (s *Service) rosterRefs(nickname string) (workspace.CourseRoster, string) {
	if nickname == "" {
		return workspace.CourseRoster{}, "roster unavailable: name the course"
	}
	course, err := s.Course(nickname)
	if err != nil {
		return workspace.CourseRoster{}, "roster unavailable: " + err.Error()
	}
	rosters, err := workspace.ReadRosters(s.Root)
	if err != nil {
		return workspace.CourseRoster{}, "roster unavailable"
	}
	for _, r := range rosters {
		if r.CourseID == course.ID && (r.Instance == "" || r.Instance == s.Config.Instance) {
			return r, ""
		}
	}
	return workspace.CourseRoster{}, "roster unavailable"
}

func runCalendarCalc(cal workspace.SchoolCalendar, c CalendarCalc) map[string]any {
	fail := func(err error) map[string]any { return map[string]any{"id": c.ID, "error": err.Error()} }
	for _, d := range c.ExcludeDates {
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return fail(fmt.Errorf("exclude_dates must be YYYY-MM-DD dates"))
		}
	}
	cal = cal.WithAbsences(c.ExcludeDates)
	loc, err := time.LoadLocation(cal.Timezone)
	if err != nil {
		return fail(err)
	}
	instant := func(v string) (time.Time, error) {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return time.Time{}, fmt.Errorf("%q must be an RFC 3339 time", v)
		}
		return t, nil
	}
	day := func(v string) (string, error) {
		if _, err := time.Parse("2006-01-02", v); err == nil {
			return v, nil
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return "", fmt.Errorf("%q must be a date or an RFC 3339 time", v)
		}
		return t.In(loc).Format("2006-01-02"), nil
	}
	switch c.Op {
	case "school_time":
		start, err1 := instant(c.Start)
		end, err2 := instant(c.End)
		if err1 != nil || err2 != nil {
			return fail(fmt.Errorf("school_time needs start and end as RFC 3339 times"))
		}
		r, err := cal.CountSchoolTime(start, end)
		if err != nil {
			return fail(err)
		}
		return map[string]any{"id": c.ID, "status": r.Status, "seconds_late": r.SecondsLate, "skipped_dates": r.SkippedDates}
	case "school_dates":
		from, err1 := day(c.Start)
		to, err2 := day(c.End)
		if err1 != nil || err2 != nil {
			return fail(fmt.Errorf("school_dates needs start and end as dates"))
		}
		dates := cal.SchoolDaysBetween(from, to)
		if dates == nil {
			dates = []string{}
		}
		return map[string]any{"id": c.ID, "dates": dates, "count": len(dates)}
	case "shift_days":
		start, err := instant(c.Start)
		if err != nil || c.Days == nil {
			return fail(fmt.Errorf("shift_days needs start as an RFC 3339 time and days"))
		}
		t, err := cal.ShiftSchoolDays(start, *c.Days)
		if err != nil {
			return fail(err)
		}
		return map[string]any{"id": c.ID, "result": t.In(loc).Format(time.RFC3339)}
	}
	return fail(fmt.Errorf("op must be school_time, school_dates or shift_days"))
}
