package workflow

import (
	"context"
	"fmt"
	"sort"

	"canvasexpertse/internal/workspace"
)

type ClearWorkReport struct {
	Course         string         `json:"course"`
	AssignmentID   int64          `json:"assignment_id"`
	AssignmentName string         `json:"assignment_name,omitempty"`
	Preview        bool           `json:"preview"`
	Grades         bool           `json:"grades"`
	Comments       bool           `json:"comments"`
	Counts         map[string]int `json:"counts,omitempty"`
	Rows           []DirectRow    `json:"rows"`
	Notes          []string       `json:"notes,omitempty"`
}

// clearUnit is one student, or one group sharing a grade. A group's grade is
// cleared once, through its representative; comments are deleted per submission.
type clearUnit struct {
	row         DirectRow
	members     []clearMember
	group       *directGroup
	gradeUser   int64 // the one student the grade clear is sent to; 0 when none
	gradeBefore string
}

type clearMember struct {
	user     int64
	st       workspace.Student
	comments []int64
}

// ClearWork removes entered grades and the teacher's own submission comments
// from one assignment. It never removes a student's own comments or their
// submitted work. An excused student keeps the excuse (no grade write; the
// teacher's comments are still deleted), and a scoring lock is flagged, not a
// hold. A shared group grade is cleared once per group. In preview mode it
// writes nothing. After a write it reads the submissions back and reports any
// student whose grade or comments are still present.
func (s *Service) ClearWork(ctx context.Context, nickname string, assignmentID int64, clearGrades, clearComments, preview bool) (ClearWorkReport, error) {
	report := ClearWorkReport{Preview: preview, AssignmentID: assignmentID, Grades: clearGrades, Comments: clearComments, Rows: []DirectRow{}}
	if !clearGrades && !clearComments {
		return report, fmt.Errorf("choose grades, comments, or both to clear")
	}
	course, err := s.Course(nickname)
	if err != nil {
		return report, err
	}
	report.Course = course.Nickname
	assignment, err := GetAssignment(ctx, s.Client, course.ID, assignmentID)
	if err != nil {
		return report, err
	}
	report.AssignmentName = assignment.Name
	switch {
	case assignment.Anonymous || assignment.Moderated:
		return report, fmt.Errorf("%q uses anonymous or moderated grading, which isn't supported", assignment.Name)
	case assignment.InClosedGradingPeriod:
		return report, fmt.Errorf("%q is in a closed grading period", assignment.Name)
	}
	if isQuiz(assignment) {
		report.Notes = append(report.Notes, "This is a quiz. Canvas holds quiz item points and fudge points in the quiz result, which this command does not change; the grade and comments are cleared from the gradebook only. Check the quiz in SpeedGrader.")
	}

	roster, err := s.directStudents(ctx, course.ID)
	if err != nil {
		return report, err
	}
	sort.Slice(roster, func(i, j int) bool { return roster[i].UserID < roster[j].UserID })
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

	shared := assignment.GroupCategoryID != nil && *assignment.GroupCategoryID > 0 &&
		(assignment.GradeGroupStudentsIndividually == nil || !*assignment.GradeGroupStudentsIndividually)
	var groups []directGroup
	if shared {
		if groups, err = s.directGroups(ctx, course.ID, *assignment.GroupCategoryID, roster); err != nil {
			return report, fmt.Errorf("read assignment groups: %w", err)
		}
	}
	inGroup := map[int64]bool{}
	var units []*clearUnit
	for i := range groups {
		if len(groups[i].members) == 0 {
			continue
		}
		u := &clearUnit{group: &groups[i]}
		for _, m := range groups[i].members {
			inGroup[m.UserID] = true
			u.members = append(u.members, clearMember{user: m.UserID, st: m})
		}
		units = append(units, u)
	}
	for _, st := range roster {
		if !inGroup[st.UserID] {
			units = append(units, &clearUnit{members: []clearMember{{user: st.UserID, st: st}}})
		}
	}
	sort.SliceStable(units, func(i, j int) bool { return units[i].members[0].user < units[j].members[0].user })

	for _, u := range units {
		s.planClearUnit(ctx, u, subs, assignment, clearGrades, clearComments, s.Config.Aliases)
	}
	finish := func() {
		report.Counts = map[string]int{}
		for _, u := range units {
			report.Rows = append(report.Rows, u.row)
			report.Counts[u.row.Status]++
		}
		report.Notes = withStoppedNote(report.Notes, report.Counts)
	}
	if preview {
		finish()
		return report, nil
	}

	for _, u := range units {
		if u.row.Status != "change" {
			continue
		}
		if StopRequested() {
			u.row.Status = statusNotStarted
			continue
		}
		s.applyClearUnit(ctx, u, assignment)
	}

	// Read the submissions back: a cleared grade or deleted comment that is
	// still present is reported, not assumed.
	after, readErr := read()
	for _, u := range units {
		if u.row.Status != "changed" {
			continue
		}
		if readErr != nil {
			u.row.Status, u.row.Reason = "uncertain", "Canvas accepted the change but a fresh read failed; check this student in the gradebook"
			continue
		}
		if u.gradeUser != 0 {
			if g := after[u.gradeUser].Grade; g != nil && *g != "" {
				u.row.Status, u.row.Reason = "held", fmt.Sprintf("Canvas still shows grade %s after clearing; check in SpeedGrader", *g)
				continue
			}
		}
	members:
		for _, m := range u.members {
			for _, c := range after[m.user].Comments {
				if c.AuthorID != m.user && clearWorkHas(m.comments, c.ID) {
					u.row.Status, u.row.Reason = "held", "a teacher comment is still present after deleting; check in SpeedGrader"
					break members
				}
			}
		}
	}
	finish()
	return report, nil
}

func (s *Service) planClearUnit(ctx context.Context, u *clearUnit, subs map[int64]Submission, assignment Assignment, clearGrades, clearComments, aliases bool) {
	row := DirectRow{Flags: []string{}}
	label := func(st workspace.Student) string {
		if aliases {
			return st.Alias
		}
		return st.Name
	}
	hold := func(reason string) { row.Status, row.Reason = "held", reason }
	changes, anySub := false, false
	var rep int64
	for i := range u.members {
		m := &u.members[i]
		sub, ok := subs[m.user]
		current := map[string]any{}
		if !ok {
			current["submission"] = "none"
		} else {
			anySub = true
			if locked, err := s.scoringLock(assignment.CourseID, assignment.ID, m.user, sub.Attempt); err != nil {
				hold("scoring locks could not be checked: " + err.Error())
			} else if locked {
				row.Flags = appendUniqueFlag(row.Flags, "locked")
			}
			if sub.Excused {
				row.Flags = appendUniqueFlag(row.Flags, "excused")
				current["excused"] = true
			}
			if clearGrades && sub.Grade != nil && *sub.Grade != "" && !sub.Excused {
				current["grade"] = *sub.Grade
				if rep == 0 {
					rep = m.user
					u.gradeBefore = *sub.Grade
				}
			}
			if clearComments {
				kept := 0
				for _, c := range sub.Comments {
					// A student's own comments are their work, not the teacher's.
					if c.AuthorID == m.user {
						kept++
						continue
					}
					m.comments = append(m.comments, c.ID)
				}
				current["teacher_comments"] = len(m.comments)
				if kept > 0 {
					current["student_comments_kept"] = kept
				}
			}
		}
		if len(m.comments) > 0 {
			changes = true
		}
		u.row.Members = append(u.row.Members, DirectMember{StudentRef: m.st.Ref, Alias: label(m.st), Current: current})
	}
	u.gradeUser = rep
	if rep != 0 {
		changes = true
	}
	row.Requested = map[string]any{"clear_grade": clearGrades, "delete_teacher_comments": clearComments}
	if u.group != nil {
		row.Group = fmt.Sprintf("%d: %s", u.group.id, u.group.name)
		if rep != 0 {
			row.Flags = appendUniqueFlag(row.Flags, "group_write")
			if err := s.checkDirectGroupAudience(ctx, assignment.CourseID, assignment.ID, rep, u.group); err != nil {
				hold(err.Error())
			}
		}
	} else {
		m := u.row.Members[0]
		row.StudentRef, row.Alias = m.StudentRef, m.Alias
		row.Current = m.Current
	}
	members := u.row.Members
	u.row = row
	u.row.Members = members
	if u.group == nil {
		u.row.Members = nil // a single student's detail is on the row itself
	}
	switch {
	case u.row.Status == "held":
	case !anySub || !changes:
		u.row.Status = "nothing"
	default:
		u.row.Status = "change"
	}
}

func (s *Service) applyClearUnit(ctx context.Context, u *clearUnit, assignment Assignment) {
	fail := func(what string, err error) {
		u.row.Status, u.row.Reason = "held", what+": "+err.Error()
		if failedOutcome(err).Status == "uncertain" {
			u.row.Status, u.row.Reason = "uncertain", "the write may have landed; check the gradebook before repeating it"
		}
	}
	base := func(user int64) string {
		return fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions/%d", assignment.CourseID, assignment.ID, user)
	}
	if u.gradeUser != 0 {
		if e := s.Client.Write(ctx, "PUT", base(u.gradeUser), map[string]any{"submission": map[string]any{"posted_grade": ""}}, nil); e != nil {
			fail("Canvas did not clear the grade", e)
			return
		}
	}
	for _, m := range u.members {
		for _, id := range m.comments {
			if e := s.Client.Write(ctx, "DELETE", fmt.Sprintf("%s/comments/%d", base(m.user), id), nil, nil); e != nil {
				fail("Canvas did not delete a comment", e)
				return
			}
		}
	}
	u.row.Status = "changed"
}

func clearWorkHas(ids []int64, id int64) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}
