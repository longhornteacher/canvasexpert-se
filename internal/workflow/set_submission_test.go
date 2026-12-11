package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"testing"

	"canvasexpertse/internal/domain"
)

func TestSubmissionUnexcuseUsesSubmissionSpecificMutation(t *testing.T) {
	calls := 0
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/graphql" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		calls++
		var body struct {
			Variables map[string]string `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Variables["id"] != "42" {
			t.Errorf("wrong submission target: %+v, %v", body, err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"updateSubmissionGradeStatus":{"submission":{"_id":"42","excused":false},"errors":[]}}}`))
	})
	var sub Submission
	if err := json.Unmarshal([]byte(`{"id":42,"user_id":3,"excused":true,"late_policy_status":"late","custom_grade_status_id":5}`), &sub); err != nil {
		t.Fatal(err)
	}
	value := false
	input := SubmissionRow{Student: "3", Excused: &value}
	row := DirectRow{}
	s.setSubmissionRow(context.Background(), &row, input, nil, Assignment{CourseID: 1, ID: 10}, 3, sub, 0, true)
	if row.Status != "change" || calls != 0 || !containsFlag(row.Flags, "replaces_custom_status") {
		t.Fatalf("preview: %+v calls=%d", row, calls)
	}
	row = DirectRow{}
	s.setSubmissionRow(context.Background(), &row, input, nil, Assignment{CourseID: 1, ID: 10}, 3, sub, 0, false)
	if row.Status != "changed" || calls != 1 {
		t.Fatalf("apply: %+v calls=%d", row, calls)
	}
}

func containsFlag(flags []string, flag string) bool {
	for _, f := range flags {
		if f == flag {
			return true
		}
	}
	return false
}

func TestSubmissionRowValidation(t *testing.T) {
	excused := true
	zero := int64(0)
	tests := []struct {
		name string
		row  SubmissionRow
		want string
	}{
		{"no target", SubmissionRow{Grade: "5"}, "exactly one"},
		{"both targets", SubmissionRow{Student: "s", Group: "g", Grade: "5"}, "exactly one"},
		{"no changes", SubmissionRow{Student: "s"}, "at least one"},
		{"conflicting late", SubmissionRow{Student: "s", DaysLate: "1", SecondsLate: &zero}, "not both"},
		{"missing late", SubmissionRow{Student: "s", Missing: true, DaysLate: "1"}, "missing"},
		{"excused grade", SubmissionRow{Student: "s", Excused: &excused, Grade: "1"}, "excuse"},
		{"negative grade", SubmissionRow{Student: "s", Grade: "-2%"}, "negative"},
		{"too many days", SubmissionRow{Student: "s", DaysLate: "999999999999999999999"}, "range"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, reason := validateSubmissionRow(tt.row)
			if !strings.Contains(reason, tt.want) {
				t.Fatalf("got %q, want %q", reason, tt.want)
			}
		})
	}
	for _, tt := range []struct {
		days string
		want int64
	}{{"1.5", 129600}, {"none", 0}, {"0", 0}} {
		got, reason := validateSubmissionRow(SubmissionRow{Student: "s", DaysLate: tt.days})
		if reason != "" || got == nil || *got != tt.want {
			t.Fatalf("days %q: seconds=%v reason=%q", tt.days, got, reason)
		}
	}
}

func TestSubmissionGradePoints(t *testing.T) {
	possible := domain.MustDecimal("30")
	for _, tt := range []struct {
		grade string
		want  *big.Rat
		ok    bool
	}{
		{"85%", big.NewRat(51, 2), true},
		{"complete", big.NewRat(30, 1), true},
		{"incomplete", big.NewRat(0, 1), true},
		{"9.5", big.NewRat(19, 2), true},
		{"B+", nil, false},
	} {
		got, ok := submissionGradePoints(tt.grade, possible)
		if ok != tt.ok || ok && got.Cmp(tt.want) != 0 {
			t.Fatalf("%q: got %v, %t", tt.grade, got, ok)
		}
	}
}

func TestSubmissionFreshnessBaselines(t *testing.T) {
	var sub Submission
	if err := json.Unmarshal([]byte(`{"workflow_state":"unsubmitted","submitted_at":null,"entered_score":null,"grade":null,"excused":false,"cached_due_date":null,"seconds_late":0,"late_policy_status":null}`), &sub); err != nil {
		t.Fatal(err)
	}

	zero := int64(0)
	baseline := SubmissionExpected{EnteredScore: "none", DueAt: "none", SecondsLate: &zero, LatePolicyStatus: "unset", Unsubmitted: true, Ungraded: true}
	if got := submissionBaselineMismatch(&baseline, sub); got != "" {
		t.Fatalf("unchanged baseline: %s", got)
	}
	missing := sub
	missing.EnteredScoreKnown = false
	if got := submissionBaselineMismatch(&baseline, missing); !strings.Contains(got, "unavailable") {
		t.Fatalf("missing score field must not count as null: %q", got)
	}
	baseline.EnteredScore = "5"
	if got := submissionBaselineMismatch(&baseline, sub); !strings.Contains(got, "entered_score") {
		t.Fatalf("changed score: %q", got)
	}
	baseline.EnteredScore = "none"
	sub.Excused = true
	if got := submissionBaselineMismatch(&baseline, sub); !strings.Contains(got, "ungraded") {
		t.Fatalf("excused is not ungraded: %q", got)
	}
	sub.Excused = false
	sub.State = "submitted"
	if got := submissionBaselineMismatch(&baseline, sub); !strings.Contains(got, "unsubmitted") {
		t.Fatalf("submitted state: %q", got)
	}
}

func TestSubmissionLateStatePreservesAutomaticLateAndOnTime(t *testing.T) {
	var sub Submission
	if err := json.Unmarshal([]byte(`{"late":true,"missing":false,"late_policy_status":null,"seconds_late":43200}`), &sub); err != nil {
		t.Fatal(err)
	}
	current, already, automatic, reason := submissionLateState(sub, 43200)
	if current != 43200 || already || !automatic || reason != "" {
		t.Fatalf("automatic late: current=%d already=%t automatic=%t reason=%q", current, already, automatic, reason)
	}
	if err := json.Unmarshal([]byte(`{"late":false,"missing":false,"late_policy_status":null,"seconds_late":0}`), &sub); err != nil {
		t.Fatal(err)
	}
	current, already, automatic, reason = submissionLateState(sub, 0)
	if current != 0 || !already || automatic || reason != "" {
		t.Fatalf("automatically on time: current=%d already=%t automatic=%t reason=%q", current, already, automatic, reason)
	}
}

func TestPlanSubmissionChangesOnlyWritesRequestedFields(t *testing.T) {
	var sub Submission
	if err := json.Unmarshal([]byte(`{"attempt":2,"entered_score":70,"entered_grade":"70","excused":false,"late":false,"missing":false,"late_policy_status":null,"seconds_late":0,"submission_comments":[{"author_id":9,"comment":"already sent"}]}`), &sub); err != nil {
		t.Fatal(err)
	}
	assignment := Assignment{Points: json.Number("100")}
	row := DirectRow{}
	input := SubmissionRow{Student: "s", Grade: "85%", Comment: "already sent"}
	changes, reason := planSubmissionChanges(&row, input, sub, assignment, nil, 9)
	if reason != "" || changes.submission["posted_grade"] != "85%" || changes.preferPoints || len(changes.comment) != 0 || row.Requested["points"] != "85" {
		t.Fatalf("percent grade: changes=%+v row=%+v reason=%q", changes, row, reason)
	}
	row = DirectRow{}
	input.Grade, input.Comment = "80", ""
	changes, reason = planSubmissionChanges(&row, input, sub, assignment, nil, 9)
	if reason != "" || changes.submission["posted_grade"] != "80" || !changes.preferPoints || len(changes.submission) != 1 {
		t.Fatalf("numeric grade: changes=%+v reason=%q", changes, reason)
	}
	input.Grade = "B+"
	row = DirectRow{}
	changes, reason = planSubmissionChanges(&row, input, sub, assignment, nil, 9)
	if reason != "" || changes.submission["posted_grade"] != "B+" || row.Requested["note"] == nil {
		t.Fatalf("scheme grade: changes=%+v row=%+v reason=%q", changes, row, reason)
	}
}

func TestPlanSubmissionChecksAttemptBeforeAlreadyDone(t *testing.T) {
	var sub Submission
	if err := json.Unmarshal([]byte(`{"attempt":2,"entered_score":70,"entered_grade":"70"}`), &sub); err != nil {
		t.Fatal(err)
	}
	attempt := 1
	row := DirectRow{}
	input := SubmissionRow{Student: "s", Grade: "70", Expected: &SubmissionExpected{Attempt: &attempt}}
	_, reason := planSubmissionChanges(&row, input, sub, Assignment{Points: json.Number("100")}, nil, 0)
	if !strings.Contains(reason, "attempt") {
		t.Fatalf("wrong attempt was not held: %q", reason)
	}
}

func TestSetSubmissionPreviewApplyAndRetry(t *testing.T) {
	f := newGradeFixture(t)
	ref := f.ref(t, 3)
	in := SetSubmissionInput{Course: "TEST", AssignmentID: 90, Preview: true, Rows: []SubmissionRow{{Student: ref, Grade: "80", Expected: &SubmissionExpected{EnteredScore: "70"}}}}
	report, err := f.s.SetSubmission(context.Background(), in)
	if err != nil || len(f.puts) != 0 || report.Rows[0].Status != "change" {
		t.Fatalf("preview: err=%v rows=%+v puts=%v", err, report.Rows, f.puts)
	}
	in.Preview = false
	report, err = f.s.SetSubmission(context.Background(), in)
	if err != nil || len(f.puts) != 1 || report.Rows[0].Status != "changed" || f.puts[0] != `{"prefer_points_over_scheme":true,"submission":{"posted_grade":"80"}}` {
		t.Fatalf("apply: err=%v rows=%+v puts=%v", err, report.Rows, f.puts)
	}
	report, err = f.s.SetSubmission(context.Background(), in)
	if err != nil || len(f.puts) != 1 || report.Rows[0].Status != "nothing" {
		t.Fatalf("retry: err=%v rows=%+v puts=%v", err, report.Rows, f.puts)
	}
}

func TestSetSubmissionHoldsAllDuplicateStudents(t *testing.T) {
	f := newGradeFixture(t)
	ref := f.ref(t, 3)
	in := SetSubmissionInput{Course: "TEST", AssignmentID: 90, Rows: []SubmissionRow{{Student: ref, Grade: "80"}, {Student: "3", Grade: "80"}}}
	report, err := f.s.SetSubmission(context.Background(), in)
	if err != nil || report.Counts["held"] != 2 || len(f.puts) != 0 {
		t.Fatalf("duplicate: err=%v rows=%+v puts=%v", err, report.Rows, f.puts)
	}
}

func TestSetSubmissionHoldsChangedBaseline(t *testing.T) {
	f := newGradeFixture(t)
	ref := f.ref(t, 3)
	in := SetSubmissionInput{Course: "TEST", AssignmentID: 90, Rows: []SubmissionRow{{Student: ref, Grade: "80", Expected: &SubmissionExpected{EnteredScore: "70"}}}}
	f.entered[3] = "75"
	report, err := f.s.SetSubmission(context.Background(), in)
	if err != nil || len(f.puts) != 0 || report.Rows[0].Status != "held" || !strings.Contains(report.Rows[0].Reason, "entered_score") {
		t.Fatalf("stale: err=%v rows=%+v puts=%v", err, report.Rows, f.puts)
	}
}

func TestSubmissionUnexcuseRunsInOrderAndStopsOnFailure(t *testing.T) {
	var events []string
	failGraphQL, failGrade := false, false
	excused := true
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		sub := `{"id":42,"user_id":3,"assignment_id":10,"attempt":1,"excused":` + fmt.Sprint(excused) + `,"submission_comments":[]}`
		switch {
		case r.URL.Path == "/api/graphql":
			events = append(events, "unexcuse")
			if failGraphQL {
				http.Error(w, "rejected", http.StatusBadRequest)
				return
			}
			excused = false
			_, _ = w.Write([]byte(`{"data":{"updateSubmissionGradeStatus":{"submission":{"_id":"42","excused":false},"errors":[]}}}`))
		case r.Method == http.MethodPut:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if sm, ok := body["submission"].(map[string]any); ok {
				if _, bad := sm["excuse"]; bad {
					t.Errorf("the excuse key must not be sent with the grade: %v", sm)
				}
				events = append(events, "grade")
				if body["comment"] != nil {
					t.Error("sent comment before grade succeeded")
				}
				if failGrade {
					http.Error(w, "rejected", http.StatusBadRequest)
					return
				}
			}
			if _, ok := body["comment"]; ok {
				events = append(events, "comment")
			}
			_, _ = w.Write([]byte(sub))
		case r.URL.Path == "/api/v1/users/self":
			_, _ = w.Write([]byte(`{"id":9}`))
		default:
			_, _ = w.Write([]byte(sub))
		}
	})
	var current Submission
	_ = json.Unmarshal([]byte(`{"id":42,"user_id":3,"attempt":1,"excused":true}`), &current)
	no := false
	input := SubmissionRow{Student: "3", Excused: &no, Grade: "9", Comment: "Redo credit"}
	run := func(preview bool) DirectRow {
		row := DirectRow{Flags: []string{}}
		s.setSubmissionRow(context.Background(), &row, input, nil, Assignment{CourseID: 1, ID: 10, Points: "10", GradingType: "points"}, 3, current, 9, preview)
		return row
	}
	if row := run(true); row.Status != "change" || len(events) != 0 || !containsFlag(row.Flags, "unexcuses") {
		t.Fatalf("preview: %+v events=%v", row, events)
	}
	if row := run(false); row.Status != "changed" || fmt.Sprint(events) != "[unexcuse grade comment]" {
		t.Fatalf("apply: %+v events=%v", row, events)
	}
	events, excused, failGrade = nil, true, true
	if row := run(false); row.Status != "held" || fmt.Sprint(events) != "[unexcuse grade]" {
		t.Fatalf("grade refusal: %+v events=%v", row, events)
	}
	events, excused, failGraphQL = nil, true, true
	if row := run(false); row.Status != "held" || !strings.Contains(row.Reason, "not sent") || fmt.Sprint(events) != "[unexcuse]" {
		t.Fatalf("stop on failure: %+v events=%v", row, events)
	}
}
