package workflow

import (
	"fmt"
	"time"

	"canvasexpertse/internal/workspace"
)

func studentRefByCanvasID(students *workspace.StudentStore, instance string, userID int64) string {
	for _, student := range students.Rows {
		if student.Instance == instance && student.UserID == userID {
			return student.Ref
		}
	}
	return ""
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// sessionTimingCandidate includes ordinary live late signals and accepted CE
// `none` results whose calendar/due inputs may now produce a different answer.
// Teacher-owned explicit statuses without matching CE provenance stay out.
func (s *Service) sessionTimingCandidate(courseID, assignmentID int64, studentRef string, sub Submission) bool {
	if timingCandidate(sub) {
		return true
	}
	if studentRef == "" || sub.Late || !sub.LatePolicyStatusKnown || sub.LatePolicyStatus == nil || *sub.LatePolicyStatus != "none" || hasCustomGradeStatus(sub) {
		return false
	}
	return s.acceptedTimingRecordExists(courseID, assignmentID, studentRef, attemptRef(sub))
}

func validateDateTime(value, label string) error {
	if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
		return fmt.Errorf("%s must be RFC3339: %w", label, err)
	}
	return nil
}
