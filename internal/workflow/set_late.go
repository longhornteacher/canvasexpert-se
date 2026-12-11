package workflow

import (
	"context"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

// LateTarget is one student's teacher-directed Days Late: a number of 24-hour
// days (0 means on time, which clears the late status).
type LateTarget struct {
	Student string // student_ref, saved alias or Canvas user ID
	Days    domain.Decimal
}

// SetLateRow is one student's plan or outcome for SetLate.
type SetLateRow struct {
	StudentRef string `json:"student_ref"`
	Alias      string `json:"alias"`
	Status     string `json:"status"` // change, nothing, changed, held, uncertain
	Current    string `json:"current_days_late,omitempty"`
	New        string `json:"new_days_late,omitempty"`
	Deducted   string `json:"deducted,omitempty"` // Canvas's late deduction, as Canvas returned it after a write
	Score      string `json:"score,omitempty"`    // the grade after Canvas's late policy, as returned after a write
	Reason     string `json:"reason,omitempty"`
}

type SetLateReport struct {
	Course         string         `json:"course"`
	AssignmentID   int64          `json:"assignment_id"`
	AssignmentName string         `json:"assignment_name,omitempty"`
	Preview        bool           `json:"preview"`
	Counts         map[string]int `json:"counts,omitempty"`
	Rows           []SetLateRow   `json:"students"`
	Notes          []string       `json:"notes,omitempty"`
}

const secondsPerDay = 86400

// SetLate enters a teacher-directed Days Late on named students' submissions,
// as the teacher would type it in the gradebook's Days Late field. It sends
// only late_policy_status and seconds_late_override; Canvas applies its own
// late policy to the grade. The teacher asked for the value, so no scoring
// lock or team rule stops it: only a missing submission or a Canvas refusal
// holds a student. One write per student, never retried. Preview writes nothing.
func (s *Service) SetLate(ctx context.Context, nickname string, assignmentID int64, targets []LateTarget, preview bool) (SetLateReport, error) {
	report := SetLateReport{Preview: preview, AssignmentID: assignmentID}
	if len(targets) == 0 {
		return report, fmt.Errorf("name at least one student and the days late to enter")
	}
	course, err := s.Course(nickname)
	if err != nil {
		return report, err
	}
	report.Course = course.Nickname
	if s, err = s.ForCourse(ctx, course); err != nil {
		return report, err
	}
	assignment, err := GetAssignment(ctx, s.Client, course.ID, assignmentID)
	if err != nil {
		return report, err
	}
	report.AssignmentName = assignment.Name

	students, err := workspace.OpenStudents(s.Root)
	if err != nil {
		return report, err
	}
	enrollments, err := StudentEnrollments(ctx, s.Client, course.ID)
	if err != nil {
		return report, err
	}
	var roster []workspace.Student
	seen := map[int64]bool{}
	for _, en := range enrollments {
		id := en.UserID
		if id == 0 {
			id = en.User.ID
		}
		if id <= 0 || en.State != "active" || seen[id] {
			continue
		}
		seen[id] = true
		st, e := students.Upsert(s.Client.Origin(), id, en.User.Name, en.User.ShortName, en.User.SISID, en.User.Login)
		if e != nil {
			return report, e
		}
		roster = append(roster, st)
	}
	if err = students.Save(); err != nil {
		return report, err
	}
	subs, err := Submissions(ctx, s.Client, course.ID, assignmentID, true)
	if err != nil {
		return report, err
	}
	byUser := map[int64]Submission{}
	for _, sub := range subs {
		byUser[sub.UserID] = sub
	}

	planned := map[int64]bool{}
	for _, t := range targets {
		row := SetLateRow{New: daysText(daysToSeconds(t.Days))}
		want := strings.TrimSpace(t.Student)
		var st *workspace.Student
		for i := range roster {
			if strings.EqualFold(want, roster[i].Ref) || strings.EqualFold(want, roster[i].Alias) || want == strconv.FormatInt(roster[i].UserID, 10) {
				st = &roster[i]
				break
			}
		}
		if st == nil {
			row.StudentRef, row.Status, row.Reason = want, "held", "not an active student in this course; check the student_ref or alias"
			report.Rows = append(report.Rows, row)
			continue
		}
		row.StudentRef, row.Alias = st.Ref, st.Alias
		if !s.Config.Aliases {
			row.Alias = st.Name
		}
		if planned[st.UserID] {
			row.Status, row.Reason = "held", "named twice; give each student one value"
			report.Rows = append(report.Rows, row)
			continue
		}
		planned[st.UserID] = true
		s.setLate(ctx, &row, course.ID, assignmentID, st.UserID, byUser[st.UserID], t.Days, preview)
		report.Rows = append(report.Rows, row)
	}
	report.Counts = map[string]int{}
	for _, r := range report.Rows {
		report.Counts[r.Status]++
	}
	report.Notes = append(report.Notes, "Days Late is counted in 24-hour days. Canvas applies its own late policy to the grade, and setting a late status clears any custom grading status on that submission.")
	return report, nil
}

func (s *Service) setLate(ctx context.Context, row *SetLateRow, courseID, assignmentID, userID int64, sub Submission, days domain.Decimal, preview bool) {
	hold := func(reason string) { row.Status, row.Reason = "held", reason }
	if days.Sign() < 0 {
		hold("days late cannot be negative")
		return
	}
	if sub.UserID == 0 {
		hold("Canvas has no submission for this student; the assignment may not be assigned to them")
		return
	}
	seconds := daysToSeconds(days)
	var current int64
	if sub.LatePolicyStatus != nil && *sub.LatePolicyStatus == "late" {
		current = sub.SecondsLate
	}
	row.Current = daysText(current)
	if current == seconds && (seconds > 0 || sub.LatePolicyStatus != nil && *sub.LatePolicyStatus == "none" || !sub.Late) {
		row.Status = "nothing"
		return
	}
	if preview {
		row.Status = "change"
		return
	}
	fields := map[string]any{"late_policy_status": "none"}
	if seconds > 0 {
		fields = map[string]any{"late_policy_status": "late", "seconds_late_override": seconds}
	}
	var response Submission
	path := fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions/%d", courseID, assignmentID, userID)
	if err := s.Client.Write(ctx, "PUT", path, map[string]any{"submission": fields}, &response); err != nil {
		o := failedOutcome(err)
		row.Status, row.Reason = "held", "Canvas did not save Days Late: "+err.Error()
		if o.Status == "uncertain" {
			row.Status, row.Reason = "uncertain", "the save may have landed; check the gradebook before repeating it"
		}
		return
	}
	row.Status = "changed"
	if response.PointsDeducted != nil {
		row.Deducted = trimZeros(response.PointsDeducted.String())
	}
	if response.Score != nil {
		row.Score = trimZeros(response.Score.String())
	}
}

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
