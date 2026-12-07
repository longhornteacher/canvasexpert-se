package workflow

import "testing"

// A New Quiz accepts the same lateness write as an ordinary assignment, so
// the timing-only hold must not refuse it; Classic quizzes stay refused.
func TestLateTimingHoldAllowsNewQuizButNotClassicQuiz(t *testing.T) {
	newQuiz := Assignment{NewQuiz: true, SubmissionTypes: []string{"external_tool"}}
	if reason := lateTimingAssignmentHold(newQuiz, false); reason != "" {
		t.Fatalf("New Quiz held for timing-only action: %s", reason)
	}
	classic := Assignment{SubmissionTypes: []string{"online_quiz"}}
	if reason := lateTimingAssignmentHold(classic, false); reason == "" {
		t.Fatal("Classic quiz was not held for timing-only action")
	}
}
