package workflow

import (
	"context"
	"fmt"
	"strings"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

// GradeTarget is one student's teacher-directed grade: the exact points to
// enter on the assignment, before any late deduction Canvas applies.
type GradeTarget struct {
	Student string // student_ref or saved alias
	Points  domain.Decimal
}

// SetGradeRow is one student's plan or outcome for SetGrade.
type SetGradeRow struct {
	StudentRef string `json:"student_ref"`
	Alias      string `json:"alias"`
	Status     string `json:"status"` // change, nothing, changed, held, uncertain
	Current    string `json:"current,omitempty"`  // entered grade now, before late deduction
	New        string `json:"new,omitempty"`      // entered grade to write
	Deducted   string `json:"deducted,omitempty"` // Canvas's late deduction: now in a preview, after a write
	Score      string `json:"score,omitempty"`    // the grade after deduction: now in a preview, as Canvas returned it after a write
	Reason     string `json:"reason,omitempty"`
}

type SetGradeReport struct {
	Course         string         `json:"course"`
	AssignmentID   int64          `json:"assignment_id"`
	AssignmentName string         `json:"assignment_name,omitempty"`
	PointsPossible string         `json:"points_possible,omitempty"`
	Preview        bool           `json:"preview"`
	Counts         map[string]int `json:"counts,omitempty"`
	Rows           []SetGradeRow  `json:"students"`
	Notes          []string       `json:"notes,omitempty"`
}

// SetGrade enters a teacher-directed grade on named students' submissions to
// an ordinary assignment or graded discussion, as the teacher would type it in
// the gradebook. It sends only posted_grade: the rubric assessment, comments
// and submitted work stay as Canvas has them, and Canvas applies its own late
// deduction to the entered grade. One write per student, never retried.
// Preview writes nothing.
func (s *Service) SetGrade(ctx context.Context, nickname string, assignmentID int64, targets []GradeTarget, preview bool) (SetGradeReport, error) {
	report := SetGradeReport{Preview: preview, AssignmentID: assignmentID}
	if len(targets) == 0 {
		return report, fmt.Errorf("name at least one student and the grade to enter")
	}
	course, err := s.Course(nickname)
	if err != nil {
		return report, err
	}
	report.Course = course.Nickname
	outer := s
	if s, err = s.ForCourse(ctx, course); err != nil {
		return report, err
	}
	if _, owned, e := outer.Owned(course); e != nil {
		return report, e
	} else if owned {
		return report, fmt.Errorf("this course is team-taught (owner set); entering a grade directly is not supported there yet, so nothing was written")
	}
	assignment, err := GetAssignment(ctx, s.Client, course.ID, assignmentID)
	if err != nil {
		return report, err
	}
	report.AssignmentName = assignment.Name
	report.PointsPossible = trimZeros(assignment.Points.String())
	switch {
	case assignment.NewQuiz:
		return report, fmt.Errorf("%q is a New Quiz; a grade typed over it does not change the quiz result, so use set_fudge_points to adjust its total", assignment.Name)
	case isQuiz(assignment):
		return report, fmt.Errorf("%q is a classic quiz, which isn't supported", assignment.Name)
	case assignment.Anonymous || assignment.Moderated:
		return report, fmt.Errorf("%q uses anonymous or moderated grading, which isn't supported", assignment.Name)
	case assignment.GroupCategoryID != nil && *assignment.GroupCategoryID > 0 && (assignment.GradeGroupStudentsIndividually == nil || !*assignment.GradeGroupStudentsIndividually):
		return report, fmt.Errorf("%q is graded as a shared group grade; enter it from the group's own page, not per student", assignment.Name)
	case assignment.InClosedGradingPeriod:
		return report, fmt.Errorf("%q is in a closed grading period", assignment.Name)
	case assignment.Checkpoints != nil && len(*assignment.Checkpoints) > 0:
		return report, fmt.Errorf("%q is a discussion with separate reply checkpoints; enter those grades in SpeedGrader", assignment.Name)
	case assignment.GradingType == "pass_fail" || assignment.GradingType == "not_graded":
		return report, fmt.Errorf("%q is graded %s, not in points", assignment.Name, strings.ReplaceAll(assignment.GradingType, "_", "/"))
	}
	possible, _ := domain.ParseDecimal(assignment.Points.String())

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
		row := SetGradeRow{New: trimZeros(t.Points.String())}
		want := strings.TrimSpace(t.Student)
		var st *workspace.Student
		for i := range roster {
			if strings.EqualFold(want, roster[i].Ref) || strings.EqualFold(want, roster[i].Alias) {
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
			row.Status, row.Reason = "held", "named twice; give each student one grade"
			report.Rows = append(report.Rows, row)
			continue
		}
		planned[st.UserID] = true
		s.setGrade(ctx, &row, course.ID, assignmentID, st.UserID, byUser[st.UserID], t.Points, possible, preview)
		report.Rows = append(report.Rows, row)
	}
	report.Counts = map[string]int{}
	for _, r := range report.Rows {
		report.Counts[r.Status]++
	}
	report.Notes = append(report.Notes, "The grade is entered before any late deduction; Canvas applies its late policy itself. The rubric assessment and comments are left as they are, so a rubric total may differ from the grade.")
	if !preview && report.Counts["changed"] > 0 {
		report.Notes = append(report.Notes, "Any earlier score in a comment still shows the grade from before this change.")
	}
	return report, nil
}

func (s *Service) setGrade(ctx context.Context, row *SetGradeRow, courseID, assignmentID, userID int64, sub Submission, target, possible domain.Decimal, preview bool) {
	hold := func(reason string) { row.Status, row.Reason = "held", reason }
	switch {
	case target.Sign() < 0:
		hold("a grade cannot be negative")
		return
	case sub.UserID == 0:
		hold("Canvas has no submission for this student; the assignment may not be assigned to them")
		return
	case sub.Excused:
		hold("excused; change that in the gradebook if a grade is intended")
		return
	}
	if reason := s.scoringLockHold(courseID, assignmentID, userID, sub.Attempt); reason != "" {
		hold(reason)
		return
	}
	entered := sub.EnteredScore
	if entered == nil {
		entered = sub.Score
	}
	if entered != nil {
		row.Current = trimZeros(entered.String())
	}
	if sub.PointsDeducted != nil {
		row.Deducted = trimZeros(sub.PointsDeducted.String())
	}
	if sub.Score != nil {
		row.Score = trimZeros(sub.Score.String())
	}
	if possible.Sign() > 0 && target.Cmp(possible) > 0 {
		row.Reason = fmt.Sprintf("above the %s points possible", trimZeros(possible.String()))
	}
	if entered != nil {
		if d, e := domain.ParseDecimal(entered.String()); e == nil && d.Cmp(target) == 0 {
			row.Status = "nothing"
			return
		}
	}
	if preview {
		row.Status = "change"
		return
	}
	var response Submission
	path := fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions/%d", courseID, assignmentID, userID)
	if err := s.Client.Write(ctx, "PUT", path, map[string]any{"submission": map[string]any{"posted_grade": target.String()}}, &response); err != nil {
		o := failedOutcome(err)
		row.Status, row.Reason = "held", "Canvas did not save the grade: "+err.Error()
		if o.Status == "uncertain" {
			row.Status, row.Reason = "uncertain", "the save may have landed; check the gradebook before repeating it"
		}
		return
	}
	row.Status, row.Deducted, row.Score = "changed", "", ""
	if response.PointsDeducted != nil {
		row.Deducted = trimZeros(response.PointsDeducted.String())
	}
	if response.Score != nil {
		row.Score = trimZeros(response.Score.String())
	}
}
