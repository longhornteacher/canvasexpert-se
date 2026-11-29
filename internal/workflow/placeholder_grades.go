package workflow

import (
	"context"
	"fmt"
	"math/big"
	"net/url"
	"time"

	"canvasexpertse/internal/canvas"
)

// A teacher may enter a placeholder grade for missing work (so a late policy
// can apply once a grade exists), usually for the whole column at once. When
// that sweep also lands on work a student already turned in, Canvas holds the
// placeholder as the current attempt's grade and stops counting the work as
// needing grading. These facts let a scoring session pull that work back with
// a flag instead of treating it as scored.

// placeholderWindow is how close in time a grade on turned-in work must be to
// the same grader's identical grade on work never turned in.
const placeholderWindow = 10 * time.Minute

// placeholderScanSince bounds the session's course-wide read of graded rows.
const placeholderScanSince = 42 * 24 * time.Hour

type placeholderMark struct {
	grader int64
	score  string
	at     time.Time
}

// placeholderSuspects returns the students in one assignment's submissions
// whose current grade on turned-in work matches, within placeholderWindow, the
// same grader's grade on a classmate's work that was never turned in. A
// rubric assessment or a grade from an automated grader (negative ID, such as
// New Quizzes) rules a row out.
func placeholderSuspects(rows []Submission) map[int64]bool {
	var marks []placeholderMark
	for _, sub := range rows {
		if sub.SubmittedAt != nil && sub.Attempt >= 1 || sub.Excused {
			continue
		}
		if mark, ok := gradeMark(sub); ok {
			marks = append(marks, mark)
		}
	}
	if len(marks) == 0 {
		return nil
	}
	out := map[int64]bool{}
	for _, sub := range rows {
		if sub.SubmittedAt == nil || sub.Attempt < 1 || sub.Excused || !liveHandled(sub) || len(sub.RubricAssessment) > 0 {
			continue
		}
		mark, ok := gradeMark(sub)
		if !ok {
			continue
		}
		if submitted, e := time.Parse(time.RFC3339Nano, *sub.SubmittedAt); e != nil || !mark.at.After(submitted) {
			continue
		}
		for _, m := range marks {
			gap := mark.at.Sub(m.at)
			if m.grader == mark.grader && m.score == mark.score && gap <= placeholderWindow && gap >= -placeholderWindow {
				out[sub.UserID] = true
				break
			}
		}
	}
	return out
}

func gradeMark(sub Submission) (placeholderMark, bool) {
	if sub.GraderID <= 0 || sub.GradedAt == nil || sub.State != "graded" {
		return placeholderMark{}, false
	}
	value := sub.EnteredScore
	if value == nil {
		value = sub.Score
	}
	if value == nil {
		return placeholderMark{}, false
	}
	score, ok := new(big.Rat).SetString(value.String())
	if !ok {
		return placeholderMark{}, false
	}
	at, e := time.Parse(time.RFC3339Nano, *sub.GradedAt)
	if e != nil {
		return placeholderMark{}, false
	}
	return placeholderMark{grader: sub.GraderID, score: score.RatString(), at: at}, true
}

// placeholderAssignments reads the course's recently graded rows in one
// paginated request and counts possible placeholders per assignment, so a
// session also reaches assignments Canvas reports as fully graded.
func placeholderAssignments(ctx context.Context, c *canvas.Client, courseID int64, now time.Time) (map[int64]int, error) {
	since := url.QueryEscape(now.Add(-placeholderScanSince).UTC().Format(time.RFC3339))
	var rows []Submission
	path := fmt.Sprintf("/api/v1/courses/%d/students/submissions?student_ids[]=all&workflow_state=graded&graded_since=%s&include[]=rubric_assessment&per_page=100", courseID, since)
	if e := c.List(ctx, path, &rows); e != nil {
		return nil, e
	}
	byAssignment := map[int64][]Submission{}
	for _, sub := range rows {
		byAssignment[sub.AssignmentID] = append(byAssignment[sub.AssignmentID], sub)
	}
	out := map[int64]int{}
	for id, list := range byAssignment {
		if n := len(placeholderSuspects(list)); n > 0 {
			out[id] = n
		}
	}
	return out, nil
}
