package workflow

import "canvasexpertse/internal/workspace"

const scoringLockedReason = "scoring locked by teacher"

func (s *Service) scoringLock(courseID, assignmentID, userID int64, attempt int) (bool, error) {
	locks, err := workspace.ReadScoringLocks(s.Root)
	if err != nil {
		return false, err
	}
	return locks.Match(s.Client.Origin(), courseID, assignmentID, userID, attempt), nil
}

func (s *Service) scoringLockHold(courseID, assignmentID, userID int64, attempt int) string {
	locked, err := s.scoringLock(courseID, assignmentID, userID, attempt)
	if err != nil {
		return "scoring locks could not be checked: " + err.Error()
	}
	if locked {
		return scoringLockedReason
	}
	return ""
}
