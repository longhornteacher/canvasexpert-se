package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

func TestSubmissionNullableTimingAndDueFieldsPreservePresence(t *testing.T) {
	var omitted Submission
	if err := json.Unmarshal([]byte(`{"late":false,"seconds_late":0}`), &omitted); err != nil {
		t.Fatal(err)
	}
	if omitted.CachedDueDatePresent || omitted.LatePolicyStatusKnown || !omitted.LateKnown || !omitted.SecondsLateKnown {
		t.Fatalf("omitted nullable fields lost presence: %+v", omitted)
	}
	var explicitNull Submission
	if err := json.Unmarshal([]byte(`{"cached_due_date":null,"late_policy_status":null,"custom_grade_status_id":null}`), &explicitNull); err != nil {
		t.Fatal(err)
	}
	if !explicitNull.CachedDueDatePresent || explicitNull.CachedDueDate != nil || !explicitNull.LatePolicyStatusKnown || explicitNull.LatePolicyStatus != nil || hasCustomGradeStatus(explicitNull) {
		t.Fatalf("explicit nulls were not preserved: %+v", explicitNull)
	}
	var explicitTiming Submission
	if err := json.Unmarshal([]byte(`{"late":true,"seconds_late":3600,"late_policy_status":"late","custom_grade_status_id":12}`), &explicitTiming); err != nil {
		t.Fatal(err)
	}
	observed := observedTiming(explicitTiming)
	if !explicitTiming.LatePolicyStatusKnown || !explicitTiming.SecondsLateKnown || !explicitTiming.LateKnown || !hasCustomGradeStatus(explicitTiming) || observed == nil || !observed.CustomStatusKnown || !observed.HasCustomStatus {
		t.Fatalf("returned current timing not represented: %+v / %+v", explicitTiming, observed)
	}
}

func TestAcademicGradeCompletionIgnoresLateOutcome(t *testing.T) {
	grade := &domain.GradeOperation{Outcomes: domain.ActionOutcomes{Comment: domain.ActionOutcome{Status: "succeeded"}, Rubric: domain.ActionOutcome{Status: "not-requested"}, Grade: domain.ActionOutcome{Status: "succeeded"}, Late: domain.ActionOutcome{Status: "held"}}}
	if !academicGradeComplete(grade) || gradeComplete(grade) {
		t.Fatalf("academic completion must be independent from late timing: %+v", grade.Outcomes)
	}
}

func TestTimingCandidateSkipsProtectedCanvasStatuses(t *testing.T) {
	for _, status := range []string{"none", "extended"} {
		s := Submission{Late: false, SecondsLate: 3600, LatePolicyStatusKnown: true, LatePolicyStatus: &status}
		if timingCandidate(s) {
			t.Fatalf("protected status %q must not trigger a timing download", status)
		}
	}
}

func TestSessionPullSkipsAcceptedNormalizedTimingOnSecondRun(t *testing.T) {
	var live Submission
	var assignment Assignment
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v1/courses/1/assignment_groups":
			_ = json.NewEncoder(w).Encode([]AssignmentGroup{})
		case r.URL.Path == "/api/v1/courses/1/enrollments":
			_ = json.NewEncoder(w).Encode([]Enrollment{{UserID: 5, Type: "StudentEnrollment", State: "active", User: CanvasUser{ID: 5, Name: "Synthetic Student"}}})
		case r.URL.Path == "/api/v1/courses/1/assignments":
			_ = json.NewEncoder(w).Encode([]Assignment{assignment})
		case r.URL.Path == "/api/v1/courses/1/assignments/10/submissions":
			_ = json.NewEncoder(w).Encode([]Submission{live})
		default:
			t.Errorf("unexpected session pull request %s", r.URL.Path)
			_ = json.NewEncoder(w).Encode([]any{})
		}
	})
	start := "1900-01-01"
	end := "2200-12-31"
	if err := os.MkdirAll(filepath.Join(s.Root, "context"), 0700); err != nil {
		t.Fatal(err)
	}
	calendar := workspace.SchoolCalendar{Schema: 1, Timezone: "America/Chicago", StartDate: start, EndDate: end, NonSchoolDates: []string{}, NonSchoolRanges: []workspace.DateRange{}, GradingPeriods: []workspace.GradingPeriod{{Name: "All", StartDate: start, EndDate: end}}}
	if err := workspace.WriteTeacherDocument(s.Root, "context/school-calendar.md", calendar, "Synthetic calendar"); err != nil {
		t.Fatal(err)
	}
	due := "2026-10-15T16:00:00-05:00"
	submitted := "2026-10-15T20:00:00Z"
	currentSubmitted := "2026-10-16T16:00:00Z"
	assignment = fixtureAssignment()
	assignment.DueAt = &due
	lateStatus := "none"
	live = Submission{ID: 100, UserID: 5, AssignmentID: 10, Attempt: 2, SubmittedAt: &currentSubmitted, Type: "online_text_entry", State: "graded", Late: false, LateKnown: true, LatePolicyStatus: &lateStatus, LatePolicyStatusKnown: true, SecondsLate: 86400, SecondsLateKnown: true, CachedDueDate: &due, CachedDueDatePresent: true, GradeMatchesCurrentSubmission: boolPtr(true), Score: num("15"), User: CanvasUser{ID: 5, Name: "Synthetic Student"}, History: []Submission{{Attempt: 1, SubmittedAt: &submitted}}}
	store, err := workspace.OpenStudents(s.Root)
	if err != nil {
		t.Fatal(err)
	}
	student, err := store.Upsert(s.Client.Origin(), 5, "Synthetic Student", "Synthetic Student", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	points, _ := domain.ParseDecimal("20")
	snapshot := domain.AssignmentSnapshot{Instance: s.Client.Origin(), CourseID: 1, AssignmentID: 10, Title: assignment.Name, Points: points, SubmissionTypes: []string{"online_text_entry"}}
	currentRef := domain.AttemptRef{Attempt: 2, SubmittedAt: currentSubmitted}
	sourceRef := domain.AttemptRef{Attempt: 1, SubmittedAt: submitted}
	observed := &domain.ObservedTiming{StatusKnown: true, LateKnown: true, SecondsLateKnown: true, SecondsLate: 86400}
	result := domain.ResultsDocument{Schema: 1, Kind: "results", Packet: "courses/TEST/unit/packet.md", Assignment: snapshot, Students: []domain.StudentResult{{StudentRef: student.Ref, Operation: "late-only", LateOnly: &domain.LateOnlyOperation{Attempt: currentRef, LateTiming: domain.LateTiming{Status: "none", DueAt: due, Basis: "verified first attempt", SchoolTime: &domain.SchoolTimeProvenance{Attempt: sourceRef, SubmittedAt: submitted, Deadline: due, Status: "none"}, Observed: observed}, Outcome: domain.ActionOutcome{Status: "succeeded"}}}}}
	if err := os.MkdirAll(filepath.Join(s.Root, "courses", "TEST", "unit"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := workspace.WriteDocument(filepath.Join(s.Root, "courses", "TEST", "unit", "results.md"), &result, "Synthetic accepted timing"); err != nil {
		t.Fatal(err)
	}
	pull, err := s.PullWorkWithOptions(context.Background(), "TEST", "", PullWorkOptions{Session: true})
	if err != nil {
		t.Fatal(err)
	}
	if pull.Students != 0 || len(pull.Packets) != 0 || pull.Assignments[0].Handled != 1 || pull.FetchRequests != 0 {
		t.Fatalf("accepted normalized timing recurred in the second session: %+v", pull)
	}
}

func TestSessionPullDoesNotReReadOrRetimeAlreadyScoredWork(t *testing.T) {
	var assignment Assignment
	var live Submission
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/courses/1/assignment_groups":
			_ = json.NewEncoder(w).Encode([]AssignmentGroup{})
		case "/api/v1/courses/1/enrollments":
			_ = json.NewEncoder(w).Encode([]Enrollment{{UserID: 5, Type: "StudentEnrollment", State: "active", User: CanvasUser{ID: 5, Name: "Synthetic Student"}}})
		case "/api/v1/courses/1/assignments":
			_ = json.NewEncoder(w).Encode([]Assignment{assignment})
		case "/api/v1/courses/1/assignments/10":
			_ = json.NewEncoder(w).Encode(assignment)
		case "/api/v1/courses/1/assignments/10/submissions/5":
			_ = json.NewEncoder(w).Encode(live)
		case "/api/v1/courses/1/assignments/10/submissions":
			_ = json.NewEncoder(w).Encode([]Submission{live})
		default:
			t.Errorf("unexpected scoring-session request %s", r.URL.Path)
			_ = json.NewEncoder(w).Encode([]any{})
		}
	})
	start, end := "1900-01-01", "2200-12-31"
	if err := os.MkdirAll(filepath.Join(s.Root, "context"), 0700); err != nil {
		t.Fatal(err)
	}
	calendar := workspace.SchoolCalendar{Schema: 1, Timezone: "America/Chicago", StartDate: start, EndDate: end, NonSchoolDates: []string{}, NonSchoolRanges: []workspace.DateRange{}, GradingPeriods: []workspace.GradingPeriod{{Name: "All", StartDate: start, EndDate: end}}}
	if err := workspace.WriteTeacherDocument(s.Root, "context/school-calendar.md", calendar, "Synthetic calendar"); err != nil {
		t.Fatal(err)
	}
	due := "2026-10-15T16:00:00-05:00"
	firstSubmitted := "2026-10-15T22:00:00Z"
	currentSubmitted := "2026-10-16T22:00:00Z"
	assignment = fixtureAssignment()
	assignment.DueAt = &due
	visible := true
	live = Submission{ID: 100, UserID: 5, AssignmentID: 10, Attempt: 2, SubmittedAt: &currentSubmitted, CachedDueDate: &due, CachedDueDatePresent: true, Type: "online_text_entry", State: "graded", Late: true, LateKnown: true, LatePolicyStatusKnown: true, SecondsLate: 7200, SecondsLateKnown: true, GradeMatchesCurrentSubmission: boolPtr(true), Score: num("12"), AssignmentVisible: &visible, Body: "The student's current evidence.", User: CanvasUser{ID: 5, Name: "Synthetic Student"}, History: []Submission{{Attempt: 1, SubmittedAt: &firstSubmitted, Type: "online_text_entry"}}}
	resultsPath := scoringFiles(t, s, 5)
	var results domain.ResultsDocument
	if _, err := workspace.ReadDocument(resultsPath, &results); err != nil {
		t.Fatal(err)
	}
	results.Students[0].Grade.Attempt = domain.AttemptRef{Attempt: 2, SubmittedAt: currentSubmitted}
	results.Students[0].Grade.Outcomes = domain.ActionOutcomes{Comment: domain.ActionOutcome{Status: "succeeded"}, Rubric: domain.ActionOutcome{Status: "not-requested"}, Grade: domain.ActionOutcome{Status: "succeeded"}, Late: domain.ActionOutcome{Status: "held"}}
	if err := workspace.WriteDocument(resultsPath, &results, "Accepted academic score; timing held for separate review."); err != nil {
		t.Fatal(err)
	}
	pull, err := s.PullWorkWithOptions(context.Background(), "TEST", "", PullWorkOptions{Session: true})
	if err != nil {
		t.Fatal(err)
	}
	if pull.Students != 0 || len(pull.Packets) != 0 || pull.Assignments[0].Handled != 1 || pull.FetchRequests != 0 {
		t.Fatalf("already-scored work must not create timing-only packets or detailed per-student reads: %+v", pull)
	}
	// Clearing the score in Canvas reopens the same attempt, even after CE-SE
	// successfully posted its original assessment.
	live.Score = nil
	pull, err = s.PullWorkWithOptions(context.Background(), "TEST", "", PullWorkOptions{Session: true})
	if err != nil {
		t.Fatal(err)
	}
	if pull.Students != 1 || len(pull.Packets) != 1 || pull.Assignments[0].Handled != 0 {
		t.Fatalf("cleared live grade masked by earlier local result: %+v", pull)
	}
}

func mustRel(t *testing.T, root, path string) string {
	t.Helper()
	rel, err := filepath.Rel(root, path)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(rel)
}
