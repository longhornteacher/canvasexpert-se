package workflow

import (
	"canvasexpertse/internal/domain"
	"encoding/json"
	"strings"
	"testing"
)

func percent(v string) *domain.Decimal {
	d := domain.MustDecimal(v)
	return &d
}

func unsubmitted(user int64) Submission {
	var s Submission
	_ = json.Unmarshal([]byte(`{"id":40,"assignment_id":10,"attempt":null,"submitted_at":null,"score":null,"entered_score":null,"workflow_state":"unsubmitted","cached_due_date":"2026-10-01T12:00:00Z","missing":true,"user":{"id":5,"name":"Jordan Sample","short_name":"Jordan"}}`), &s)
	s.UserID, s.User.ID = user, user
	s.CachedDueDatePresent = true
	return s
}

func TestReportsStillSayNotTurnedInForTheMinimumGrade(t *testing.T) {
	a := noRubricAssignment()
	sub := unsubmitted(5)
	n := json.Number("4")
	sub.EnteredScore, sub.Score, sub.Missing = &n, &n, false
	item := ParentReportItem{AssignmentID: a.ID, Title: a.Name}
	if got := workDueRow(item, sub, a, false, percent("20")).Submission; got != "not_turned_in" {
		t.Fatalf("minimum grade on nothing turned in reads %q", got)
	}
	if got := workDueRow(item, sub, a, false, nil).Submission; got != "unknown" {
		t.Fatalf("without a minimum the grade reads %q, want unknown as before", got)
	}
	other := json.Number("9")
	sub.EnteredScore, sub.Score = &other, &other
	if got := workDueRow(item, sub, a, false, percent("20")).Submission; got != "unknown" {
		t.Fatalf("a different grade reads %q, want unknown", got)
	}
	status := "missing"
	sub.LatePolicyStatus = &status
	if got := workDueRow(item, sub, a, false, nil).Submission; got != "not_turned_in" {
		t.Fatalf("explicit Missing with a positive grade reads %q", got)
	}
}
func TestOldResultsRefuseAllIncompleteMarks(t *testing.T) {
	rows := []domain.StudentResult{
		{StudentRef: "s1", Operation: "grade", Grade: &domain.GradeOperation{HonestEffort: true}},
		{StudentRef: "s2", Operation: "comment-only", CommentOnly: &domain.CommentOnlyOperation{BlankWork: true, ItemScores: true}},
		{StudentRef: "s3", Operation: "not-turned-in", NotTurnedIn: &domain.NotTurnedInOperation{}},
	}
	err := domain.RetiredScoringRows(rows, func(ref string) string { return "alias-" + ref })
	for _, word := range []string{"alias-s1", "alias-s2", "alias-s3", "entered_grade", "fudge_points", "set_submission"} {
		if err == nil || !strings.Contains(err.Error(), word) {
			t.Fatalf("missing %s: %v", word, err)
		}
	}
	done := domain.ActionOutcome{Status: "succeeded"}
	rows[0].Grade.Outcomes = domain.ActionOutcomes{Grade: done, Comment: done, Late: done, Rubric: done}
	rows[1].CommentOnly.Outcome = done
	rows[1].CommentOnly.ItemScoresOutcome = done
	rows[2].NotTurnedIn.Outcome = done
	if err := domain.RetiredScoringRows(rows, nil); err != nil {
		t.Fatal(err)
	}
}
