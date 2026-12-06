package workflow

import (
	"context"
	"fmt"
	"sort"

	"canvasexpertse/internal/workspace"
)

// ClearWorkRow is one student's plan or outcome for ClearWork.
type ClearWorkRow struct {
	StudentRef string `json:"student_ref"`
	Alias      string `json:"alias"`
	Status     string `json:"status"` // clear, nothing, cleared, held
	Grade      string `json:"grade,omitempty"`
	Comments   int    `json:"comments,omitempty"` // teacher comments to delete
	Kept       int    `json:"kept,omitempty"`     // student's own comments, left alone
	Reason     string `json:"reason,omitempty"`
}

type ClearWorkReport struct {
	Course         string         `json:"course"`
	AssignmentID   int64          `json:"assignment_id"`
	AssignmentName string         `json:"assignment_name,omitempty"`
	Preview        bool           `json:"preview"`
	Grades         bool           `json:"grades"`
	Comments       bool           `json:"comments"`
	Counts         map[string]int `json:"counts,omitempty"`
	Rows           []ClearWorkRow `json:"students"`
	Notes          []string       `json:"notes,omitempty"`
}

// ClearWork removes entered grades and the teacher's own submission comments
// from one assignment. It never removes a student's own comments or their
// submitted work, never touches an excused or teacher-final-locked student,
// and in preview mode writes nothing. After a write it reads the submissions
// back and reports any student whose grade or comments are still present.
func (s *Service) ClearWork(ctx context.Context, nickname string, assignmentID int64, clearGrades, clearComments, preview bool) (ClearWorkReport, error) {
	report := ClearWorkReport{Preview: preview, AssignmentID: assignmentID, Grades: clearGrades, Comments: clearComments}
	if !clearGrades && !clearComments {
		return report, fmt.Errorf("choose grades, comments, or both to clear")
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
		return report, fmt.Errorf("this course is team-taught (owner set); clearing work is not supported there yet, so nothing was written")
	}
	assignment, err := GetAssignment(ctx, s.Client, course.ID, assignmentID)
	if err != nil {
		return report, err
	}
	report.AssignmentName = assignment.Name
	switch {
	case assignment.Anonymous || assignment.Moderated:
		return report, fmt.Errorf("%q uses anonymous or moderated grading, which isn't supported", assignment.Name)
	case assignment.GroupCategoryID != nil && *assignment.GroupCategoryID > 0 && (assignment.GradeGroupStudentsIndividually == nil || !*assignment.GradeGroupStudentsIndividually):
		return report, fmt.Errorf("%q is graded as a shared group grade; clear it from the group's own page, not per student", assignment.Name)
	case assignment.InClosedGradingPeriod:
		return report, fmt.Errorf("%q is in a closed grading period", assignment.Name)
	}
	if assignment.NewQuiz || assignment.QuizID != nil {
		report.Notes = append(report.Notes, "This is a quiz. Canvas holds quiz item points and fudge points in the quiz result, which this command does not change; the grade and comments are cleared from the gradebook only. Check the quiz in SpeedGrader.")
	}

	students, err := workspace.OpenStudents(s.Root)
	if err != nil {
		return report, err
	}
	enrollments, err := StudentEnrollments(ctx, s.Client, course.ID)
	if err != nil {
		return report, err
	}
	byUser := map[int64]workspace.Student{}
	var users []int64
	for _, en := range enrollments {
		id := en.UserID
		if id == 0 {
			id = en.User.ID
		}
		if _, seen := byUser[id]; id <= 0 || en.State != "active" || seen {
			continue
		}
		st, e := students.Upsert(s.Client.Origin(), id, en.User.Name, en.User.ShortName, en.User.SISID, en.User.Login)
		if e != nil {
			return report, e
		}
		byUser[id] = st
		users = append(users, id)
	}
	if err = students.Save(); err != nil {
		return report, err
	}
	sort.Slice(users, func(i, j int) bool { return users[i] < users[j] })

	read := func() (map[int64]Submission, error) {
		subs, e := Submissions(ctx, s.Client, course.ID, assignmentID, true)
		m := map[int64]Submission{}
		for _, sub := range subs {
			m[sub.UserID] = sub
		}
		return m, e
	}
	subs, err := read()
	if err != nil {
		return report, err
	}

	type plan struct {
		row      ClearWorkRow
		user     int64
		attempt  int
		grade    bool
		comments []int64
	}
	var plans []*plan
	for _, user := range users {
		st := byUser[user]
		alias := st.Alias
		if !s.Config.Aliases {
			alias = st.Name
		}
		p := &plan{row: ClearWorkRow{StudentRef: st.Ref, Alias: alias}, user: user}
		plans = append(plans, p)
		sub, ok := subs[user]
		if !ok {
			p.row.Status = "nothing"
			continue
		}
		p.attempt = sub.Attempt
		if sub.Excused {
			p.row.Status, p.row.Reason = "held", "excused; clear it in the gradebook if that is intended"
			continue
		}
		if clearGrades && sub.Grade != nil && *sub.Grade != "" {
			p.grade = true
			p.row.Grade = *sub.Grade
		}
		if clearComments {
			for _, c := range sub.Comments {
				// A student's own comments are their work, not the teacher's.
				if c.AuthorID == user {
					p.row.Kept++
					continue
				}
				p.comments = append(p.comments, c.ID)
			}
			p.row.Comments = len(p.comments)
		}
		if !p.grade && len(p.comments) == 0 {
			p.row.Status = "nothing"
			continue
		}
		if reason := s.scoringLockHold(course.ID, assignmentID, user, sub.Attempt); reason != "" {
			p.row.Status, p.row.Reason = "held", reason
			continue
		}
		p.row.Status = "clear"
	}

	finish := func() {
		report.Counts = map[string]int{}
		for _, p := range plans {
			report.Rows = append(report.Rows, p.row)
			report.Counts[p.row.Status]++
		}
	}
	if preview {
		finish()
		return report, nil
	}

	for _, p := range plans {
		if p.row.Status != "clear" {
			continue
		}
		base := fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions/%d", course.ID, assignmentID, p.user)
		if p.grade {
			if e := s.Client.Write(ctx, "PUT", base, map[string]any{"submission": map[string]any{"posted_grade": ""}}, nil); e != nil {
				p.row.Status, p.row.Reason = "held", "Canvas did not clear the grade: "+e.Error()
				continue
			}
		}
		failed := ""
		for _, id := range p.comments {
			if e := s.Client.Write(ctx, "DELETE", fmt.Sprintf("%s/comments/%d", base, id), nil, nil); e != nil {
				failed = "Canvas did not delete a comment: " + e.Error()
				break
			}
		}
		if failed != "" {
			p.row.Status, p.row.Reason = "held", failed
			continue
		}
		p.row.Status = "cleared"
	}

	// Read the submissions back: a cleared grade or deleted comment that is
	// still present is reported, not assumed.
	after, e := read()
	for _, p := range plans {
		if p.row.Status != "cleared" {
			continue
		}
		if e != nil {
			p.row.Status, p.row.Reason = "held", "Canvas accepted the change but a fresh read failed; check this student in the gradebook"
			continue
		}
		sub := after[p.user]
		if p.grade && sub.Grade != nil && *sub.Grade != "" {
			p.row.Status, p.row.Reason = "held", fmt.Sprintf("Canvas still shows grade %s after clearing; check this student in SpeedGrader", *sub.Grade)
			continue
		}
		for _, c := range sub.Comments {
			if c.AuthorID != p.user && clearWorkHas(p.comments, c.ID) {
				p.row.Status, p.row.Reason = "held", "a teacher comment is still present after deleting; check this student in SpeedGrader"
				break
			}
		}
	}
	finish()
	return report, nil
}

func clearWorkHas(ids []int64, id int64) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}
