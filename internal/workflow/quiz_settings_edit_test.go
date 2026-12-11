package workflow

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

func TestQuizSettingsAccessCodeIsPrivateAndRequiredFlagIsConfirmed(t *testing.T) {
	for _, masked := range []bool{false, true} {
		f := newContentEditFixture()
		f.maskCode = masked
		settings := oneAttemptSettings()
		settings["require_student_access_code"] = false
		settings["student_access_code"] = "old-password"
		f.quiz["quiz_settings"] = settings
		s, _ := workflowFixture(t, f.handler(t))
		path, d := pullContentEdit(t, s)
		raw, err := os.ReadFile(path)
		observed := d.Observed.Fields["quiz_settings"].(map[string]any)
		if err != nil || strings.Contains(string(raw), "old-password") || observed["access_code_set"] != true || observed["require_student_access_code"] != false {
			t.Fatal("pulled code or lost its presence and required flag")
		}
		r := pushSettings(t, s, path, d, map[string]any{"require_student_access_code": true, "access_code": "new-password"})
		if r.Status != "completed" || len(f.patches) != 1 || strings.Contains(fmt.Sprint(r), "new-password") {
			t.Fatal("access code edit failed or exposed the code")
		}
		body := f.patches[0]["quiz"].(map[string]any)["quiz_settings"].(map[string]any)
		if len(body) != 2 || body["require_student_access_code"] != true || body["student_access_code"] != "new-password" {
			t.Fatal("wrong access code fields")
		}
		if masked != strings.Contains(r.Actions[0].Outcome.Message, "access code sent; Canvas does not show it back") {
			t.Fatal("outcome misreported masked readback")
		}
	}
}

func oneAttemptSettings() map[string]any {
	return map[string]any{
		"shuffle_answers": false, "shuffle_questions": false, "has_time_limit": false, "session_time_limit_in_seconds": 0,
		"one_at_a_time_type": "none", "allow_backtracking": true, "calculator_type": "none",
		"multiple_attempts": map[string]any{"multiple_attempts_enabled": false, "attempt_limit": true, "max_attempts": 1, "score_to_keep": "latest", "cooling_period": false, "cooling_period_seconds": nil, "build_on_last_attempt": false},
	}
}

func pushSettings(t *testing.T, s *Service, path string, d domain.NewQuizEditDocument, settings map[string]any) QuizEditReport {
	t.Helper()
	d.Changes = map[string]any{"settings": settings}
	if err := workspace.WriteDocument(path, &d, ""); err != nil {
		t.Fatal(err)
	}
	r, err := s.PushQuizEdit(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestQuizSettingsEditRaisesAttemptsAndKeepsOtherSettings(t *testing.T) {
	f := newContentEditFixture()
	f.quiz["quiz_settings"] = oneAttemptSettings()
	s, _ := workflowFixture(t, f.handler(t))
	path, d := pullContentEdit(t, s)
	if _, ok := d.Observed.Fields["quiz_settings"].(map[string]any); !ok {
		t.Fatalf("pull should record the quiz settings baseline: %#v", d.Observed.Fields)
	}
	r := pushSettings(t, s, path, d, map[string]any{"allowed_attempts": 4, "score_to_keep": "highest", "time_limit_minutes": 30})
	if r.Status != "completed" || len(f.patches) != 1 || r.Actions[0].Outcome.Status != "succeeded" {
		t.Fatalf("report=%+v patches=%v", r, f.patches)
	}
	sent := f.patches[0]["quiz"].(map[string]any)["quiz_settings"].(map[string]any)
	multi := sent["multiple_attempts"].(map[string]any)
	if multi["multiple_attempts_enabled"] != true || multi["attempt_limit"] != true || multi["max_attempts"] != float64(4) || multi["score_to_keep"] != "highest" || multi["cooling_period"] != false {
		t.Fatalf("multiple_attempts should be the live object with the changes: %#v", multi)
	}
	if sent["has_time_limit"] != true || sent["session_time_limit_in_seconds"] != float64(1800) || len(sent) != 3 {
		t.Fatalf("only the changed settings should be sent: %#v", sent)
	}
	if _, touched := sent["shuffle_answers"]; touched {
		t.Fatalf("untouched setting written: %#v", sent)
	}
	// A rerun finds the settings in place and sends nothing.
	r, err := s.PushQuizEdit(context.Background(), path)
	if err != nil || len(f.patches) != 1 || r.Actions[0].Outcome.Status != "preserved" {
		t.Fatalf("rerun: %+v patches=%d err=%v", r, len(f.patches), err)
	}
}

func TestQuizSettingsEditHoldsWhenTheSettingChangedInCanvas(t *testing.T) {
	f := newContentEditFixture()
	f.quiz["quiz_settings"] = oneAttemptSettings()
	s, _ := workflowFixture(t, f.handler(t))
	path, d := pullContentEdit(t, s)
	f.quiz["quiz_settings"].(map[string]any)["multiple_attempts"].(map[string]any)["max_attempts"] = 2
	f.quiz["quiz_settings"].(map[string]any)["multiple_attempts"].(map[string]any)["multiple_attempts_enabled"] = true
	r := pushSettings(t, s, path, d, map[string]any{"allowed_attempts": 4})
	if len(f.patches) != 0 || r.Actions[0].Outcome.Status != "held" || !strings.Contains(r.Actions[0].Outcome.Message, "changed in Canvas") {
		t.Fatalf("expected a conflict hold: %+v patches=%v", r, f.patches)
	}
}

func TestQuizSettingsEditIsUncertainWhenCanvasDoesNotShowIt(t *testing.T) {
	f := newContentEditFixture()
	f.quiz["quiz_settings"] = oneAttemptSettings()
	f.ignoreSettings = true
	s, _ := workflowFixture(t, f.handler(t))
	path, d := pullContentEdit(t, s)
	r := pushSettings(t, s, path, d, map[string]any{"shuffle_questions": true})
	if len(f.patches) != 1 || r.Actions[0].Outcome.Status != "uncertain" || !strings.Contains(r.Actions[0].Outcome.Message, "shuffle_questions") {
		t.Fatalf("expected an uncertain readback: %+v", r)
	}
}

func TestQuizSettingsEditRejectsUnsupportedOrContradictorySettings(t *testing.T) {
	for _, settings := range []map[string]any{
		{"access_code": 123},
		{"allowed_attempts": 0},
		{"allow_multiple_attempts": false, "allowed_attempts": 3},
		{"allow_multiple_attempts": true, "allowed_attempts": 1},
		{"score_to_keep": "best"},
		{"time_limit_minutes": -5},
	} {
		d := domain.NewQuizEditDocument{Schema: 1, Kind: "new-quiz-edit", Course: "TEST", Instance: "https://canvas.example", CourseID: 1, AssignmentID: 10,
			Observed: domain.NewQuizEditSnapshot{Instance: "https://canvas.example", CourseID: 1, AssignmentID: 10}, Changes: map[string]any{"settings": settings}}
		if err := d.Validate(); err == nil {
			t.Errorf("settings %v should be rejected", settings)
		}
	}
}
