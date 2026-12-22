package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// SetDatesInput writes exact personal due, unlock and lock dates for named
// students across any number of assignments.
type SetDatesInput struct {
	Course  string    `json:"course"`
	Rows    []DateRow `json:"rows"`
	Preview bool      `json:"preview,omitempty"`
}

type DateRow struct {
	Student      string         `json:"student"`
	AssignmentID int64          `json:"assignment_id"`
	DueAt        string         `json:"due_at,omitempty"` // RFC 3339 with offset; "none" = no date; omitted = keep
	UnlockAt     string         `json:"unlock_at,omitempty"`
	LockAt       string         `json:"lock_at,omitempty"`
	Remove       bool           `json:"remove,omitempty"`
	Expected     *DatesExpected `json:"expected,omitempty"`
}

// DatesExpected is a preview row's current, copied whole.
type DatesExpected struct {
	missingOwn  bool
	UnlockAt    *string           `json:"unlock_at"`
	DueAt       *string           `json:"due_at"`
	LockAt      *string           `json:"lock_at"`
	OwnOverride *OwnOverrideDates `json:"own_override"`
	// Source and override_id come along when the agent copies current whole;
	// they are not compared.
	Source     string `json:"source,omitempty"`
	OverrideID *int64 `json:"override_id,omitempty"`
}

// A null own_override means no personal override. An omitted key is an incomplete preview.
func (e *DatesExpected) UnmarshalJSON(data []byte) error {
	type plain DatesExpected
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*e = DatesExpected(decoded)
	e.missingOwn = fields["own_override"] == nil
	return nil
}
func (e *DatesExpected) incomplete() bool {
	o := e.OwnOverride
	return e.missingOwn || e.UnlockAt == nil || e.DueAt == nil || e.LockAt == nil || o != nil && (o.ID <= 0 || o.UnlockAt == nil || o.DueAt == nil || o.LockAt == nil)
}

type OwnOverrideDates struct {
	ID       int64   `json:"id"`
	UnlockAt *string `json:"unlock_at"` // "none" = set to no date; "unset" = the override doesn't set the field
	DueAt    *string `json:"due_at"`
	LockAt   *string `json:"lock_at"`
}

type DatesReport struct {
	Course      string         `json:"course"`
	Assignments []int64        `json:"assignments"`
	Preview     bool           `json:"preview"`
	Counts      map[string]int `json:"counts"`
	Rows        []DatesRow     `json:"rows"`
	Notes       []string       `json:"notes"`
}

type DatesRow struct {
	AssignmentID int64          `json:"assignment_id"`
	StudentRef   string         `json:"student_ref,omitempty"`
	Alias        string         `json:"alias,omitempty"`
	Status       string         `json:"status"`
	Reason       string         `json:"reason,omitempty"`
	Current      map[string]any `json:"current,omitempty"`
	Requested    map[string]any `json:"requested,omitempty"`
	Resulting    map[string]any `json:"resulting,omitempty"`
	Observed     map[string]any `json:"observed,omitempty"`
	Flags        []string       `json:"flags"`
	Notes        []string       `json:"notes,omitempty"`
}

func (r *DatesReport) countRows() {
	r.Counts = map[string]int{}
	for _, row := range r.Rows {
		r.Counts[row.Status]++
	}
	r.Notes = withStoppedNote(r.Notes, r.Counts)
}

// requestedDate is one parsed date field: not asked for, "none", or a time.
type requestedDate struct {
	asked bool
	none  bool
	at    time.Time
}

func parseRequestedDate(raw string) (requestedDate, error) {
	switch raw {
	case "":
		return requestedDate{}, nil
	case "none":
		return requestedDate{asked: true, none: true}, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return requestedDate{}, fmt.Errorf("%q must be an RFC 3339 time with an offset, or none", raw)
	}
	return requestedDate{asked: true, at: t}, nil
}

func (d requestedDate) ptr() *time.Time {
	if !d.asked || d.none {
		return nil
	}
	t := d.at
	return &t
}

func (d requestedDate) wire() any {
	if d.none {
		return nil
	}
	return d.at.UTC().Format(time.RFC3339)
}

// SetDates writes personal override dates. See handoffs 05-SET-DATES.md.
func (s *Service) SetDates(ctx context.Context, in SetDatesInput) (DatesReport, error) {
	report := DatesReport{Preview: in.Preview, Assignments: []int64{}, Rows: []DatesRow{}, Notes: []string{}}
	if len(in.Rows) == 0 {
		return report, fmt.Errorf("name at least one date change")
	}
	course, err := s.Course(in.Course)
	if err != nil {
		return report, err
	}
	report.Course = course.Nickname
	zone := course.Timezone
	if zone == "" {
		zone = "America/Chicago"
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return report, fmt.Errorf("unknown course timezone %q", zone)
	}
	roster, sections, err := s.directStudentsWithSections(ctx, course.ID)
	if err != nil {
		return report, err
	}
	// Duplicate (student, assignment) pairs hold both rows.
	pairCount := map[string]int{}
	pairKey := func(r DateRow) string {
		if st := roster.resolve(r.Student); st != nil {
			return fmt.Sprintf("%d/%d", st.UserID, r.AssignmentID)
		}
		return fmt.Sprintf("?%s/%d", r.Student, r.AssignmentID)
	}
	for _, r := range in.Rows {
		pairCount[pairKey(r)]++
	}
	type assignmentState struct {
		assignment Assignment
		held       string
		groups     map[int64]int64
		cached     map[int64]*string
	}
	states := map[int64]*assignmentState{}
	seen := map[int64]bool{}
	load := func(id int64) *assignmentState {
		if st, ok := states[id]; ok {
			return st
		}
		st := &assignmentState{groups: map[int64]int64{}, cached: map[int64]*string{}}
		states[id] = st
		a, err := GetAssignment(ctx, s.Client, course.ID, id)
		switch {
		case err != nil:
			st.held = "assignment not found in " + course.Nickname + ": " + err.Error()
		case a.ID != id || a.CourseID != 0 && a.CourseID != course.ID:
			st.held = "Canvas returned an assignment outside the requested course"
		case a.Checkpoints != nil && len(*a.Checkpoints) > 0:
			st.held = "dates are set per checkpoint; change them in Canvas"
		default:
			a.CourseID = course.ID
			st.assignment = a
			if subs, err := Submissions(ctx, s.Client, course.ID, id, false); err == nil {
				for _, sub := range subs {
					st.groups[sub.UserID] = sub.GroupID
				}
			}
		}
		return st
	}

	for _, in := range in.Rows {
		if !seen[in.AssignmentID] && in.AssignmentID > 0 {
			seen[in.AssignmentID] = true
			report.Assignments = append(report.Assignments, in.AssignmentID)
		}
	}
	for _, input := range in.Rows {
		row := DatesRow{AssignmentID: input.AssignmentID, Flags: []string{}}
		hold := func(reason string) {
			row.Status, row.Reason = "held", reason
			report.Rows = append(report.Rows, row)
		}
		st := roster.resolve(input.Student)
		if st != nil {
			row.StudentRef, row.Alias = st.Ref, st.Alias
		}
		due, e1 := parseRequestedDate(input.DueAt)
		unlock, e2 := parseRequestedDate(input.UnlockAt)
		lock, e3 := parseRequestedDate(input.LockAt)
		switch {
		case e1 != nil:
			hold("due_at: " + e1.Error())
			continue
		case e2 != nil:
			hold("unlock_at: " + e2.Error())
			continue
		case e3 != nil:
			hold("lock_at: " + e3.Error())
			continue
		case input.Remove && (due.asked || unlock.asked || lock.asked):
			hold("remove cannot be combined with dates")
			continue
		case !input.Remove && !due.asked && !unlock.asked && !lock.asked:
			hold("name at least one date, or remove")
			continue
		case input.AssignmentID <= 0:
			hold("assignment_id is required")
			continue
		case pairCount[pairKey(input)] > 1:
			hold("this student and assignment appear more than once in this call")
			continue
		case input.Expected != nil && input.Expected.incomplete():
			hold("expected must carry unlock_at, due_at, lock_at and own_override (copy the preview row's current whole)")
			continue
		case st == nil:
			hold("student is not an active student in " + course.Nickname)
			continue
		}
		if StopRequested() {
			row.Status = statusNotStarted
			report.Rows = append(report.Rows, row)
			continue
		}
		state := load(input.AssignmentID)
		if state.held != "" {
			hold(state.held)
			continue
		}
		report.Rows = append(report.Rows, s.setDatesRow(ctx, row, input, due, unlock, lock, state.assignment, st.UserID, sections[st.UserID], state.groups[st.UserID], loc, in.Preview))
	}
	report.countRows()
	return report, nil
}

// ownOverrideField renders what an override says about one field.
func ownOverrideField(raw *string, flag *bool, loc *time.Location) *string {
	set := raw != nil && *raw != ""
	if flag != nil {
		set = *flag
	}
	out := "unset"
	switch {
	case !set:
	case raw == nil || *raw == "":
		out = "none"
	default:
		if t, err := time.Parse(time.RFC3339, *raw); err == nil {
			out = t.In(loc).Format(time.RFC3339)
		} else {
			out = *raw
		}
	}
	return &out
}

func effectiveField(t *time.Time, loc *time.Location) string {
	if t == nil {
		return "none"
	}
	return t.In(loc).Format(time.RFC3339)
}

func ownOverrideDates(o *AssignmentOverrideLive, loc *time.Location) *OwnOverrideDates {
	if o == nil {
		return nil
	}
	return &OwnOverrideDates{ID: o.ID, UnlockAt: ownOverrideField(o.UnlockAt, o.UnlockAtOverridden, loc), DueAt: ownOverrideField(o.DueAt, o.DueAtOverridden, loc), LockAt: ownOverrideField(o.LockAt, o.LockAtOverridden, loc)}
}

func ownOverrideMap(o *OwnOverrideDates) any {
	if o == nil {
		return nil
	}
	return map[string]any{"id": o.ID, "unlock_at": *o.UnlockAt, "due_at": *o.DueAt, "lock_at": *o.LockAt}
}

func datePointer(value string) *string { return &value }

func decodeDatesOverrideResponse(response json.RawMessage, loc *time.Location) *OwnOverrideDates {
	var fields map[string]json.RawMessage
	if json.Unmarshal(response, &fields) != nil || fields == nil {
		return nil
	}
	if wrapped, ok := fields["assignment_override"]; ok {
		if json.Unmarshal(wrapped, &fields) != nil || fields == nil {
			return nil
		}
		response = wrapped
	}
	var live AssignmentOverrideLive
	if json.Unmarshal(response, &live) != nil || live.ID == 0 {
		return nil
	}
	result := ownOverrideDates(&live, loc)
	for _, field := range []struct {
		key   string
		value **string
		flag  *bool
	}{{"unlock_at", &result.UnlockAt, live.UnlockAtOverridden}, {"due_at", &result.DueAt, live.DueAtOverridden}, {"lock_at", &result.LockAt, live.LockAtOverridden}} {
		_, hasDate := fields[field.key]
		flag, hasFlag := fields[field.key+"_overridden"]
		if !hasDate && (!hasFlag || string(flag) == "null" || field.flag == nil || *field.flag) {
			*field.value = datePointer("unknown")
		}
	}
	return result
}

func datesAction(remove bool, own *AssignmentOverrideLive, due, unlock, lock requestedDate) string {
	if remove {
		if own == nil {
			return "nothing"
		}
		return "remove"
	}
	if own == nil {
		return "create"
	}
	for _, f := range []struct {
		d    requestedDate
		raw  *string
		flag *bool
	}{{unlock, own.UnlockAt, own.UnlockAtOverridden}, {due, own.DueAt, own.DueAtOverridden}, {lock, own.LockAt, own.LockAtOverridden}} {
		if !f.d.asked {
			continue
		}
		set := f.raw != nil && *f.raw != ""
		if f.flag != nil {
			set = *f.flag
		}
		have := parseOptionalDue(f.raw)
		if !set || f.d.none != (have == nil) || !f.d.none && !have.Equal(f.d.at) {
			return "update"
		}
	}
	return "nothing"
}

func (s *Service) setDatesRow(ctx context.Context, row DatesRow, input DateRow, due, unlock, lock requestedDate, assignment Assignment, userID int64, sectionIDs map[int64]bool, groupID int64, loc *time.Location, preview bool) DatesRow {
	hold := func(reason string) DatesRow { row.Status, row.Reason = "held", reason; return row }

	// Identity is settled. Classify the student's current state.
	var own *AssignmentOverrideLive
	for i := range assignment.Overrides {
		o := &assignment.Overrides[i]
		if !containsStudent(o.StudentIDs, userID) {
			continue
		}
		if o.UnassignItem != nil && *o.UnassignItem {
			return hold("unassigned from this assignment in Canvas; change it there")
		}
		if len(o.StudentIDs) > 1 {
			return hold(fmt.Sprintf("on a shared override with %d students; change this one in Canvas", len(o.StudentIDs)))
		}
		if o.ContextModuleID == 0 && own == nil {
			own = o
		}
	}
	for _, o := range assignment.Overrides {
		if o.UnassignItem != nil && *o.UnassignItem && (o.CourseSectionID != 0 && sectionIDs[o.CourseSectionID] || o.GroupID != 0 && o.GroupID == groupID) {
			return hold("unassigned from this assignment in Canvas; change it there")
		}
	}
	eff := effectiveDatesFor(assignment, userID, sectionIDs, groupID)
	current := DatesExpected{UnlockAt: datePointer(effectiveField(eff.UnlockAt, loc)), DueAt: datePointer(effectiveField(eff.DueAt, loc)), LockAt: datePointer(effectiveField(eff.LockAt, loc)), OwnOverride: ownOverrideDates(own, loc)}
	row.Current = map[string]any{"unlock_at": *current.UnlockAt, "due_at": *current.DueAt, "lock_at": *current.LockAt, "source": eff.Source, "own_override": ownOverrideMap(current.OwnOverride)}
	if eff.Override != nil {
		row.Current["override_id"] = eff.Override.ID
	} else {
		row.Current["override_id"] = nil
	}
	requested := map[string]any{}
	if input.Remove {
		requested["remove"] = true
	}
	for _, f := range []struct {
		key string
		d   requestedDate
	}{{"unlock_at", unlock}, {"due_at", due}, {"lock_at", lock}} {
		if f.d.asked {
			if f.d.none {
				requested[f.key] = "none"
			} else {
				requested[f.key] = f.d.at.In(loc).Format(time.RFC3339)
			}
		}
	}
	row.Requested = requested

	action := datesAction(input.Remove, own, due, unlock, lock)
	if action == "nothing" {
		row.Status = "nothing"
		return row
	}

	// Freshness.
	if input.Expected != nil {
		if reason := datesBaselineMismatch(input.Expected, &current); reason != "" {
			return hold("changed in Canvas since the preview: " + reason)
		}
	}

	// What the write sends, and the dates the student will end up with.
	var fields map[string]any
	after := assignment
	after.Overrides = append([]AssignmentOverrideLive(nil), assignment.Overrides...)
	yes := true
	switch {
	case action == "remove":
		for i := range after.Overrides {
			if after.Overrides[i].ID == own.ID {
				after.Overrides = append(after.Overrides[:i], after.Overrides[i+1:]...)
				break
			}
		}
	case action == "update":
		fields = map[string]any{}
		preserveOverrideDates(fields, *own)
		updated := *own
		for _, f := range []struct {
			key  string
			d    requestedDate
			raw  **string
			flag **bool
		}{{"unlock_at", unlock, &updated.UnlockAt, &updated.UnlockAtOverridden}, {"due_at", due, &updated.DueAt, &updated.DueAtOverridden}, {"lock_at", lock, &updated.LockAt, &updated.LockAtOverridden}} {
			if !f.d.asked {
				continue
			}
			fields[f.key] = f.d.wire()
			*f.flag = &yes
			if f.d.none {
				*f.raw = nil
			} else {
				v := f.d.at.UTC().Format(time.RFC3339)
				*f.raw = &v
			}
		}
		for i := range after.Overrides {
			if after.Overrides[i].ID == own.ID {
				after.Overrides[i] = updated
			}
		}
	default:
		// A new override leaves unset fields to Canvas, which might resolve them
		// differently than the helper does. Send all three: requested values for
		// asked fields, the student's current effective dates for the rest.
		fields = map[string]any{"student_ids": []int64{userID}}
		created := AssignmentOverrideLive{StudentIDs: []int64{userID}, UnlockAtOverridden: &yes, DueAtOverridden: &yes, LockAtOverridden: &yes}
		filled := []string{}
		for _, f := range []struct {
			key     string
			d       requestedDate
			current *time.Time
			raw     **string
		}{{"unlock_at", unlock, eff.UnlockAt, &created.UnlockAt}, {"due_at", due, eff.DueAt, &created.DueAt}, {"lock_at", lock, eff.LockAt, &created.LockAt}} {
			var value *time.Time
			if f.d.asked {
				value = f.d.ptr()
			} else {
				value = f.current
				filled = append(filled, f.key)
			}
			if value == nil {
				fields[f.key] = nil
			} else {
				v := value.UTC().Format(time.RFC3339)
				fields[f.key] = v
				*f.raw = &v
			}
		}
		if len(filled) > 0 {
			row.Requested["filled_from_current"] = filled
		}
		after.Overrides = append(after.Overrides, created)
	}
	result := effectiveDatesFor(after, userID, sectionIDs, groupID)
	row.Resulting = map[string]any{"unlock_at": effectiveField(result.UnlockAt, loc), "due_at": effectiveField(result.DueAt, loc), "lock_at": effectiveField(result.LockAt, loc)}
	if !input.Remove {
		for _, f := range []struct {
			key    string
			d      requestedDate
			got    *time.Time
			source string
			word   string
		}{{"unlock_at", unlock, result.UnlockAt, result.UnlockSource, "earlier"}, {"due_at", due, result.DueAt, result.Source, "later"}, {"lock_at", lock, result.LockAt, result.LockSource, "later"}} {
			if f.d.asked && !sameFactsInstant(f.d.ptr(), f.got) && f.source != "student" {
				row.Notes = append(row.Notes, fmt.Sprintf("Canvas will keep the %s %s from %s", f.word, f.key, f.source))
			}
		}
	}
	// Flags.
	for _, f := range []struct {
		d       requestedDate
		current *time.Time
	}{{unlock, eff.UnlockAt}, {due, eff.DueAt}, {lock, eff.LockAt}} {
		if !f.d.asked || f.d.none {
			continue
		}
		if f.current == nil || f.d.at.Before(*f.current) {
			row.Flags = appendUniqueFlag(row.Flags, "earlier_than_current")
		}
	}
	if result.DueAt != nil && result.LockAt != nil && result.DueAt.After(*result.LockAt) {
		row.Flags = appendUniqueFlag(row.Flags, "after_lock")
	}
	if assignment.OnlyVisibleToOverrides != nil && *assignment.OnlyVisibleToOverrides && (input.Remove || own == nil) {
		row.Flags = appendUniqueFlag(row.Flags, "changes_visibility")
	}
	if preview {
		row.Status = "change"
		return row
	}

	// Write: one call, never retried.
	base := fmt.Sprintf("/api/v1/courses/%d/assignments/%d/overrides", assignment.CourseID, assignment.ID)
	var response json.RawMessage
	var err error
	switch {
	case action == "remove":
		err = s.Client.WriteAccepted(ctx, http.MethodDelete, base+"/"+strconv.FormatInt(own.ID, 10), nil, &response)
	case action == "update":
		err = s.Client.WriteAccepted(ctx, http.MethodPut, base+"/"+strconv.FormatInt(own.ID, 10), map[string]any{"assignment_override": fields}, &response)
	default:
		err = s.Client.WriteAccepted(ctx, http.MethodPost, base, map[string]any{"assignment_override": fields}, &response)
	}
	if err != nil {
		if failedOutcome(err).Status == "uncertain" {
			row.Status, row.Reason = "uncertain", "the write may have landed; check before repeating it"
		} else {
			row.Status, row.Reason = "held", "Canvas did not save the dates: "+err.Error()
		}
		return row
	}
	row.Status = "changed"
	row.Observed = map[string]any{}
	if input.Remove {
		row.Observed["own_override"] = nil
	} else {
		o := decodeDatesOverrideResponse(response, loc)
		if o == nil {
			row.Observed["own_override"] = "unknown"
		} else {
			row.Observed["own_override"] = ownOverrideMap(o)
		}
	}
	if fresh, err := GetSubmission(ctx, s.Client, assignment.CourseID, assignment.ID, userID); err != nil {
		row.Observed["readback_note"] = "Canvas accepted the write but the student's submission could not be read: " + err.Error()
	} else if !fresh.CachedDueDatePresent {
		row.Observed["cached_due_date"] = "unknown"
	} else {
		cached := parseOptionalDue(fresh.CachedDueDate)
		row.Observed["cached_due_date"] = factsDue(cached, loc)
		if due.asked && !sameFactsInstant(cached, due.ptr()) {
			row.Notes = append(row.Notes, "Canvas's cached due date differs from the requested date; check the effective date")
		}
	}
	return row
}

// datesBaselineMismatch compares the preview's current with Canvas now: the
// effective dates and the student's own override.
func datesBaselineMismatch(want, current *DatesExpected) string {
	for _, f := range []struct {
		key       string
		want, now *string
	}{{"unlock_at", want.UnlockAt, current.UnlockAt}, {"due_at", want.DueAt, current.DueAt}, {"lock_at", want.LockAt, current.LockAt}} {
		if !sameDateText(*f.want, *f.now) {
			return fmt.Sprintf("%s is now %s", f.key, *f.now)
		}
	}
	own := current.OwnOverride
	switch {
	case want.OwnOverride == nil && own != nil:
		return fmt.Sprintf("the student now has their own override (id %v)", own.ID)
	case want.OwnOverride != nil && own == nil:
		return "the student's own override is gone"
	case want.OwnOverride != nil:
		if own.ID != want.OwnOverride.ID {
			return fmt.Sprintf("the student's own override is now id %v", own.ID)
		}
		for _, f := range []struct {
			key       string
			want, now *string
		}{{"unlock_at", want.OwnOverride.UnlockAt, own.UnlockAt}, {"due_at", want.OwnOverride.DueAt, own.DueAt}, {"lock_at", want.OwnOverride.LockAt, own.LockAt}} {
			if f.want == nil {
				return "expected own_override is missing " + f.key
			}
			if !sameDateText(*f.want, *f.now) {
				return fmt.Sprintf("the own override's %s is now %s", f.key, *f.now)
			}
		}
	}
	return ""
}

func sameDateText(a, b string) bool {
	if a == b {
		return true
	}
	ta, e1 := time.Parse(time.RFC3339, a)
	tb, e2 := time.Parse(time.RFC3339, b)
	return e1 == nil && e2 == nil && ta.Equal(tb)
}
