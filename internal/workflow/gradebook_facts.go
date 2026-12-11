package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"canvasexpertse/internal/workspace"
)

// GradebookFactsInput asks for compact Canvas facts for a period, a date range
// or named assignments. Exactly one scope is required.
type GradebookFactsInput struct {
	Course        string   `json:"course"`
	Period        string   `json:"period,omitempty"`
	From          string   `json:"from,omitempty"`
	Through       string   `json:"through,omitempty"`
	AssignmentIDs []int64  `json:"assignment_ids,omitempty"`
	Students      []string `json:"students,omitempty"`
	View          string   `json:"view"`
	Only          []string `json:"only,omitempty"`
	GradedSince   string   `json:"graded_since,omitempty"`
	History       bool     `json:"history,omitempty"`
	Overrides     bool     `json:"overrides,omitempty"`
}

// FactsTable is a shared column list with one array per row.
type FactsTable struct {
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
}

type FactsCoverage struct {
	Assignments     int      `json:"assignments"`
	Students        int      `json:"students"`
	Rows            int      `json:"rows"`
	RowsFilteredOut int      `json:"rows_filtered_out"`
	RowsNotAssigned int      `json:"rows_not_assigned"`
	Gaps            []string `json:"gaps"`
}

type FactsManifestFile struct {
	AssignmentID int64  `json:"assignment_id"`
	Path         string `json:"path"`
	Rows         int    `json:"rows"`
}

type FactsManifest struct {
	Path  string              `json:"path"`
	Files []FactsManifestFile `json:"files"`
}

type GradebookFactsResult struct {
	Course      string         `json:"course"`
	View        string         `json:"view"`
	AsOf        string         `json:"as_of"`
	Timezone    string         `json:"timezone"`
	Scope       map[string]any `json:"scope"`
	Filters     map[string]any `json:"filters"`
	Students    FactsTable     `json:"students"`
	Assignments FactsTable     `json:"assignments"`
	Overrides   *FactsTable    `json:"overrides,omitempty"`
	Rows        *FactsTable    `json:"rows,omitempty"`
	Manifest    *FactsManifest `json:"manifest,omitempty"`
	Coverage    FactsCoverage  `json:"coverage"`
}

const (
	factsInlineLimit = 48 * 1024
	factsFileLimit   = 1 << 20
)

var factsAssignmentColumns = []string{"id", "title", "points_possible", "grading_type", "assignment_group_id", "published", "new_quiz",
	"group_category_id", "grade_group_students_individually", "only_visible_to_overrides", "omit_from_final_grade", "post_manually",
	"created_at", "unlock_at", "due_at", "lock_at", "anonymous", "moderated", "in_closed_grading_period", "retake_of"}

var factsRowColumns = map[string][]string{
	"scores": {"entered_score", "entered_grade", "score", "points_deducted", "excused", "missing", "late_policy_status", "workflow_state",
		"attempt", "submitted_at", "graded_at", "posted_at", "custom_status"},
	"timing":  {"due_at", "attempt", "submitted_at", "late", "late_policy_status", "seconds_late", "missing", "excused", "custom_status"},
	"dates":   {"unlock_at", "due_at", "lock_at", "source", "override_id", "override_students", "visible", "canvas_due_at"},
	"turn_in": {"due_at", "submitted_at", "submission_types", "late", "missing", "excused", "late_policy_status", "graded", "before_enrollment"},
}

type factsStudent struct {
	st       workspace.Student
	userID   int64
	started  *time.Time
	sections map[int64]bool
}

// GradebookFacts reads Canvas submissions for a scope and returns them as
// compact tables, or as files under courses/<course>/gradebook-facts/ when the
// result is large. It never writes to Canvas and never returns names, comments,
// submission bodies or override titles.
func (s *Service) GradebookFacts(ctx context.Context, in GradebookFactsInput, now time.Time) (GradebookFactsResult, error) {
	cols, ok := factsRowColumns[in.View]
	if !ok {
		return GradebookFactsResult{}, fmt.Errorf("view must be scores, timing, dates or turn_in")
	}
	for _, o := range in.Only {
		switch o {
		case "late", "missing", "unsubmitted", "ungraded", "excused", "resubmitted":
		default:
			return GradebookFactsResult{}, fmt.Errorf("only %q is not a filter; use late, missing, unsubmitted, ungraded, excused or resubmitted", o)
		}
	}
	scopes := 0
	if in.Period != "" {
		scopes++
	}
	if in.From != "" || in.Through != "" {
		scopes++
	}
	if len(in.AssignmentIDs) > 0 {
		scopes++
	}
	if scopes != 1 {
		return GradebookFactsResult{}, fmt.Errorf("give exactly one of period, from with through, or assignment_ids")
	}
	course, err := s.Course(in.Course)
	if err != nil {
		return GradebookFactsResult{}, err
	}
	zone := course.Timezone
	var calendar workspace.SchoolCalendar
	var calErr error
	if in.Period != "" || zone == "" {
		calendar, calErr = workspace.ReadSchoolCalendar(s.Root)
		if zone == "" && calErr == nil {
			zone = calendar.Timezone
		}
	}
	if zone == "" {
		zone = "America/Chicago"
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return GradebookFactsResult{}, fmt.Errorf("unknown course timezone %q", zone)
	}

	var rangeStart, rangeEnd time.Time
	scope := map[string]any{}
	switch {
	case in.Period != "":
		if calErr != nil {
			return GradebookFactsResult{}, calErr
		}
		found := false
		for _, p := range calendar.GradingPeriods {
			if strings.EqualFold(p.Name, in.Period) {
				if rangeStart, err = p.LocalStart(zone); err != nil {
					return GradebookFactsResult{}, err
				}
				if rangeEnd, err = p.LocalEndExclusive(zone); err != nil {
					return GradebookFactsResult{}, err
				}
				scope["period"] = p.Name
				found = true
				break
			}
		}
		if !found {
			return GradebookFactsResult{}, fmt.Errorf("grading period %q is not in the school calendar", in.Period)
		}
	case in.From != "" || in.Through != "":
		f, e1 := time.Parse("2006-01-02", in.From)
		t, e2 := time.Parse("2006-01-02", in.Through)
		if e1 != nil || e2 != nil {
			return GradebookFactsResult{}, fmt.Errorf("from and through are both needed, as YYYY-MM-DD dates")
		}
		if t.Before(f) {
			return GradebookFactsResult{}, fmt.Errorf("through is before from")
		}
		rangeStart = time.Date(f.Year(), f.Month(), f.Day(), 0, 0, 0, 0, loc)
		rangeEnd = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc)
		scope["from"], scope["through"] = in.From, in.Through
	default:
		scope["assignment_ids"] = in.AssignmentIDs
	}
	var since *time.Time
	if in.GradedSince != "" {
		if t, err := time.Parse(time.RFC3339, in.GradedSince); err == nil {
			since = &t
		} else if d, err := time.Parse("2006-01-02", in.GradedSince); err == nil {
			t := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
			since = &t
		} else {
			return GradebookFactsResult{}, fmt.Errorf("graded_since must be an RFC 3339 time or a YYYY-MM-DD date")
		}
	}

	// Students.
	studentStore, err := workspace.OpenStudents(s.Root)
	if err != nil {
		return GradebookFactsResult{}, err
	}
	enrollments, err := StudentEnrollments(ctx, s.Client, course.ID)
	if err != nil {
		return GradebookFactsResult{}, err
	}
	byUser := map[int64]*factsStudent{}
	var order []int64
	for _, en := range enrollments {
		if en.Type != "StudentEnrollment" {
			continue
		}
		id := en.UserID
		if id == 0 {
			id = en.User.ID
		}
		if id <= 0 {
			continue
		}
		var started *time.Time
		if t, err := time.Parse(time.RFC3339, en.CreatedAt); err == nil {
			started = &t
		}
		cur := byUser[id]
		if cur == nil {
			if en.State != "active" {
				continue
			}
			st, err := studentStore.Upsert(s.Client.Origin(), id, en.User.Name, en.User.ShortName, en.User.SISID, en.User.Login)
			if err != nil {
				return GradebookFactsResult{}, err
			}
			cur = &factsStudent{st: st, userID: id, sections: map[int64]bool{}}
			byUser[id] = cur
			order = append(order, id)
		}
		if en.State != "active" {
			continue
		}
		if en.CourseSectionID != 0 {
			cur.sections[en.CourseSectionID] = true
		}
		if started != nil && (cur.started == nil || started.Before(*cur.started)) {
			cur.started = started
		}
	}
	if err := studentStore.Save(); err != nil {
		return GradebookFactsResult{}, err
	}
	selected := map[int64]*factsStudent{}
	if len(in.Students) == 0 {
		selected = byUser
	} else {
		for _, want := range in.Students {
			var hit *factsStudent
			for _, id := range order {
				fs := byUser[id]
				if strings.EqualFold(fs.st.Ref, want) || strings.EqualFold(fs.st.Alias, want) {
					hit = fs
					break
				}
			}
			if hit == nil {
				return GradebookFactsResult{}, fmt.Errorf("student %q is not an active student in %s", want, course.Nickname)
			}
			selected[hit.userID] = hit
		}
	}
	var studentList []*factsStudent
	for _, id := range order {
		if fs := selected[id]; fs != nil {
			studentList = append(studentList, fs)
		}
	}
	sort.Slice(studentList, func(i, j int) bool { return studentList[i].st.Alias < studentList[j].st.Alias })

	// Assignments.
	all, err := parentAssignments(ctx, s.Client, course.ID)
	if err != nil {
		return GradebookFactsResult{}, err
	}
	var chosen []Assignment
	gaps := []string{}
	if len(in.AssignmentIDs) > 0 {
		byID := map[int64]Assignment{}
		for _, a := range all {
			byID[a.ID] = a
		}
		seen := map[int64]bool{}
		for _, id := range in.AssignmentIDs {
			a, ok := byID[id]
			if !ok {
				return GradebookFactsResult{}, fmt.Errorf("assignment %d is not in %s", id, course.Nickname)
			}
			if !seen[id] {
				seen[id] = true
				chosen = append(chosen, a)
			}
		}
	} else {
		for _, a := range all {
			if a.Published && assignmentDueInRange(a, rangeStart, rangeEnd) {
				chosen = append(chosen, a)
			}
		}
	}
	sort.Slice(chosen, func(i, j int) bool { return chosen[i].ID < chosen[j].ID })
	chosenByID := map[int64]Assignment{}
	for _, a := range chosen {
		chosenByID[a.ID] = a
	}

	// Submissions: one bulk read, then the parent-report resolver completes
	// missing or unconfirmed rows. Comments, bodies and attachments are
	// dropped as soon as they arrive.
	bulk, err := courseSubmissions(ctx, s.Client, course.ID)
	if err != nil {
		return GradebookFactsResult{}, err
	}
	perStudent := map[int64][]Submission{}
	for _, sub := range bulk {
		if _, ok := chosenByID[sub.AssignmentID]; !ok || selected[sub.UserID] == nil {
			continue
		}
		perStudent[sub.UserID] = append(perStudent[sub.UserID], sub)
	}
	resolver := &parentSubmissionResolver{client: s.Client, courseID: course.ID, batches: map[int64]map[int64]Submission{}}
	var publishedChosen []Assignment
	for _, a := range chosen {
		if a.Published {
			publishedChosen = append(publishedChosen, a)
		}
	}
	farPast, farFuture := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
	type cell struct {
		sub      Submission
		attempts [][]any
	}
	cells := map[int64]map[int64]cell{} // assignment -> user -> row
	resolverFlags := 0
	for _, fs := range studentList {
		var subs []Submission
		rows := perStudent[fs.userID]
		if len(publishedChosen) > 0 {
			resolved, flags := completeStudentSubmissionsWithResolver(ctx, resolver, fs.userID, publishedChosen, rows, farPast, farFuture, farFuture)
			resolverFlags += len(flags)
			if len(flags) > 0 && len(gaps) < 20 {
				gaps = append(gaps, flags...)
			}
			subs = resolved
		}
		for _, r := range rows { // unpublished work keeps its bulk rows
			if a := chosenByID[r.AssignmentID]; !a.Published {
				subs = append(subs, r)
			}
		}
		for _, sub := range subs {
			if _, ok := chosenByID[sub.AssignmentID]; !ok {
				continue
			}
			c := cell{}
			if in.History {
				for _, h := range sub.History {
					if h.SubmittedAt != nil {
						c.attempts = append(c.attempts, []any{h.Attempt, factsTime(h.SubmittedAt, loc)})
					}
				}
				sort.Slice(c.attempts, func(i, j int) bool { return c.attempts[i][0].(int) < c.attempts[j][0].(int) })
			}
			sub.Body, sub.Comments, sub.Attachments, sub.History, sub.DiscussionEntries = "", nil, nil, nil, nil
			c.sub = sub
			if cells[sub.AssignmentID] == nil {
				cells[sub.AssignmentID] = map[int64]cell{}
			}
			cells[sub.AssignmentID][fs.userID] = c
		}
	}
	if resolverFlags > len(gaps) {
		gaps = append(gaps, fmt.Sprintf("and %d more completeness notes", resolverFlags-len(gaps)))
	}

	sectionCount := map[int64]int{}
	for _, fs := range byUser {
		for id := range fs.sections {
			sectionCount[id]++
		}
	}

	result := GradebookFactsResult{Course: course.Nickname, View: in.View, AsOf: now.UTC().Format(time.RFC3339), Timezone: zone, Scope: scope,
		Filters: map[string]any{"only": nonNilStrings(in.Only)}}
	if in.GradedSince != "" {
		result.Filters["graded_since"] = in.GradedSince
	}
	result.Students = FactsTable{Columns: []string{"student_ref", "alias"}, Rows: [][]any{}}
	for _, fs := range studentList {
		result.Students.Rows = append(result.Students.Rows, []any{fs.st.Ref, fs.st.Alias})
	}
	result.Assignments = FactsTable{Columns: factsAssignmentColumns, Rows: [][]any{}}
	for _, a := range chosen {
		result.Assignments.Rows = append(result.Assignments.Rows, factsAssignmentRow(a, loc))
	}
	if in.Overrides || in.View == "dates" {
		t := FactsTable{Columns: []string{"assignment_id", "override_id", "kind", "students", "unlock_at", "due_at", "lock_at"}, Rows: [][]any{}}
		for _, a := range chosen {
			for _, o := range a.Overrides {
				kind, n := overrideKind(o, sectionCount)
				t.Rows = append(t.Rows, []any{a.ID, o.ID, kind, n, factsTime(o.UnlockAt, loc), factsTime(o.DueAt, loc), factsTime(o.LockAt, loc)})
			}
		}
		result.Overrides = &t
	}

	rowCols := append([]string{"assignment_id", "student_ref"}, cols...)
	if in.View == "timing" && in.History {
		rowCols = append(rowCols, "attempts")
	}
	rows := FactsTable{Columns: rowCols, Rows: [][]any{}}
	perAssignmentRows := map[int64]int{}
	var filtered, notAssigned, unknownCached, malformed int
	for _, a := range chosen {
		groupCount := map[int64]int{}
		for _, c := range cells[a.ID] {
			if c.sub.GroupID != 0 {
				groupCount[c.sub.GroupID]++
			}
		}
		for _, fs := range studentList {
			c, ok := cells[a.ID][fs.userID]
			if !ok {
				notAssigned++
				continue
			}
			sub := c.sub
			if in.View != "dates" && sub.AssignmentVisible != nil && !*sub.AssignmentVisible {
				notAssigned++
				continue
			}
			if !factsKeep(sub, in.Only, since) {
				filtered++
				continue
			}
			row := []any{a.ID, fs.st.Ref}
			switch in.View {
			case "scores":
				row = append(row, factsScoreCells(sub, loc)...)
			case "timing":
				due := effectiveDueForStudent(sub, a, fs.userID)
				row = append(row, factsDue(due, loc), nilIfZero(sub.Attempt), factsKnownTime(sub.SubmittedAtKnown, sub.SubmittedAt, loc),
					factsKnown(sub.LateKnown, sub.Late), factsKnownStr(sub.LatePolicyStatusKnown, sub.LatePolicyStatus),
					factsKnown(sub.SecondsLateKnown, sub.SecondsLate), factsKnown(sub.MissingKnown, sub.Missing),
					factsKnown(sub.ExcusedKnown, sub.Excused), hasCustomStatus(sub))
				if in.History {
					attempts := c.attempts
					if attempts == nil {
						attempts = [][]any{}
					}
					row = append(row, attempts)
				}
			case "dates":
				eff := effectiveDatesFor(a, fs.userID, fs.sections, sub.GroupID)
				if eff.Malformed {
					malformed++
				}
				var overrideID, overrideStudents any
				if eff.Override != nil {
					overrideID = eff.Override.ID
					_, n := overrideKind(*eff.Override, sectionCount)
					if eff.Source == "group" {
						n = groupCount[eff.Override.GroupID]
					}
					overrideStudents = n
				}
				var visible any = "unknown"
				if sub.AssignmentVisible != nil {
					visible = *sub.AssignmentVisible
				}
				canvasDue := any(nil)
				switch {
				case !sub.CachedDueDatePresent:
					canvasDue = "unknown"
					unknownCached++
				default:
					cached := parseOptionalDue(sub.CachedDueDate)
					if !sameFactsInstant(cached, eff.DueAt) {
						if cached == nil {
							canvasDue = "none"
						} else {
							canvasDue = cached.In(loc).Format(time.RFC3339)
						}
					}
				}
				row = append(row, factsDue(eff.UnlockAt, loc), factsDue(eff.DueAt, loc), factsDue(eff.LockAt, loc), eff.Source, overrideID, overrideStudents, visible, canvasDue)
			case "turn_in":
				due := effectiveDueForStudent(sub, a, fs.userID)
				var before any = false
				if due != nil {
					if fs.started == nil {
						before = "unknown"
					} else {
						before = due.Before(*fs.started)
					}
				}
				types := a.SubmissionTypes
				if types == nil {
					types = []string{}
				}
				graded := sub.GradedAt != nil || sub.State == "graded"
				row = append(row, factsDue(due, loc), factsKnownTime(sub.SubmittedAtKnown, sub.SubmittedAt, loc), types,
					factsKnown(sub.LateKnown, sub.Late), factsKnown(sub.MissingKnown, sub.Missing), factsKnown(sub.ExcusedKnown, sub.Excused),
					factsKnownStr(sub.LatePolicyStatusKnown, sub.LatePolicyStatus), graded, before)
			}
			rows.Rows = append(rows.Rows, row)
			perAssignmentRows[a.ID]++
		}
	}
	if unknownCached > 0 {
		gaps = append(gaps, fmt.Sprintf("Canvas did not return its effective due date for %d rows, so canvas_due_at is unknown there", unknownCached))
	}
	if malformed > 0 {
		gaps = append(gaps, fmt.Sprintf("%d assignments or overrides carry a date Canvas returned in an unreadable form", malformed))
	}
	result.Coverage = FactsCoverage{Assignments: len(chosen), Students: len(studentList), Rows: len(rows.Rows), RowsFilteredOut: filtered, RowsNotAssigned: notAssigned, Gaps: gaps}

	result.Rows = &rows
	if b, err := json.Marshal(result); err == nil && len(b) <= factsInlineLimit {
		return result, nil
	}
	return s.spillGradebookFacts(result, rows, chosen, perAssignmentRows, now)
}

// spillGradebookFacts writes one file per assignment plus a manifest and
// returns the result without the row table.
func (s *Service) spillGradebookFacts(result GradebookFactsResult, rows FactsTable, chosen []Assignment, counts map[int64]int, now time.Time) (GradebookFactsResult, error) {
	run := now.UTC().Format("20060102T150405Z")
	dir := filepath.Join("courses", result.Course, "gradebook-facts", run)
	byAssignment := map[int64][][]any{}
	for _, r := range rows.Rows {
		id := r[0].(int64)
		byAssignment[id] = append(byAssignment[id], r)
	}
	manifest := &FactsManifest{Files: []FactsManifestFile{}}
	write := func(rel string, v any) error {
		path, err := workspace.ConstrainPath(s.Root, rel)
		if err != nil {
			return err
		}
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if len(b) >= factsFileLimit {
			return fmt.Errorf("%s would exceed 1 MiB; narrow the scope with students or only", filepath.Base(rel))
		}
		return workspace.WriteFile(path, append(b, '\n'), 0644)
	}
	for _, a := range chosen {
		if counts[a.ID] == 0 {
			continue
		}
		rel := filepath.ToSlash(filepath.Join(dir, fmt.Sprintf("%d.json", a.ID)))
		file := map[string]any{"course": result.Course, "view": result.View, "as_of": result.AsOf, "timezone": result.Timezone,
			"scope": result.Scope, "filters": result.Filters, "assignment_id": a.ID, "rows": FactsTable{Columns: rows.Columns, Rows: byAssignment[a.ID]}}
		if err := write(rel, file); err != nil {
			return result, err
		}
		manifest.Files = append(manifest.Files, FactsManifestFile{AssignmentID: a.ID, Path: rel, Rows: counts[a.ID]})
	}
	manifest.Path = filepath.ToSlash(filepath.Join(dir, "manifest.json"))
	if err := write(manifest.Path, map[string]any{"run_id": run, "course": result.Course, "view": result.View, "as_of": result.AsOf,
		"scope": result.Scope, "filters": result.Filters, "files": manifest.Files, "coverage": result.Coverage}); err != nil {
		return result, err
	}
	result.Rows = nil
	result.Manifest = manifest
	return result, nil
}

func assignmentDueInRange(a Assignment, start, end time.Time) bool {
	in := func(raw *string) bool {
		t := parseOptionalDue(raw)
		return t != nil && !t.Before(start) && t.Before(end)
	}
	if in(a.DueAt) {
		return true
	}
	for _, o := range a.Overrides {
		if in(o.DueAt) {
			return true
		}
	}
	if a.AllDates != nil {
		for _, d := range *a.AllDates {
			if in(d.DueAt) {
				return true
			}
		}
	}
	return false
}

func overrideKind(o AssignmentOverrideLive, sectionCount map[int64]int) (string, any) {
	switch {
	case len(o.StudentIDs) > 0:
		return "student", len(o.StudentIDs)
	case o.CourseSectionID != 0:
		return "section", sectionCount[o.CourseSectionID]
	case o.GroupID != 0:
		return "group", nil
	}
	return "other", nil
}

func factsAssignmentRow(a Assignment, loc *time.Location) []any {
	boolPtr := func(p *bool) any {
		if p == nil {
			return "unknown"
		}
		return *p
	}
	var group, agroup any
	if a.GroupCategoryID != nil {
		group = *a.GroupCategoryID
	}
	if a.AssignmentGroupID != nil {
		agroup = *a.AssignmentGroupID
	}
	var retake any
	if id := retakeOriginalID(a.Description); id > 0 {
		retake = id
	}
	return []any{a.ID, a.Name, a.Points, a.GradingType, agroup, a.Published, a.NewQuiz, group, boolPtr(a.GradeGroupStudentsIndividually),
		boolPtr(a.OnlyVisibleToOverrides), boolPtr(a.OmitFromFinalGrade), boolPtr(a.PostManually), factsTime(&a.CreatedAt, loc),
		factsTime(a.UnlockAt, loc), factsTime(a.DueAt, loc), factsTime(a.LockAt, loc), a.Anonymous, a.Moderated, a.InClosedGradingPeriod, retake}
}

func factsScoreCells(sub Submission, loc *time.Location) []any {
	numOrNil := func(n *json.Number) any {
		if n == nil {
			return nil
		}
		return *n
	}
	var grade any
	if sub.EnteredGrade != nil {
		grade = *sub.EnteredGrade
	}
	var entered any = "unknown"
	if sub.EnteredScoreKnown {
		entered = numOrNil(sub.EnteredScore)
	}
	state := any("unknown")
	if sub.State != "" {
		state = sub.State
	}
	posted := any("unknown")
	if sub.PostedAtPresent {
		posted = factsTime(sub.PostedAt, loc)
	}
	return []any{entered, grade, numOrNil(sub.Score), numOrNil(sub.PointsDeducted), factsKnown(sub.ExcusedKnown, sub.Excused),
		factsKnown(sub.MissingKnown, sub.Missing), factsKnownStr(sub.LatePolicyStatusKnown, sub.LatePolicyStatus), state, nilIfZero(sub.Attempt),
		factsKnownTime(sub.SubmittedAtKnown, sub.SubmittedAt, loc), factsTime(sub.GradedAt, loc), posted, hasCustomStatus(sub)}
}

// factsKeep applies the row filters: any of only (or all rows when empty),
// and graded_since in addition.
func factsKeep(sub Submission, only []string, since *time.Time) bool {
	if since != nil {
		g := parseOptionalDue(sub.GradedAt)
		if g == nil || g.Before(*since) {
			return false
		}
	}
	if len(only) == 0 {
		return true
	}
	status := ""
	if sub.LatePolicyStatus != nil {
		status = *sub.LatePolicyStatus
	}
	for _, f := range only {
		switch f {
		case "late":
			if sub.LateKnown && sub.Late || status == "late" {
				return true
			}
		case "missing":
			if sub.MissingKnown && sub.Missing || status == "missing" {
				return true
			}
		case "unsubmitted":
			if sub.SubmittedAtKnown && sub.SubmittedAt == nil {
				return true
			}
		case "ungraded":
			if sub.EnteredScoreKnown && sub.EnteredScore == nil && !(sub.ExcusedKnown && sub.Excused) {
				return true
			}
		case "excused":
			if sub.ExcusedKnown && sub.Excused {
				return true
			}
		case "resubmitted":
			if sub.Attempt > 1 {
				return true
			}
		}
	}
	return false
}

func factsTime(raw *string, loc *time.Location) any {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, *raw); err == nil {
		return t.In(loc).Format(time.RFC3339)
	}
	return *raw
}

func factsDue(t *time.Time, loc *time.Location) any {
	if t == nil {
		return nil
	}
	return t.In(loc).Format(time.RFC3339)
}

func factsKnown(known bool, v any) any {
	if !known {
		return "unknown"
	}
	return v
}

func factsKnownStr(known bool, p *string) any {
	if !known {
		return "unknown"
	}
	if p == nil {
		return nil
	}
	return *p
}

func factsKnownTime(known bool, p *string, loc *time.Location) any {
	if !known {
		return "unknown"
	}
	return factsTime(p, loc)
}

func nilIfZero(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

func sameFactsInstant(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

func nonNilStrings(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}
