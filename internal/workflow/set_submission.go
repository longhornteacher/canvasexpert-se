package workflow

import (
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"

	"canvasexpertse/internal/domain"
)

type SetSubmissionInput struct {
	Course       string          `json:"course"`
	AssignmentID int64           `json:"assignment_id"`
	Rows         []SubmissionRow `json:"rows"`
	Preview      bool            `json:"preview,omitempty"`
}

type SubmissionRow struct {
	Student        string              `json:"student,omitempty"`
	Group          string              `json:"group,omitempty"`
	Grade          string              `json:"grade,omitempty"`
	DaysLate       string              `json:"days_late,omitempty"`
	SecondsLate    *int64              `json:"seconds_late,omitempty"`
	Excused        *bool               `json:"excused,omitempty"`
	Missing        bool                `json:"missing,omitempty"`
	Comment        string              `json:"comment,omitempty"`
	CommentAttempt *int                `json:"comment_attempt,omitempty"`
	Expected       *SubmissionExpected `json:"expected,omitempty"`
}

type SubmissionExpected struct {
	Attempt          *int   `json:"attempt,omitempty"`
	EnteredScore     string `json:"entered_score,omitempty"`
	DueAt            string `json:"due_at,omitempty"`
	SecondsLate      *int64 `json:"seconds_late,omitempty"`
	LatePolicyStatus string `json:"late_policy_status,omitempty"`
	Unsubmitted      bool   `json:"unsubmitted,omitempty"`
	Ungraded         bool   `json:"ungraded,omitempty"`
}

type submissionChanges struct {
	submission   map[string]any
	comment      map[string]any
	preferPoints bool
}

func planSubmissionChanges(row *DirectRow, input SubmissionRow, sub Submission, assignment Assignment, seconds *int64, teacherID int64) (submissionChanges, string) {
	changes := submissionChanges{submission: map[string]any{}, comment: map[string]any{}}
	row.Current, row.Requested = map[string]any{}, map[string]any{}
	if input.Expected != nil && input.Expected.Attempt != nil && *input.Expected.Attempt != sub.Attempt {
		return changes, fmt.Sprintf("attempt is now %d, not %d", sub.Attempt, *input.Expected.Attempt)
	}
	if sub.Excused {
		row.Flags = appendUniqueFlag(row.Flags, "excused")
	}
	if input.Grade != "" {
		if assignment.NewQuiz {
			return changes, "a typed grade does not change a New Quiz result; use set_quiz_result"
		}
		if assignment.GradingType == "not_graded" {
			return changes, "this assignment is not graded"
		}
		grade := strings.TrimSpace(input.Grade)
		if grade == "" {
			return changes, "grade cannot be blank"
		}
		row.Requested["grade"] = input.Grade
		row.Current["entered_grade"] = sub.EnteredGrade
		row.Current["entered_score"] = sub.EnteredScore
		possible, possibleErr := domain.ParseDecimal(assignment.Points.String())
		var points *big.Rat
		var computable bool
		if numeric, err := domain.ParseDecimal(grade); err == nil {
			points, computable = numeric.Rat(), true
			changes.preferPoints = true
		} else if possibleErr == nil {
			points, computable = submissionGradePoints(grade, possible)
		}
		if !computable && possibleErr != nil && (strings.HasSuffix(grade, "%") || strings.EqualFold(grade, "complete") || strings.EqualFold(grade, "incomplete")) {
			return changes, "Canvas did not report readable points possible"
		}
		already := false
		if computable {
			row.Requested["points"] = trimZeros(points.FloatString(256))
			if sub.EnteredScore != nil {
				if current, err := domain.ParseDecimal(sub.EnteredScore.String()); err == nil {
					already = current.Rat().Cmp(points) == 0
					if points.Cmp(current.Rat()) < 0 {
						row.Flags = appendUniqueFlag(row.Flags, "lowers_grade")
					}
				}
			}
			if possibleErr == nil && points.Cmp(possible.Rat()) > 0 {
				row.Flags = appendUniqueFlag(row.Flags, "above_points_possible")
			}
		} else {
			row.Requested["note"] = "Canvas computes the score from the grading scheme"
			already = sub.EnteredGrade != nil && *sub.EnteredGrade == grade
		}
		if !already || sub.Excused {
			changes.submission["posted_grade"] = input.Grade
			if sub.Excused {
				row.Flags = appendUniqueFlag(row.Flags, "unexcuses")
			}
		}
	}
	if seconds != nil {
		current, already, automatic, reason := submissionLateState(sub, *seconds)
		if reason != "" {
			return changes, reason
		}
		row.Current["seconds_late"], row.Requested["seconds_late"] = current, *seconds
		if automatic {
			row.Flags = appendUniqueFlag(row.Flags, "automatic_late")
		}
		if !already {
			changes.submission["late_policy_status"] = "none"
			if *seconds > 0 {
				changes.submission["late_policy_status"] = "late"
				changes.submission["seconds_late_override"] = *seconds
			}
			if hasCustomStatus(sub) {
				row.Flags = appendUniqueFlag(row.Flags, "replaces_custom_status")
			}
		}
	}
	if input.Missing {
		if !sub.LatePolicyStatusKnown {
			return changes, "Canvas did not report the submission's late policy status"
		}
		row.Requested["missing"] = true
		status := ""
		if sub.LatePolicyStatus != nil {
			status = *sub.LatePolicyStatus
		}
		row.Current["late_policy_status"] = status
		if status != "missing" {
			changes.submission["late_policy_status"] = "missing"
			if hasCustomStatus(sub) {
				row.Flags = appendUniqueFlag(row.Flags, "replaces_custom_status")
			}
		}
	}
	if input.Excused != nil {
		if !sub.ExcusedKnown {
			return changes, "Canvas did not report whether this student is excused"
		}
		row.Current["excused"], row.Requested["excused"] = sub.Excused, *input.Excused
		if sub.Excused != *input.Excused {
			changes.submission["excuse"] = *input.Excused
			if !*input.Excused {
				row.Flags = appendUniqueFlag(row.Flags, "unexcuses")
				row.Current["late_policy_status"] = sub.LatePolicyStatus
				row.Requested["late_policy_status"] = nil
				if hasCustomStatus(sub) {
					row.Flags = appendUniqueFlag(row.Flags, "replaces_custom_status")
				}
			}
		}
	}
	if input.Comment != "" {
		if teacherID <= 0 {
			return changes, "Canvas did not identify the current teacher"
		}
		row.Requested["comment"] = input.Comment
		present := false
		for _, comment := range sub.Comments {
			if comment.AuthorID == teacherID && comment.Comment == input.Comment {
				present = true
				break
			}
		}
		row.Current["comment_present"] = present
		if !present {
			changes.comment["text_comment"] = input.Comment
			if input.CommentAttempt != nil {
				changes.comment["attempt"] = *input.CommentAttempt
			}
		}
	}
	return changes, ""
}

func validateSubmissionRow(row SubmissionRow) (seconds *int64, reason string) {
	if (strings.TrimSpace(row.Student) == "") == (strings.TrimSpace(row.Group) == "") {
		return nil, "name exactly one student or group"
	}
	hasLate := row.DaysLate != "" || row.SecondsLate != nil
	if row.Grade == "" && !hasLate && row.Excused == nil && !row.Missing && row.Comment == "" {
		return nil, "name at least one change"
	}
	if row.DaysLate != "" && row.SecondsLate != nil {
		return nil, "give days_late or seconds_late, not both"
	}
	if row.Missing && (hasLate || row.Excused != nil && *row.Excused) {
		return nil, "missing cannot be combined with lateness or an excuse"
	}
	if row.Excused != nil && *row.Excused && (row.Grade != "" || hasLate) {
		return nil, "an excuse cannot be combined with a grade or lateness"
	}
	if row.CommentAttempt != nil && row.Comment == "" {
		return nil, "comment_attempt requires a comment"
	}
	if row.Grade != "" {
		grade := strings.TrimSpace(row.Grade)
		numeric := strings.TrimSuffix(grade, "%")
		if value, err := domain.ParseDecimal(numeric); err == nil && value.Sign() < 0 {
			return nil, "grade cannot be negative"
		}
	}
	if row.SecondsLate != nil {
		if *row.SecondsLate < 0 {
			return nil, "seconds late cannot be negative"
		}
		return row.SecondsLate, ""
	}
	if row.DaysLate == "" {
		return nil, ""
	}
	days := domain.MustDecimal("0")
	if !strings.EqualFold(strings.TrimSpace(row.DaysLate), "none") {
		var err error
		days, err = domain.ParseDecimal(strings.TrimSpace(row.DaysLate))
		if err != nil || days.Sign() < 0 {
			return nil, "days late must be a non-negative decimal or none"
		}
	}
	limit := new(big.Rat).SetInt64(math.MaxInt64)
	if new(big.Rat).Mul(days.Rat(), big.NewRat(secondsPerDay, 1)).Cmp(limit) > 0 {
		return nil, "days late exceeds the supported range"
	}
	value := daysToSeconds(days)
	return &value, ""
}

// submissionGradePoints returns the exact points Canvas will enter for the
// grade forms that do not depend on a course grading scheme.
func submissionGradePoints(grade string, possible domain.Decimal) (*big.Rat, bool) {
	grade = strings.TrimSpace(grade)
	switch strings.ToLower(grade) {
	case "complete":
		return possible.Rat(), true
	case "incomplete":
		return new(big.Rat), true
	}
	if strings.HasSuffix(grade, "%") {
		if n, err := domain.ParseDecimal(strings.TrimSuffix(grade, "%")); err == nil {
			return new(big.Rat).Quo(new(big.Rat).Mul(possible.Rat(), n.Rat()), big.NewRat(100, 1)), true
		}
		return nil, false
	}
	if n, err := domain.ParseDecimal(grade); err == nil {
		return n.Rat(), true
	}
	return nil, false
}

func submissionLateState(sub Submission, requested int64) (current int64, already, automatic bool, reason string) {
	if !sub.LatePolicyStatusKnown || sub.LatePolicyStatus == nil && !sub.LateKnown {
		return 0, false, false, "Canvas did not report the submission's lateness"
	}
	status := ""
	if sub.LatePolicyStatus != nil {
		status = *sub.LatePolicyStatus
	}
	automatic = sub.LatePolicyStatus == nil && sub.Late
	if status == "late" || automatic {
		if !sub.SecondsLateKnown {
			return 0, false, automatic, "Canvas did not report the submission's seconds late"
		}
		current = sub.SecondsLate
	}
	if requested > 0 {
		return current, current == requested && status == "late", automatic, ""
	}
	if status == "none" {
		return current, true, automatic, ""
	}
	if sub.LatePolicyStatus == nil && !sub.Late && !sub.MissingKnown {
		return current, false, automatic, "Canvas did not report whether the submission is missing"
	}
	return current, sub.LatePolicyStatus == nil && !sub.Late && !sub.Missing, automatic, ""
}

func submissionBaselineMismatch(expected *SubmissionExpected, sub Submission) string {
	if expected == nil {
		return ""
	}
	if expected.EnteredScore != "" {
		if !sub.EnteredScoreKnown {
			return "changed since: entered_score is now unavailable"
		}
		actual := "none"
		if sub.EnteredScore != nil {
			actual = sub.EnteredScore.String()
		}
		if expected.EnteredScore == "none" {
			if sub.EnteredScore != nil {
				return "changed since: entered_score is now " + actual
			}
		} else if sub.EnteredScore == nil || !sameNumber(expected.EnteredScore, actual) {
			return "changed since: entered_score is now " + actual
		}
	}
	if expected.DueAt != "" {
		actual := "none"
		if sub.CachedDueDate != nil {
			actual = *sub.CachedDueDate
		}
		if !sub.CachedDueDatePresent {
			return "changed since: due_at is now unavailable"
		}
		if expected.DueAt == "none" {
			if sub.CachedDueDate != nil {
				return "changed since: due_at is now " + actual
			}
		} else {
			want, e1 := time.Parse(time.RFC3339, expected.DueAt)
			got, e2 := time.Parse(time.RFC3339, actual)
			if e1 != nil || e2 != nil || !want.Equal(got) {
				return "changed since: due_at is now " + actual
			}
		}
	}
	if expected.SecondsLate != nil && (!sub.SecondsLateKnown || *expected.SecondsLate != sub.SecondsLate) {
		if !sub.SecondsLateKnown {
			return "changed since: seconds_late is now unavailable"
		}
		return fmt.Sprintf("changed since: seconds_late is now %d", sub.SecondsLate)
	}
	if expected.LatePolicyStatus != "" {
		actual := "unset"
		if !sub.LatePolicyStatusKnown {
			return "changed since: late_policy_status is now unavailable"
		}
		if sub.LatePolicyStatus != nil {
			actual = *sub.LatePolicyStatus
		}
		if expected.LatePolicyStatus != actual {
			return "changed since: late_policy_status is now " + actual
		}
	}
	if expected.Unsubmitted {
		if !sub.SubmittedAtKnown || sub.State == "" {
			return "changed since: unsubmitted is now unavailable"
		}
		if sub.SubmittedAt != nil || sub.State != "unsubmitted" {
			return "changed since: unsubmitted is now false"
		}
	}
	if expected.Ungraded {
		if !sub.EnteredScoreKnown || !sub.GradeKnown || !sub.ExcusedKnown {
			return "changed since: ungraded is now unavailable"
		}
		if sub.EnteredScore != nil || sub.Grade != nil || sub.Excused {
			return "changed since: ungraded is now false"
		}
	}
	return ""
}

const secondsPerDay = 86400

// daysToSeconds converts days to whole seconds, rounding to the nearest second.
func daysToSeconds(days domain.Decimal) int64 {
	r := new(big.Rat).Mul(days.Rat(), big.NewRat(secondsPerDay, 1))
	n := new(big.Int).Div(new(big.Int).Add(new(big.Int).Mul(r.Num(), big.NewInt(2)), r.Denom()), new(big.Int).Mul(r.Denom(), big.NewInt(2)))
	return n.Int64()
}

// daysText shows seconds as decimal days, such as "2" or "1.5".
func daysText(seconds int64) string {
	text := new(big.Rat).SetFrac64(seconds, secondsPerDay).FloatString(4)
	return trimZeros(text)
}
