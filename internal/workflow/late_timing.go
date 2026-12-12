package workflow

import (
	"context"
	"fmt"
	"strings"

	"canvasexpertse/internal/domain"
)

// timingMatches reports whether Canvas already carries the agent's late timing.
func timingMatches(sub Submission, t domain.LateTiming) bool {
	if !sub.LateKnown || !sub.SecondsLateKnown || !sub.LatePolicyStatusKnown {
		return false
	}
	if sub.LatePolicyStatus != nil && *sub.LatePolicyStatus != t.Status {
		return false
	}
	if t.Status == "none" {
		return !sub.Late
	}
	return sub.Late && sub.SecondsLate == t.SecondsLate
}

func timingMatchesBaseline(sub Submission, t *domain.ObservedTiming) bool {
	if t == nil || !t.StatusKnown || !t.LateKnown || !t.SecondsLateKnown || !sub.LateKnown || !sub.SecondsLateKnown || !sub.LatePolicyStatusKnown {
		return false
	}
	if sub.Late != t.Late || sub.SecondsLate != t.SecondsLate {
		return false
	}
	if t.LatePolicyStatus == nil {
		if sub.LatePolicyStatus != nil {
			return false
		}
	} else if sub.LatePolicyStatus == nil || *sub.LatePolicyStatus != *t.LatePolicyStatus {
		return false
	}
	if t.CustomStatusKnown {
		return hasCustomStatus(sub) == t.HasCustomStatus
	}
	return true
}

func timingMatchesBaselineFromWork(target, observed *domain.ObservedTiming) bool {
	if target == nil || observed == nil || !knownObservedTiming(target) || !knownObservedTiming(observed) {
		return false
	}
	if target.Late != observed.Late || target.SecondsLate != observed.SecondsLate {
		return false
	}
	if target.LatePolicyStatus == nil {
		if observed.LatePolicyStatus != nil {
			return false
		}
	} else if observed.LatePolicyStatus == nil || *target.LatePolicyStatus != *observed.LatePolicyStatus {
		return false
	}
	return !target.CustomStatusKnown || (observed.CustomStatusKnown && target.HasCustomStatus == observed.HasCustomStatus)
}

func knownObservedTiming(t *domain.ObservedTiming) bool {
	return t != nil && t.StatusKnown && t.LateKnown && t.SecondsLateKnown
}

func hasCustomStatus(sub Submission) bool {
	value := strings.TrimSpace(string(sub.CustomGradeStatusID))
	return value != "" && value != "null"
}

// postLate writes the lateness the agent worked out. The Engine only checks that
// the attempt and due date are still the ones the agent used.
func (s *Service) postLate(ctx context.Context, doc domain.ResultsDocument, userID int64, g *domain.GradeOperation, save func() error) error {
	return s.postLateTiming(ctx, doc.Assignment, userID, g.Attempt, g.LateTiming, &g.Outcomes.Late, save)
}

func (s *Service) postLateTiming(ctx context.Context, assignment domain.AssignmentSnapshot, userID int64, attempt domain.AttemptRef, target *domain.LateTiming, outcome *domain.ActionOutcome, save func() error) error {
	hold := func(message string) error { holdOutcome(outcome, message); return save() }
	if target == nil {
		return nil
	}
	live, e := GetSubmission(ctx, s.Client, assignment.CourseID, assignment.AssignmentID, userID)
	if e != nil {
		return hold(e.Error())
	}
	if live.UserID != userID || (live.AssignmentID != 0 && live.AssignmentID != assignment.AssignmentID) {
		return hold("live submission identity disagrees with the requested student and assignment")
	}
	if !sameAttempt(attempt, attemptRef(live)) {
		return hold("new submission before late timing adjustment")
	}
	if live.CachedDueDate == nil || !sameDate(live.CachedDueDate, &target.DueAt) {
		return hold("due date changed since the agent worked out lateness; redo timing")
	}
	if live.Excused || (live.AssignmentVisible != nil && !*live.AssignmentVisible) {
		return hold("submission is excused or the assignment is no longer visible; timing was left unchanged")
	}
	if target.Observed != nil && (!live.LateKnown || !live.SecondsLateKnown || !live.LatePolicyStatusKnown) {
		return hold("Canvas did not return the current lateness fields; timing was left unchanged")
	}
	if timingMatches(live, *target) {
		*outcome = domain.ActionOutcome{Status: "preserved", Message: "requested lateness timing is present"}
		return save()
	}
	if hasCustomStatus(live) {
		return hold("Canvas has a custom grading status; to replace it, use set_submission, whose preview flags it")
	}
	if target.Observed != nil && !timingMatchesBaseline(live, target.Observed) {
		return hold("Canvas timing changed since it was pulled; refresh the timing baseline before adjusting it")
	}
	if ambiguous(*outcome) {
		outcome.Status = "uncertain"
		outcome.Message = "late timing completion remains uncertain; different live timing is not proof of failure"
		return save()
	}
	if reason := s.scoringLockHold(assignment.CourseID, assignment.AssignmentID, userID, attempt.Attempt); reason != "" {
		return hold(reason)
	}
	return s.writeLateTiming(ctx, assignment, userID, target, outcome, save)
}

// Callers have checked the full action audience and timing evidence. Shared
// actions must reconcile all members before reaching this single-route write.
func (s *Service) writeLateTiming(ctx context.Context, assignment domain.AssignmentSnapshot, userID int64, target *domain.LateTiming, outcome *domain.ActionOutcome, save func() error) error {
	*outcome = domain.ActionOutcome{Status: "pending"}
	if e := save(); e != nil {
		return e
	}
	fields := map[string]any{"late_policy_status": target.Status}
	if target.Status == "late" {
		fields["seconds_late_override"] = target.SecondsLate
	}
	e := s.Client.WriteAccepted(ctx, "PUT", fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions/%d", assignment.CourseID, assignment.AssignmentID, userID), map[string]any{"submission": fields}, nil)
	if e != nil {
		*outcome = failedOutcome(e)
	} else {
		*outcome = domain.ActionOutcome{Status: "succeeded"}
	}
	return save()
}
