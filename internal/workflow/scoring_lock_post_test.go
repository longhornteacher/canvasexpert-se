package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

func TestSavedGradesSkipLockedRowsAndPostIndependentStudent(t *testing.T) {
	writes := 0
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/submissions/") {
			if !strings.HasSuffix(r.URL.Path, "/7") {
				t.Errorf("locked student reached Canvas: %s %s", r.Method, r.URL.Path)
			}
			if r.Method == http.MethodPut {
				writes++
			}
			_ = json.NewEncoder(w).Encode(fixtureSubmission(7))
			return
		}
		_ = json.NewEncoder(w).Encode(fixtureAssignment())
	})
	path := scoringFiles(t, s, 5, 6, 7)
	for i, points := range []string{"7.5", "0"} {
		lock := workspace.ScoringLock{ScoringLockKey: workspace.ScoringLockKey{Origin: s.Client.Origin(), CourseID: 1, AssignmentID: 10, UserID: int64(5 + i)}, Points: domain.MustDecimal(points), Maximum: domain.MustDecimal("20")}
		if err := workspace.SaveScoringLock(s.Root, lock); err != nil {
			t.Fatal(err)
		}
	}
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Students) != 3 || report.Students[0].Status != "held" || report.Students[1].Status != "held" || report.Students[2].Status != "completed" || writes != 2 {
		t.Fatalf("unexpected results %+v, %d writes", report.Students, writes)
	}
}

func TestSavedNewQuizResultsCannotWriteThroughScoringLock(t *testing.T) {
	fixtureHonest = true
	s, path, posts, comments, _, _ := itemScoreFixture(t, "15", false, "Reviewed before the teacher locked it.")
	withFloor(s, "90")
	key := workspace.ScoringLockKey{Origin: s.Client.Origin(), CourseID: 1, AssignmentID: 10, UserID: 5}
	if err := workspace.SaveScoringLock(s.Root, workspace.ScoringLock{ScoringLockKey: key, Points: domain.MustDecimal("0"), Maximum: domain.MustDecimal("20")}); err != nil {
		t.Fatal(err)
	}
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 0 || *comments != 0 || len(report.Students) != 1 || report.Students[0].Status != "held" || !strings.Contains(report.Students[0].Message, scoringLockedReason) {
		t.Fatalf("saved result was not held: %+v, item writes %d, comments %d", report.Students, *posts, *comments)
	}
	if err := workspace.ReopenScoringLock(s.Root, key); err != nil {
		t.Fatal(err)
	}
	report, err = s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 1 || *comments != 1 || report.Students[0].Status != "completed" {
		t.Fatalf("reopened result did not post: %+v, item writes %d, comments %d", report.Students, *posts, *comments)
	}
}

func TestPostingChecksNewLockBetweenGradeAndFeedback(t *testing.T) {
	var lock func() error
	writes := 0
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !strings.Contains(r.URL.Path, "/submissions/") {
			_ = json.NewEncoder(w).Encode(fixtureAssignment())
			return
		}
		if r.Method == http.MethodPut {
			writes++
			if err := lock(); err != nil {
				t.Error(err)
			}
		}
		_ = json.NewEncoder(w).Encode(fixtureSubmission(5))
	})
	lock = func() error {
		key := workspace.ScoringLockKey{Origin: s.Client.Origin(), CourseID: 1, AssignmentID: 10, UserID: 5}
		return workspace.SaveScoringLock(s.Root, workspace.ScoringLock{ScoringLockKey: key, Points: domain.MustDecimal("12"), Maximum: domain.MustDecimal("20")})
	}
	report, err := s.Post(context.Background(), scoringFiles(t, s, 5))
	if err != nil {
		t.Fatal(err)
	}
	out := report.Students[0].Outcomes
	if writes != 1 || out.Grade.Status != "succeeded" || out.Comment.Status != "held" || out.Comment.Message != scoringLockedReason {
		t.Fatalf("expected only the grade write with feedback held, got %+v, %d writes", out, writes)
	}
}
