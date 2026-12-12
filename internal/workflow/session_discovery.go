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

// sessionTimingCandidate reports live lateness for scoring discovery.
func (s *Service) sessionTimingCandidate(courseID, assignmentID int64, studentRef string, sub Submission) bool {
	return timingCandidate(sub)
}

func validateDateTime(value, label string) error {
	if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
		return fmt.Errorf("%s must be RFC3339: %w", label, err)
	}
	return nil
}
