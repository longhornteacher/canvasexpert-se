package workflow

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"canvasexpertse/internal/canvas"
)

// A session already needs submission history and comments. Read them once per
// assignment, concurrently, instead of listing then fetching each student.
// Group assignments retain their assignment-specific audience and evidence path.
func detailedSessionSubmissions(ctx context.Context, client *canvas.Client, courseID int64, assignments []Assignment, broad bool, include map[int64]int) (map[int64][]Submission, map[int64]error) {
	out := map[int64][]Submission{}
	failures := map[int64]error{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, assignment := range assignments {
		if broad && (assignment.NeedsGradingCount != nil && *assignment.NeedsGradingCount == 0 && include[assignment.ID] == 0 || assignment.InClosedGradingPeriod) || assignment.GroupCategoryID != nil && *assignment.GroupCategoryID > 0 || unpullableAssignment(assignment) != "" {
			continue
		}
		wg.Add(1)
		go func(a Assignment) {
			defer wg.Done()
			rows, err := Submissions(ctx, client, courseID, a.ID, true)
			if err == nil {
				err = checkSubmissionIdentity(a.ID, rows)
			}
			if err != nil {
				mu.Lock()
				failures[a.ID] = err
				mu.Unlock()
				return
			}
			mu.Lock()
			out[a.ID] = rows
			mu.Unlock()
		}(assignment)
	}
	wg.Wait()
	return out, failures
}

// checkSubmissionIdentity rejects a listed submission that names another
// assignment or a different student than its user record.
func checkSubmissionIdentity(assignmentID int64, rows []Submission) error {
	for _, sub := range rows {
		if sub.AssignmentID != assignmentID || sub.UserID <= 0 || sub.User.ID != 0 && sub.User.ID != sub.UserID {
			return fmt.Errorf("live submission identity disagrees with requested pull target")
		}
	}
	return nil
}

func assignmentDueState(a Assignment, now time.Time) string {
	dates := []*string{a.DueAt}
	if a.AllDates != nil && len(*a.AllDates) > 0 {
		dates = nil
		for _, date := range *a.AllDates {
			dates = append(dates, date.DueAt)
		}
	}
	past, future, undated := false, false, false
	for _, value := range dates {
		if value == nil || *value == "" {
			undated = true
			continue
		}
		due, err := time.Parse(time.RFC3339Nano, *value)
		if err != nil {
			continue
		}
		if due.After(now) {
			future = true
		} else {
			past = true
		}
	}
	var states []string
	if past {
		states = append(states, "past due")
	}
	if future {
		states = append(states, "not due yet")
	}
	if undated || len(states) == 0 {
		states = append(states, "undated")
	}
	return strings.Join(states, " / ")
}
