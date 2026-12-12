package workflow

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

func TestSetQuizResultCombinesChangesAndPreservesOtherItems(t *testing.T) {
	f := newFudgeFixture(t, "2")
	empty := ""
	in := SetQuizResultInput{
		Course: "TEST", AssignmentID: 10, Preview: true,
		Rows: []QuizResultRow{{Student: f.ref(t, 5), FudgePoints: "0", Items: []QuizItemChange{{ItemID: "8001", Points: "14", Comment: &empty}}}},
	}
	report, err := f.s.SetQuizResult(context.Background(), in)
	if err != nil || len(f.posts) != 0 || report.Rows[0].Status != "change" || report.Rows[0].Current["version"] != "900" {
		t.Fatalf("preview: err=%v posts=%d rows=%+v", err, len(f.posts), report.Rows)
	}
	in.Preview = false
	report, err = f.s.SetQuizResult(context.Background(), in)
	if err != nil || len(f.posts) != 1 || report.Rows[0].Status != "changed" || report.Rows[0].Observed["gradebook_score"] != "15" {
		t.Fatalf("apply: err=%v posts=%d rows=%+v", err, len(f.posts), report.Rows)
	}
	body := f.posts[0]
	results := body["results"].([]any)
	first, second := results[0].(map[string]any), results[1].(map[string]any)
	if body["fudge_points"] != nil || first["score"] != json.Number("14") || second["score"] != json.Number("5.0") {
		t.Fatalf("incorrect combined save: %#v", body)
	}
	if first["feedback"].(map[string]any)["graderFeedback"].(map[string]any)["content"] != "" {
		t.Fatalf("explicit empty comment did not clear feedback: %#v", first)
	}
	in.Rows[0].ExpectedVersion = "900"
	report, err = f.s.SetQuizResult(context.Background(), in)
	if err != nil || len(f.posts) != 1 || report.Rows[0].Status != "nothing" {
		t.Fatalf("rerun with original version: err=%v posts=%d rows=%+v", err, len(f.posts), report.Rows)
	}
}

func TestSetQuizResultPreservesOmittedCommentAndRejectsStaleRows(t *testing.T) {
	f := newFudgeFixture(t, "2")
	ref := f.ref(t, 5)
	in := SetQuizResultInput{Course: "TEST", AssignmentID: 10, Rows: []QuizResultRow{{Student: ref, ExpectedVersion: "899", Items: []QuizItemChange{{ItemID: "8001", Points: "14"}}}}}
	report, err := f.s.SetQuizResult(context.Background(), in)
	if err != nil || report.Rows[0].Status != "held" || len(f.posts) != 0 {
		t.Fatalf("stale: err=%v rows=%+v posts=%d", err, report.Rows, len(f.posts))
	}
	in.Rows[0].ExpectedVersion = "900"
	report, err = f.s.SetQuizResult(context.Background(), in)
	if err != nil || report.Rows[0].Status != "changed" || len(f.posts) != 1 {
		t.Fatalf("apply: err=%v rows=%+v posts=%d", err, report.Rows, len(f.posts))
	}
	first := f.posts[0]["results"].([]any)[0].(map[string]any)
	if first["feedback"].(map[string]any)["graderFeedback"].(map[string]any)["content"] != "<p>Kept.</p>" {
		t.Fatalf("omitted comment was changed: %#v", first)
	}
}

func TestSetQuizResultIdentityBeforeNothingAndNothingBeforeVersion(t *testing.T) {
	f := newFudgeFixture(t, "2")
	ref := f.ref(t, 5)
	attempt := 1
	in := SetQuizResultInput{Course: "TEST", AssignmentID: 10, Rows: []QuizResultRow{{Student: ref, Attempt: &attempt, ExpectedVersion: "899", FudgePoints: "2"}}}
	report, err := f.s.SetQuizResult(context.Background(), in)
	if err != nil || report.Rows[0].Status != "held" {
		t.Fatalf("wrong attempt: err=%v rows=%+v", err, report.Rows)
	}
	in.Rows[0].Attempt = nil
	report, err = f.s.SetQuizResult(context.Background(), in)
	if err != nil || report.Rows[0].Status != "nothing" || len(f.posts) != 0 {
		t.Fatalf("already done: err=%v rows=%+v posts=%d", err, report.Rows, len(f.posts))
	}
}

func TestSetQuizResultHoldsAllDuplicateStudentsAndUnknownItems(t *testing.T) {
	f := newFudgeFixture(t, "2")
	ref := f.ref(t, 5)
	in := SetQuizResultInput{Course: "TEST", AssignmentID: 10, Rows: []QuizResultRow{{Student: ref, FudgePoints: "3"}, {Student: "5", FudgePoints: "3"}}}
	report, err := f.s.SetQuizResult(context.Background(), in)
	if err != nil || report.Counts["held"] != 2 || len(f.posts) != 0 {
		t.Fatalf("duplicates: err=%v rows=%+v posts=%d", err, report.Rows, len(f.posts))
	}

	in.Rows = []QuizResultRow{{Student: ref, Items: []QuizItemChange{{ItemID: "missing", Points: "1"}}}}
	report, err = f.s.SetQuizResult(context.Background(), in)
	if err != nil || report.Counts["held"] != 1 || len(f.posts) != 0 {
		t.Fatalf("missing item: err=%v rows=%+v posts=%d", err, report.Rows, len(f.posts))
	}
}

func TestSetQuizResultLockedStudentStillWrites(t *testing.T) {
	f := newFudgeFixture(t, "2")
	if err := workspace.SaveScoringLock(f.s.Root, workspace.ScoringLock{
		ScoringLockKey: workspace.ScoringLockKey{Origin: f.s.Client.Origin(), CourseID: 1, AssignmentID: 10, UserID: 5},
		Points:         domain.MustDecimal("12"), Maximum: domain.MustDecimal("20"),
	}); err != nil {
		t.Fatal(err)
	}
	in := SetQuizResultInput{Course: "TEST", AssignmentID: 10, Rows: []QuizResultRow{{Student: f.ref(t, 5), FudgePoints: "3"}}}
	report, err := f.s.SetQuizResult(context.Background(), in)
	if err != nil || len(f.posts) != 1 || report.Rows[0].Status != "changed" || !slices.Contains(report.Rows[0].Flags, "locked") {
		t.Fatalf("locked write: err=%v rows=%+v posts=%d", err, report.Rows, len(f.posts))
	}
}

func TestSetQuizResultReportsDifferentScalesWithoutRealNames(t *testing.T) {
	f := newFudgeFixture(t, "2")
	f.quizPossible = "40"
	f.s.Config.Aliases = false
	in := SetQuizResultInput{Course: "TEST", AssignmentID: 10, Preview: true, Rows: []QuizResultRow{{Student: f.ref(t, 5), FudgePoints: "3"}}}
	report, err := f.s.SetQuizResult(context.Background(), in)
	row := report.Rows[0]
	if err != nil || row.Status != "change" || !slices.Contains(row.Flags, "scales_differ") || row.Current["quiz_points_possible"] != "40" || row.Current["assignment_points_possible"] != "20" {
		t.Fatalf("different scales: err=%v row=%+v", err, row)
	}
	if row.Alias == "" || row.Alias == "Student 5" {
		t.Fatalf("report exposed a real name instead of the saved alias: %+v", row)
	}
}

func TestSetQuizResultFudgeOnlyHoldsOnConflictingItemAttempt(t *testing.T) {
	f := newFudgeFixture(t, "2")
	f.secondAttempt = 3
	in := SetQuizResultInput{Course: "TEST", AssignmentID: 10, Rows: []QuizResultRow{{Student: f.ref(t, 5), FudgePoints: "4"}}}
	report, err := f.s.SetQuizResult(context.Background(), in)
	if err != nil || report.Rows[0].Status != "held" || len(f.posts) != 0 {
		t.Fatalf("conflicting attempt: err=%v rows=%+v posts=%d", err, report.Rows, len(f.posts))
	}
	f.secondAttempt = 0
	report, err = f.s.SetQuizResult(context.Background(), in)
	if err != nil || report.Rows[0].Status != "changed" || len(f.posts) != 1 {
		t.Fatalf("fudge-only: err=%v rows=%+v posts=%d", err, report.Rows, len(f.posts))
	}
}

func TestSetQuizResultTreatsUngradedAndZeroDifferently(t *testing.T) {
	f := newFudgeFixture(t, "2")
	in := SetQuizResultInput{Course: "TEST", AssignmentID: 10, Preview: true, Rows: []QuizResultRow{{Student: f.ref(t, 5), Items: []QuizItemChange{{ItemID: "8001", Points: "0"}}}}}
	for score, want := range map[string]string{"null": "change", "0": "nothing"} {
		f.itemScore = score
		report, err := f.s.SetQuizResult(context.Background(), in)
		if err != nil || report.Rows[0].Status != want {
			t.Fatalf("item score %s: err=%v rows=%+v", score, err, report.Rows)
		}
	}
}

func TestSetQuizResultSendsExplainingCommentOnceAfterTheSave(t *testing.T) {
	f := newFudgeFixture(t, "2")
	note := "Retake credit: fudge points 2 to 4."
	in := SetQuizResultInput{Course: "TEST", AssignmentID: 10, Preview: true,
		Rows: []QuizResultRow{{Student: f.ref(t, 5), FudgePoints: "4", Comment: note}}}
	report, err := f.s.SetQuizResult(context.Background(), in)
	if err != nil || report.Rows[0].Status != "change" || report.Rows[0].Requested["comment"] != note || len(f.comments) != 0 {
		t.Fatalf("preview: err=%v rows=%+v comments=%d", err, report.Rows, len(f.comments))
	}
	// A refused comment after a saved result is reported; a rerun sends only the comment.
	in.Preview, f.failComment = false, true
	report, err = f.s.SetQuizResult(context.Background(), in)
	if err != nil || len(f.posts) != 1 || report.Rows[0].Status != "held" || len(f.comments) != 0 {
		t.Fatalf("refused comment: err=%v posts=%d rows=%+v", err, len(f.posts), report.Rows)
	}
	report, err = f.s.SetQuizResult(context.Background(), in)
	if err != nil || len(f.posts) != 1 || report.Rows[0].Status != "changed" || len(f.comments) != 1 || f.comments[0].Comment != note || f.comments[0].Attempt == nil {
		t.Fatalf("comment resume: err=%v posts=%d rows=%+v comments=%+v", err, len(f.posts), report.Rows, f.comments)
	}
	report, err = f.s.SetQuizResult(context.Background(), in)
	if err != nil || len(f.posts) != 1 || report.Rows[0].Status != "nothing" || len(f.comments) != 1 {
		t.Fatalf("rerun: err=%v posts=%d rows=%+v comments=%d", err, len(f.posts), report.Rows, len(f.comments))
	}
	// The next adjustment adds its own explanation, keeping the chain.
	in.Rows[0].FudgePoints, in.Rows[0].Comment = "3", "Corrected: fudge points 4 to 3."
	report, err = f.s.SetQuizResult(context.Background(), in)
	if err != nil || len(f.posts) != 2 || report.Rows[0].Status != "changed" || len(f.comments) != 2 {
		t.Fatalf("second adjustment: err=%v posts=%d rows=%+v comments=%d", err, len(f.posts), report.Rows, len(f.comments))
	}
}
