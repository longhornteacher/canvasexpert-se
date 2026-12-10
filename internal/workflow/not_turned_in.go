package workflow

import (
	"context"
	"fmt"
	"strings"
	"time"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

// Work not turned in: with a course minimum_grade, the pull records each
// assigned student whose own due date has passed with no submission and no
// grade, and a not-turned-in results row enters that minimum on the teacher's
// go-ahead. The Engine never changes course settings; when Canvas's own
// missing-submission policy is on, Canvas already grades this work and the
// Engine enters nothing.

// notTurnedInReason says why a student with no submission is not recorded,
// or "" when the minimum may be entered. now is compared with the student's
// own due date, which includes personal dates.
func notTurnedInReason(sub Submission, a Assignment, now time.Time) string {
	if sub.Excused {
		return "excused"
	}
	if sub.AssignmentVisible != nil && !*sub.AssignmentVisible {
		return "not assigned to this student"
	}
	if sub.SubmittedAt != nil || sub.Attempt >= 1 {
		return "has a submission"
	}
	if sub.Score != nil || sub.EnteredScore != nil || (sub.Grade != nil && *sub.Grade != "") {
		return "already has a grade; left as it is"
	}
	due, known := submissionEffectiveDue(sub, a)
	if !known || due == "" {
		return "no due date; enter a grade yourself if one is owed"
	}
	t, err := time.Parse(time.RFC3339, due)
	if err != nil {
		return "due date unreadable"
	}
	if !t.Before(now) {
		return "not due yet"
	}
	return ""
}

// notTurnedInStudent gives the saved student for a submission with nothing
// turned in. With the user in the read it is added or updated as any pulled
// student is; without it only a student already saved is used, so a name is
// never blanked.
func notTurnedInStudent(store *workspace.StudentStore, instance string, sub Submission) (workspace.Student, bool, error) {
	if sub.User.Name != "" {
		st, err := store.Upsert(instance, sub.UserID, sub.User.Name, sub.User.ShortName, sub.User.SISID, sub.User.Login)
		return st, err == nil, err
	}
	for _, st := range store.Rows {
		if st.Instance == instance && st.UserID == sub.UserID {
			return st, true, nil
		}
	}
	return workspace.Student{}, false, nil
}

// minimumGradeOnly reports a grade on work with no submission that equals the
// course's minimum grade: the policy grade the Engine enters for work not
// turned in, which reports still count as not turned in.
func minimumGradeOnly(sub Submission, a Assignment, minimum *domain.Decimal) bool {
	if minimum == nil || sub.SubmittedAt != nil || sub.Attempt >= 1 || sub.EnteredScore == nil {
		return false
	}
	points, err := domain.ParseDecimal(a.Points.String())
	entered := decimalPointer(sub.EnteredScore)
	if err != nil || entered == nil || points.Sign() <= 0 {
		return false
	}
	return entered.Cmp(domain.MinimumPoints(points, *minimum)) == 0
}

// missingPolicyHold is the reason not to enter minimums in a course, or "".
func (s *Service) missingPolicyHold(ctx context.Context, courseID int64) string {
	p := s.courseLatePolicy(ctx, courseID)
	if !p.Known {
		return "Canvas's late policy could not be read, so it is unknown whether Canvas already grades missing work"
	}
	if p.MissingEnabled {
		return fmt.Sprintf("Canvas's own missing-submission grade is on in this course (%s%% deducted), so Canvas already grades work not turned in", trimZeros(fmt.Sprintf("%.2f", p.MissingDeduction)))
	}
	return ""
}

// postNotTurnedIn enters the course minimum for one student after checking
// live Canvas still shows no submission, no grade and a past due date.
func (s *Service) postNotTurnedIn(ctx context.Context, doc *domain.ResultsDocument, r *domain.StudentResult, source postSource, live Submission, liveAssignment Assignment, save func() error) error {
	n := r.NotTurnedIn
	o := &n.Outcome
	minimum := s.gradeMinimums(doc.Assignment.CourseID).Blank
	if minimum == nil {
		holdOutcome(o, "this course has no minimum grade; set it in Courses")
		return save()
	}
	if !doc.Assignment.Points.IsSet() || doc.Assignment.Points.Sign() <= 0 {
		holdOutcome(o, "the assignment has no points to take a percent of")
		return save()
	}
	entered := domain.MinimumPoints(doc.Assignment.Points, *minimum)
	if ambiguous(*o) {
		if d := decimalPointer(live.EnteredScore); d != nil && d.Cmp(entered) == 0 && live.SubmittedAt == nil {
			*o = domain.ActionOutcome{Status: "preserved", Message: "the minimum grade is present"}
			n.Entered = entered.String()
		} else {
			o.Status, o.Message = "uncertain", "the minimum grade write remains uncertain; check the gradebook before repeating it"
		}
		return save()
	}
	if reason := notTurnedInReason(live, liveAssignment, time.Now()); reason != "" {
		holdOutcome(o, "not entered: "+reason)
		return save()
	}
	if hold := s.missingPolicyHold(ctx, doc.Assignment.CourseID); hold != "" {
		holdOutcome(o, hold)
		return save()
	}
	*o = domain.ActionOutcome{Status: "pending"}
	n.Entered = entered.String()
	if err := save(); err != nil {
		return err
	}
	fields := map[string]any{"submission": map[string]any{"posted_grade": entered.String()}}
	if text := strings.TrimSpace(workspace.ReplaceStudentName(n.Feedback, source.student)); text != "" {
		comment := map[string]any{"text_comment": text}
		if s.privateGroupComments {
			comment["group_comment"] = false
		}
		fields["comment"] = comment
	}
	if err := s.Client.Write(ctx, "PUT", submissionPath(*doc, source.student.UserID), fields, nil); err != nil {
		*o = failedOutcome(err)
		return save()
	}
	*o = domain.ActionOutcome{Status: "succeeded", PostedText: strings.TrimSpace(workspace.ReplaceStudentName(n.Feedback, source.student))}
	return save()
}
