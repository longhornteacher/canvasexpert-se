package workflow

import "canvasexpertse/internal/workspace"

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
