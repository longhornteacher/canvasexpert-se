package workflow

import (
	"strings"
	"time"
)

// EffectiveDates is what Canvas shows one student for an assignment's dates.
// A nil time is "no date". Source and Override say which override supplied the
// due date: "student", "section", "group", or "base" when none did.
type EffectiveDates struct {
	UnlockAt, DueAt, LockAt *time.Time
	Source                  string
	// UnlockSource and LockSource name the override kind that supplied those
	// dates ("base" when none did).
	UnlockSource, LockSource string
	Override                 *AssignmentOverrideLive
	Malformed                bool
}

// effectiveDatesFor applies Canvas's rule that a student gets the most lenient
// date among every override that covers them (their own ad hoc override, their
// sections' and their group's), field by field: the latest due date, the
// earliest unlock date and the latest lock date. A covering override that sets
// a field to null (no date) is the most lenient. A field no covering override
// sets comes from the assignment's base. Base dates stand alone only when no
// override covers the student. This follows Canvas's documented behavior and is
// not yet observed live; callers compare it with Submission.cached_due_date.
func effectiveDatesFor(a Assignment, studentID int64, sectionIDs map[int64]bool, groupID int64) EffectiveDates {
	out := EffectiveDates{Source: "base", UnlockSource: "base", LockSource: "base"}
	out.UnlockAt, _ = parseDate(a.UnlockAt, &out.Malformed)
	out.DueAt, _ = parseDate(a.DueAt, &out.Malformed)
	out.LockAt, _ = parseDate(a.LockAt, &out.Malformed)

	type cover struct {
		o    *AssignmentOverrideLive
		kind string
	}
	var covering []cover
	for i := range a.Overrides {
		o := &a.Overrides[i]
		if o.UnassignItem != nil && *o.UnassignItem {
			continue
		}
		switch {
		case containsStudent(o.StudentIDs, studentID):
			covering = append(covering, cover{o, "student"})
		case o.CourseSectionID != 0 && sectionIDs[o.CourseSectionID]:
			covering = append(covering, cover{o, "section"})
		case o.GroupID != 0 && o.GroupID == groupID:
			covering = append(covering, cover{o, "group"})
		}
	}
	if len(covering) == 0 {
		return out
	}
	// pick resolves one field. wantLater is true for due and lock, false for unlock.
	pick := func(raw func(*AssignmentOverrideLive) *string, flag func(*AssignmentOverrideLive) *bool, wantLater bool) (*time.Time, *cover, bool) {
		var best *time.Time
		var from *cover
		set := false
		for i := range covering {
			o := covering[i].o
			value := raw(o)
			isSet := value != nil && strings.TrimSpace(*value) != ""
			if f := flag(o); f != nil {
				isSet = *f
			}
			if !isSet {
				continue
			}
			t, _ := parseDate(value, &out.Malformed)
			if !set {
				best, from, set = t, &covering[i], true
				continue
			}
			switch {
			case best == nil: // no date already wins
			case t == nil, wantLater && t.After(*best), !wantLater && t.Before(*best):
				best, from = t, &covering[i]
			}
		}
		return best, from, set
	}
	if t, from, ok := pick(func(o *AssignmentOverrideLive) *string { return o.UnlockAt }, func(o *AssignmentOverrideLive) *bool { return o.UnlockAtOverridden }, false); ok {
		out.UnlockAt, out.UnlockSource = t, from.kind
	}
	if t, from, ok := pick(func(o *AssignmentOverrideLive) *string { return o.DueAt }, func(o *AssignmentOverrideLive) *bool { return o.DueAtOverridden }, true); ok {
		out.DueAt, out.Source, out.Override = t, from.kind, from.o
	}
	if t, from, ok := pick(func(o *AssignmentOverrideLive) *string { return o.LockAt }, func(o *AssignmentOverrideLive) *bool { return o.LockAtOverridden }, true); ok {
		out.LockAt, out.LockSource = t, from.kind
	}
	return out
}

func parseDate(raw *string, malformed *bool) (*time.Time, bool) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, false
	}
	t, err := time.Parse(time.RFC3339, *raw)
	if err != nil {
		*malformed = true
		return nil, false
	}
	return &t, true
}
