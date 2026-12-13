package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

func TestScoringLocksFilterNewQuizFromListAndPull(t *testing.T) {
	assignment := fixtureAssignment()
	assignment.NewQuiz = true
	count := 2
	assignment.NeedsGradingCount = &count
	first, second, third := fixtureSubmission(5), fixtureSubmission(6), fixtureSubmission(7)
	first.Attempt++
	rows := []Submission{first, second}
	for i := range rows {
		rows[i].Score, rows[i].EnteredScore = nil, nil
	}
	quizReportExpected := false
	var origin string
	s, server := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/enrollments"):
			_ = json.NewEncoder(w).Encode([]Enrollment{
				{UserID: 5, Type: "StudentEnrollment", State: "active", User: first.User},
				{UserID: 6, Type: "StudentEnrollment", State: "active", User: second.User},
				{UserID: 7, Type: "StudentEnrollment", State: "active", User: third.User},
			})
		case r.URL.Path == "/api/v1/courses/1/assignments":
			_ = json.NewEncoder(w).Encode([]Assignment{assignment})
		case strings.HasSuffix(r.URL.Path, "/assignment_groups"):
			_ = json.NewEncoder(w).Encode([]AssignmentGroup{})
		case r.URL.Path == "/api/v1/courses/1/assignments/10":
			_ = json.NewEncoder(w).Encode(assignment)
		case r.URL.Path == "/api/v1/courses/1/assignments/10/submissions":
			_ = json.NewEncoder(w).Encode(rows)
		case quizReportExpected && r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/reports"):
			_, _ = w.Write([]byte(`{"progress":{"url":"/api/quiz/v1/reports/7"}}`))
		case quizReportExpected && r.URL.Path == "/api/quiz/v1/reports/7":
			_, _ = w.Write([]byte(`{"workflow_state":"completed","results":{"url":"` + origin + `/signed/report"}}`))
		case quizReportExpected && r.URL.Path == "/signed/report":
			_ = json.NewEncoder(w).Encode([]any{map[string]any{"student_data": map[string]any{"id": 7, "attempt": third.Attempt, "submitted_at": *third.SubmittedAt}, "item_responses": []any{map[string]any{"item_id": 21, "item_type": "essay", "answer": "A thoughtful answer"}}}})
		case quizReportExpected && strings.HasSuffix(r.URL.Path, "/items"):
			_, _ = w.Write([]byte(`[{"id":"21","entry_type":"Item","entry":{"id":"121","interaction_type_slug":"essay","item_body":"Explain."}}]`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	origin = server.URL
	for _, tc := range []struct {
		userID int64
		points string
	}{{5, "7.5"}, {6, "0"}} {
		lock := workspace.ScoringLock{
			ScoringLockKey: workspace.ScoringLockKey{Origin: origin, CourseID: 1, AssignmentID: 10, UserID: tc.userID},
			Points:         domain.MustDecimal(tc.points),
			Maximum:        domain.MustDecimal("20"),
		}
		if err := workspace.SaveScoringLock(s.Root, lock); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	list := PullWorkOptions{Session: true, List: true}
	session := PullWorkOptions{Session: true}
	for _, tc := range []struct {
		name, assignment string
		options          PullWorkOptions
	}{{"queue", "", list}, {"session", "", session}, {"explicit session", "10", session}, {"explicit pull", "10", PullWorkOptions{}}} {
		t.Run(tc.name, func(t *testing.T) {
			report, err := s.PullWorkWithOptions(ctx, "TEST", tc.assignment, tc.options)
			if err != nil || len(report.Packets) != 0 || len(report.Assignments) != 1 ||
				report.Assignments[0].Outcome != "skipped" || report.Assignments[0].ScoringLocked != 2 {
				t.Fatalf("locked students surfaced (error %v): %+v", err, report)
			}
		})
	}

	rows = append(rows, third)
	count++
	report, err := s.PullWorkWithOptions(ctx, "TEST", "", list)
	if err != nil || len(report.Assignments) != 1 || report.Assignments[0].Outcome != "listed" || report.Assignments[0].Candidates != 1 {
		t.Fatalf("unlocked student omitted from queue (error %v): %+v", err, report)
	}
	quizReportExpected = true
	report, err = s.PullWorkWithOptions(ctx, "TEST", "10", session)
	if err != nil || len(report.Packets) != 1 || report.Students != 1 || report.Assignments[0].ScoringLocked != 2 {
		t.Fatalf("unlocked student not pulled independently (error %v): %+v", err, report)
	}
	students, err := workspace.OpenStudents(s.Root)
	if err != nil {
		t.Fatal(err)
	}
	var packet domain.PacketDocument
	if _, err := workspace.ReadDocument(report.Packets[0], &packet); err != nil {
		t.Fatal(err)
	}
	if len(packet.Students) != 1 {
		t.Fatalf("packet includes wrong students: %+v", packet.Students)
	}
	var work domain.StudentWorkDocument
	if _, err := workspace.ReadDocument(filepath.Join(s.Root, packet.Students[0]), &work); err != nil {
		t.Fatal(err)
	}
	if want := studentRefByCanvasID(students, origin, 7); want == "" || work.StudentRef != want {
		t.Fatalf("packet includes wrong student: %s", work.StudentRef)
	}
}

func TestScoringLockKeepsSharedGroupOutOfQueue(t *testing.T) {
	assignment := fixtureAssignment()
	setID, count, individual := int64(50), 2, false
	assignment.GroupCategoryID = &setID
	assignment.NeedsGradingCount = &count
	assignment.GradeGroupStudentsIndividually = &individual
	first, second := fixtureSubmission(5), fixtureSubmission(6)
	first.GroupID, second.GroupID = 60, 60
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/courses/1/enrollments":
			_ = json.NewEncoder(w).Encode([]Enrollment{
				{UserID: 5, Type: "StudentEnrollment", State: "active", User: first.User},
				{UserID: 6, Type: "StudentEnrollment", State: "active", User: second.User},
			})
		case "/api/v1/courses/1/assignments":
			_ = json.NewEncoder(w).Encode([]Assignment{assignment})
		case "/api/v1/courses/1/assignment_groups":
			_ = json.NewEncoder(w).Encode([]AssignmentGroup{})
		case "/api/v1/courses/1/assignments/10/submissions":
			if !strings.Contains(r.URL.RawQuery, "include[]=group") || strings.Contains(r.URL.RawQuery, "include[]=submission_history") {
				t.Errorf("queue must use lightweight group metadata: %s", r.URL.RawQuery)
			}
			_ = json.NewEncoder(w).Encode([]Submission{first, second})
		default:
			t.Errorf("unexpected list request: %s", r.URL.String())
			http.NotFound(w, r)
		}
	})
	err := workspace.SaveScoringLock(s.Root, workspace.ScoringLock{
		ScoringLockKey: workspace.ScoringLockKey{Origin: s.Client.Origin(), CourseID: 1, AssignmentID: 10, UserID: 5},
		Points:         domain.MustDecimal("0"),
		Maximum:        domain.MustDecimal("20"),
	})
	if err != nil {
		t.Fatal(err)
	}
	report, err := s.PullWorkWithOptions(context.Background(), "TEST", "", PullWorkOptions{Session: true, List: true})
	if err != nil || len(report.Assignments) != 1 || report.Assignments[0].Outcome != "skipped" || report.Assignments[0].SkipReason != NoUnlockedScoringWork {
		t.Fatalf("shared group surfaced in queue (error %v): %+v", err, report)
	}
}

func TestScoringLockSkipsExactSharedGroupPull(t *testing.T) {
	env := newGroupPostEnv(t, false)
	err := workspace.SaveScoringLock(env.s.Root, workspace.ScoringLock{
		ScoringLockKey: workspace.ScoringLockKey{Origin: env.s.Client.Origin(), CourseID: 1, AssignmentID: 10, UserID: 11},
		Points:         domain.MustDecimal("0"),
		Maximum:        domain.MustDecimal("20"),
	})
	if err != nil {
		t.Fatal(err)
	}
	report, err := env.s.PullWorkGroup(context.Background(), "TEST", "10", 60)
	if err != nil || len(report.Packets) != 0 || len(report.Assignments) != 1 || report.Assignments[0].SkipReason != NoUnlockedScoringWork {
		t.Fatalf("locked shared group produced a scoring packet (error %v): %+v", err, report)
	}
}

func TestListDiscoveryReturnsWorkload(t *testing.T) {
	count := 3
	assignment := fixtureAssignment()
	assignment.NeedsGradingCount = &count
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/courses/1/enrollments":
			_, _ = w.Write([]byte(`[]`))
		case "/api/v1/courses/1/assignments":
			_ = json.NewEncoder(w).Encode([]Assignment{assignment})
		case "/api/v1/courses/1/assignment_groups":
			_, _ = w.Write([]byte(`[]`))
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	report, err := s.PullWorkWithOptions(context.Background(), "TEST", "", PullWorkOptions{Session: true, List: true})
	if err != nil {
		t.Fatal(err)
	}
	if report.Workload == nil || report.Workload.State != "complete" || len(report.Workload.Courses) != 1 || report.Workload.Courses[0].FlaggedAssignments != 1 || report.Workload.Courses[0].CandidateCount != nil {
		t.Fatalf("bad workload: %+v", report.Workload)
	}
	if report.Requests != 3 {
		t.Fatalf("unexpected discovery requests: %d", report.Requests)
	}
	entries, err := os.ReadDir(s.Root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("list wrote local files: %v %v", entries, err)
	}
}

func TestListWorkloadRetainsCoursesOnFailure(t *testing.T) {
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/courses/1/enrollments", "/api/v1/courses/1/assignments", "/api/v1/courses/1/assignment_groups":
			_, _ = w.Write([]byte(`[]`))
		case "/api/v1/courses/2/enrollments":
			http.Error(w, "unavailable", http.StatusForbidden)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	s.Config.Courses = []domain.Course{{ID: 1, Nickname: "One", Current: true}, {ID: 2, Nickname: "Two", Current: true}, {ID: 3, Nickname: "Three", Current: true}}
	report, err := s.PullWorkWithOptions(context.Background(), "", "", PullWorkOptions{Session: true, List: true})
	if err == nil || report.Workload == nil || report.Workload.State != "partial" || len(report.Workload.Courses) != 3 {
		t.Fatalf("missing partial: %+v, %v", report.Workload, err)
	}
	c := report.Workload.Courses
	if c[0].State != "complete" || c[0].CandidateCount == nil || *c[0].CandidateCount != 0 || c[1].State != "unavailable" || c[2].State != "unavailable" {
		t.Fatalf("bad course states: %+v", c)
	}
}
