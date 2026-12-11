package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"canvasexpertse/internal/workspace"
)

type factsCanvas struct {
	enrollments, assignments, submissions string
}

func factsFixture(t *testing.T, c factsCanvas) *Service {
	t.Helper()
	svc, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("gradebook_facts made a write: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/courses/1/enrollments":
			w.Write([]byte(c.enrollments))
		case "/api/v1/courses/1/assignments":
			w.Write([]byte(c.assignments))
		case "/api/v1/courses/1/students/submissions":
			w.Write([]byte(c.submissions))
		case "/api/v1/courses/1/assignments/6/submissions":
			w.Write([]byte("[]")) // the per-assignment fallback: nobody is assigned
		default:
			t.Errorf("unexpected Canvas route %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	if err := workspace.WriteTeacherDocument(svc.Root, "context/courses.md", svc.Config, ""); err != nil {
		t.Fatal(err)
	}
	return svc
}

var factsNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// syntheticCourse is 30 students by 30 assignments, every student with a
// comment, a real name and an override title that must never come back out.
func syntheticCourse() factsCanvas {
	var en, as, subs []string
	for i := 0; i < 30; i++ {
		en = append(en, fmt.Sprintf(`{"user_id":%d,"course_section_id":7,"type":"StudentEnrollment","enrollment_state":"active","created_at":"2026-08-01T00:00:00Z","user":{"id":%d,"name":"Realname Student%d"}}`, 100+i, 100+i, i))
	}
	for a := 1; a <= 30; a++ {
		as = append(as, fmt.Sprintf(`{"id":%d,"name":"Assignment %d","published":true,"grading_type":"points","points_possible":10,"submission_types":["online_upload"],"due_at":"2026-11-%02dT17:00:00Z","description":"","overrides":[{"id":%d,"title":"Override for Realname Student3","student_ids":[103],"due_at":"2026-11-%02dT17:00:00Z"}]}`, a, a, a%28+1, 9000+a, a%28+1))
		for i := 0; i < 30; i++ {
			late := (i+a)%10 == 0
			subs = append(subs, fmt.Sprintf(`{"user_id":%d,"assignment_id":%d,"assignment_visible":true,"attempt":1,"submitted_at":"2026-11-02T10:00:00Z","entered_score":8,"score":8,"entered_grade":"8","late":%t,"missing":false,"excused":false,"late_policy_status":null,"seconds_late":0,"workflow_state":"graded","posted_at":"2026-11-03T10:00:00Z","graded_at":"2026-11-03T10:00:00Z","cached_due_date":"2026-11-%02dT17:00:00Z","submission_comments":[{"id":1,"comment":"SECRET COMMENT","author_id":1}],"user":{"id":%d,"name":"Realname Student%d"}}`, 100+i, a, late, a%28+1, 100+i, i))
		}
	}
	return factsCanvas{"[" + strings.Join(en, ",") + "]", "[" + strings.Join(as, ",") + "]", "[" + strings.Join(subs, ",") + "]"}
}

func TestGradebookFactsLargeResultGoesToFilesAndFilteredStaysInline(t *testing.T) {
	svc := factsFixture(t, syntheticCourse())
	big, err := svc.GradebookFacts(context.Background(), GradebookFactsInput{Course: "TEST", From: "2026-11-01", Through: "2026-11-30", View: "timing"}, factsNow)
	if err != nil {
		t.Fatal(err)
	}
	if big.Manifest == nil || big.Rows != nil || len(big.Manifest.Files) != 30 || big.Coverage.Rows != 900 {
		t.Fatalf("a 900-row timing result must go to files: manifest=%+v rows=%v coverage=%+v", big.Manifest, big.Rows != nil, big.Coverage)
	}
	for _, f := range big.Manifest.Files {
		if info, err := os.Stat(filepath.Join(svc.Root, filepath.FromSlash(f.Path))); err != nil || info.Size() >= 1<<20 {
			t.Fatalf("file %s: %v", f.Path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(svc.Root, filepath.FromSlash(big.Manifest.Path))); err != nil {
		t.Fatal(err)
	}
	inline, err := svc.GradebookFacts(context.Background(), GradebookFactsInput{Course: "TEST", From: "2026-11-01", Through: "2026-11-30", View: "timing", Only: []string{"late"}}, factsNow)
	if err != nil {
		t.Fatal(err)
	}
	if inline.Rows == nil || inline.Manifest != nil || inline.Coverage.Rows != 90 || inline.Coverage.RowsFilteredOut != 810 {
		t.Fatalf("a late-only result must come back inline: %+v", inline.Coverage)
	}
	// No real name, comment or override title anywhere: inline, manifest or files.
	banned := []string{"Realname", "SECRET COMMENT", "Override for"}
	check := func(label string, b []byte) {
		for _, w := range banned {
			if strings.Contains(string(b), w) {
				t.Fatalf("%s leaks %q", label, w)
			}
		}
	}
	b1, _ := json.Marshal(big)
	b2, _ := json.Marshal(inline)
	check("manifest result", b1)
	check("inline result", b2)
	filepath.WalkDir(filepath.Join(svc.Root, "courses"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			raw, _ := os.ReadFile(p)
			check(p, raw)
		}
		return nil
	})
	dates, err := svc.GradebookFacts(context.Background(), GradebookFactsInput{Course: "TEST", From: "2026-11-01", Through: "2026-11-30", View: "dates", Students: []string{big.Students.Rows[0][1].(string)}, Overrides: true}, factsNow)
	if err != nil {
		t.Fatal(err)
	}
	b3, _ := json.Marshal(dates)
	check("dates result", b3)
}

func TestGradebookFactsFiltersAndUnknown(t *testing.T) {
	sub := func(user int, fields string) string {
		return fmt.Sprintf(`{"user_id":%d,"assignment_id":1,"assignment_visible":true,%s}`, user, fields)
	}
	base := `"attempt":1,"submitted_at":"2026-11-02T10:00:00Z","entered_score":8,"score":8,"late":false,"missing":false,"excused":false,"late_policy_status":null,"seconds_late":0,"workflow_state":"graded","posted_at":null,"cached_due_date":"2026-11-03T17:00:00Z"`
	subs := []string{
		sub(1, strings.Replace(base, `"late":false`, `"late":true`, 1)),
		sub(2, strings.Replace(strings.Replace(strings.Replace(base, `"missing":false`, `"missing":true`, 1), `"submitted_at":"2026-11-02T10:00:00Z"`, `"submitted_at":null`, 1), `"entered_score":8`, `"entered_score":null`, 1)),
		sub(3, strings.Replace(strings.Replace(base, `"submitted_at":"2026-11-02T10:00:00Z"`, `"submitted_at":null`, 1), `"entered_score":8`, `"entered_score":null`, 1)),
		sub(4, strings.Replace(base, `"entered_score":8`, `"entered_score":null`, 1)),
		sub(5, strings.Replace(strings.Replace(strings.Replace(base, `"excused":false`, `"excused":true`, 1), `"submitted_at":"2026-11-02T10:00:00Z"`, `"submitted_at":null`, 1), `"entered_score":8`, `"entered_score":null`, 1)),
		sub(6, strings.Replace(base, `"attempt":1`, `"attempt":2`, 1)),
		sub(7, base),
		// No posted_at, late_policy_status or entered_score keys at all: unknown, not null.
		sub(8, `"attempt":1,"submitted_at":"2026-11-02T10:00:00Z","excused":false,"missing":false`),
	}
	var en []string
	for i := 1; i <= 8; i++ {
		en = append(en, fmt.Sprintf(`{"user_id":%d,"type":"StudentEnrollment","enrollment_state":"active","created_at":"2026-08-01T00:00:00Z","user":{"id":%d,"name":"N%d"}}`, i, i, i))
	}
	svc := factsFixture(t, factsCanvas{"[" + strings.Join(en, ",") + "]",
		`[{"id":1,"name":"A","published":true,"grading_type":"points","points_possible":10,"submission_types":["online_upload"],"due_at":"2026-11-03T17:00:00Z"}]`,
		"[" + strings.Join(subs, ",") + "]"})

	count := func(only ...string) int {
		r, err := svc.GradebookFacts(context.Background(), GradebookFactsInput{Course: "TEST", AssignmentIDs: []int64{1}, View: "timing", Only: only}, factsNow)
		if err != nil {
			t.Fatal(err)
		}
		return len(r.Rows.Rows)
	}
	// Student 8 returns no late/seconds_late keys, so it matches only the filters its known fields support.
	for _, c := range []struct {
		only []string
		want int
	}{{nil, 8}, {[]string{"late"}, 1}, {[]string{"missing"}, 1}, {[]string{"unsubmitted"}, 3}, {[]string{"ungraded"}, 3}, {[]string{"excused"}, 1},
		{[]string{"resubmitted"}, 1}, {[]string{"late", "excused"}, 2}} {
		if got := count(c.only...); got != c.want {
			t.Errorf("only %v = %d rows, want %d", c.only, got, c.want)
		}
	}
	scores, err := svc.GradebookFacts(context.Background(), GradebookFactsInput{Course: "TEST", AssignmentIDs: []int64{1}, View: "scores"}, factsNow)
	if err != nil {
		t.Fatal(err)
	}
	col := map[string]int{}
	for i, c := range scores.Rows.Columns {
		col[c] = i
	}
	var unknownRows, nullPosted int
	for _, r := range scores.Rows.Rows {
		if r[col["posted_at"]] == "unknown" && r[col["entered_score"]] == "unknown" && r[col["late_policy_status"]] == "unknown" {
			unknownRows++
		}
		if r[col["posted_at"]] == nil && r[col["late_policy_status"]] == nil {
			nullPosted++
		}
	}
	if unknownRows != 1 || nullPosted != 7 {
		t.Fatalf("unknown rows = %d, null rows = %d", unknownRows, nullPosted)
	}
	// post_manually was not returned for the assignment.
	if got := scores.Assignments.Rows[0][11]; got != "unknown" {
		t.Fatalf("post_manually = %v", got)
	}
	// graded_since combines with only by AND.
	r, err := svc.GradebookFacts(context.Background(), GradebookFactsInput{Course: "TEST", AssignmentIDs: []int64{1}, View: "timing", Only: []string{"late"}, GradedSince: "2030-01-01"}, factsNow)
	if err != nil || len(r.Rows.Rows) != 0 {
		t.Fatalf("graded_since: %v %v", err, r.Rows.Rows)
	}
}

func TestGradebookFactsExplicitIDsIncludeUnpublishedUndatedWork(t *testing.T) {
	svc := factsFixture(t, factsCanvas{
		`[{"user_id":1,"type":"StudentEnrollment","enrollment_state":"active","created_at":"2026-08-01T00:00:00Z","user":{"id":1,"name":"N1"}}]`,
		`[{"id":5,"name":"Draft","published":false,"grading_type":"points","points_possible":5,"due_at":null,"post_manually":true},{"id":6,"name":"Dated","published":true,"grading_type":"points","due_at":"2026-11-03T17:00:00Z"}]`,
		`[{"user_id":1,"assignment_id":5,"assignment_visible":true,"attempt":null,"submitted_at":null,"entered_score":null,"excused":false,"missing":false}]`})
	r, err := svc.GradebookFacts(context.Background(), GradebookFactsInput{Course: "TEST", AssignmentIDs: []int64{5}, View: "turn_in"}, factsNow)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Assignments.Rows) != 1 || r.Assignments.Rows[0][0] != int64(5) || r.Assignments.Rows[0][5] != false || r.Assignments.Rows[0][11] != true || len(r.Rows.Rows) != 1 {
		t.Fatalf("explicit unpublished, undated assignment = %+v / %+v", r.Assignments.Rows, r.Rows)
	}
	// A range does not select it.
	r, err = svc.GradebookFacts(context.Background(), GradebookFactsInput{Course: "TEST", From: "2026-11-01", Through: "2026-11-30", View: "turn_in"}, factsNow)
	if err != nil || len(r.Assignments.Rows) != 1 || r.Assignments.Rows[0][0] != int64(6) {
		t.Fatalf("range scope = %+v %v", r.Assignments.Rows, err)
	}
	if _, err := svc.GradebookFacts(context.Background(), GradebookFactsInput{Course: "TEST", View: "turn_in"}, factsNow); err == nil {
		t.Fatal("a request with no scope must be refused")
	}
	if _, err := svc.GradebookFacts(context.Background(), GradebookFactsInput{Course: "TEST", AssignmentIDs: []int64{5}, From: "2026-11-01", Through: "2026-11-30", View: "turn_in"}, factsNow); err == nil {
		t.Fatal("two scopes must be refused")
	}
}

func TestGradebookFactsTurnInFlagsWorkDueBeforeEnrollment(t *testing.T) {
	svc := factsFixture(t, factsCanvas{
		`[{"user_id":9,"type":"StudentEnrollment","enrollment_state":"active","created_at":"2026-08-01T00:00:00Z","user":{"id":9,"name":"A"}},{"user_id":10,"type":"StudentEnrollment","enrollment_state":"active","created_at":"2026-11-05T00:00:00Z","user":{"id":10,"name":"B"}}]`,
		`[{"id":1,"name":"Early","published":true,"grading_type":"points","points_possible":10,"submission_types":["on_paper"],"due_at":"2026-11-03T12:00:00Z"}]`,
		`[{"user_id":9,"assignment_id":1,"assignment_visible":true,"missing":true,"excused":false,"submitted_at":null},{"user_id":10,"assignment_id":1,"assignment_visible":true,"missing":true,"excused":false,"submitted_at":null,"cached_due_date":"2026-11-03T12:00:00Z"}]`})
	r, err := svc.GradebookFacts(context.Background(), GradebookFactsInput{Course: "TEST", From: "2026-11-01", Through: "2026-11-30", View: "turn_in"}, factsNow)
	if err != nil {
		t.Fatal(err)
	}
	idx := map[string]int{}
	for i, c := range r.Rows.Columns {
		idx[c] = i
	}
	before := 0
	for _, row := range r.Rows.Rows {
		if row[idx["before_enrollment"]] == true {
			before++
		}
		if types := row[idx["submission_types"]].([]string); len(types) != 1 || types[0] != "on_paper" {
			t.Fatalf("submission_types = %v", types)
		}
	}
	if before != 1 || len(r.Rows.Rows) != 2 {
		t.Fatalf("the new student's work is before enrollment: %+v", r.Rows.Rows)
	}
}

func TestEffectiveDatesMostLenientAcrossCoveringOverrides(t *testing.T) {
	s := func(v string) *string { return &v }
	yes := true
	a := Assignment{DueAt: s("2026-11-10T17:00:00Z"), UnlockAt: s("2026-11-01T00:00:00Z"), LockAt: s("2026-11-12T00:00:00Z"), Overrides: []AssignmentOverrideLive{
		{ID: 1, StudentIDs: []int64{5}, DueAt: s("2026-11-11T17:00:00Z"), UnlockAt: s("2026-11-02T00:00:00Z")},
		{ID: 2, CourseSectionID: 70, DueAt: s("2026-11-14T17:00:00Z"), UnlockAt: s("2026-10-28T00:00:00Z"), LockAt: nil, LockAtOverridden: &yes},
		{ID: 3, GroupID: 30, DueAt: s("2026-11-13T17:00:00Z")},
		{ID: 4, StudentIDs: []int64{6}, DueAt: s("2026-12-31T17:00:00Z")},
	}}
	day := func(v *time.Time) string {
		if v == nil {
			return "none"
		}
		return v.UTC().Format("2006-01-02")
	}
	// Own override alone.
	e := effectiveDatesFor(a, 5, nil, 0)
	if day(e.DueAt) != "2026-11-11" || e.Source != "student" || e.Override.ID != 1 || day(e.UnlockAt) != "2026-11-02" || day(e.LockAt) != "2026-11-12" {
		t.Fatalf("own override alone = %+v", e)
	}
	// Own plus a later section due date: the section wins; earliest unlock; null lock is most lenient.
	e = effectiveDatesFor(a, 5, map[int64]bool{70: true}, 0)
	if day(e.DueAt) != "2026-11-14" || e.Source != "section" || e.Override.ID != 2 || day(e.UnlockAt) != "2026-10-28" || day(e.LockAt) != "none" {
		t.Fatalf("own plus section = %+v", e)
	}
	// Own, section and group: the latest due date is still the section's.
	e = effectiveDatesFor(a, 5, map[int64]bool{70: true}, 30)
	if day(e.DueAt) != "2026-11-14" || e.Override.ID != 2 {
		t.Fatalf("with group = %+v", e)
	}
	// Group alone sets only a due date; unlock and lock come from the base.
	e = effectiveDatesFor(a, 9, nil, 30)
	if day(e.DueAt) != "2026-11-13" || e.Source != "group" || day(e.UnlockAt) != "2026-11-01" || day(e.LockAt) != "2026-11-12" {
		t.Fatalf("group alone = %+v", e)
	}
	// No covering override: the base, and an override for someone else does not leak in.
	e = effectiveDatesFor(a, 9, nil, 0)
	if day(e.DueAt) != "2026-11-10" || e.Source != "base" || e.Override != nil {
		t.Fatalf("base = %+v", e)
	}
}
