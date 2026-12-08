package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

// FudgeTarget is one student's requested fudge points on a New Quiz: the
// exact value the quiz result should hold. Zero removes them.
type FudgeTarget struct {
	Student string // student_ref or saved alias
	Points  domain.Decimal
}

// FudgePointsRow is one student's plan or outcome for SetFudgePoints.
type FudgePointsRow struct {
	StudentRef string `json:"student_ref"`
	Alias      string `json:"alias"`
	Status     string `json:"status"` // change, nothing, changed, held, uncertain
	Current    string `json:"current,omitempty"`
	New        string `json:"new,omitempty"`
	QuizTotal  string `json:"quiz_total,omitempty"` // X/Y: before in a preview, as Canvas returned it after a write
	Reason     string `json:"reason,omitempty"`
}

type FudgePointsReport struct {
	Course         string           `json:"course"`
	AssignmentID   int64            `json:"assignment_id"`
	AssignmentName string           `json:"assignment_name,omitempty"`
	Preview        bool             `json:"preview"`
	Counts         map[string]int   `json:"counts,omitempty"`
	Rows           []FudgePointsRow `json:"students"`
	Notes          []string         `json:"notes,omitempty"`
}

// SetFudgePoints sets, changes or removes the fudge points on named students'
// New Quiz results, as a teacher does in SpeedGrader. It sends SpeedGrader's
// result save with every item as read and only fudge_points changed, at most
// once per student and never retried. Preview writes nothing.
func (s *Service) SetFudgePoints(ctx context.Context, nickname string, assignmentID int64, targets []FudgeTarget, preview bool) (FudgePointsReport, error) {
	report := FudgePointsReport{Preview: preview, AssignmentID: assignmentID}
	if len(targets) == 0 {
		return report, fmt.Errorf("name at least one student and the fudge points to set")
	}
	t, err := s.openQuizTarget(ctx, nickname, assignmentID, "fudge points", &report.Course, &report.AssignmentName)
	if err != nil {
		return report, err
	}
	s, course, assignment, roster, byUser := t.s, t.course, t.quiz, t.roster, t.byUser
	sessions := &quizSessions{}
	planned := map[int64]bool{}
	for _, t := range targets {
		row := FudgePointsRow{New: trimZeros(t.Points.String())}
		var st *workspace.Student
		want := strings.TrimSpace(t.Student)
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
			row.Status, row.Reason = "held", "named twice; give each student one value"
			report.Rows = append(report.Rows, row)
			continue
		}
		planned[st.UserID] = true
		s.setFudge(ctx, &row, course.ID, assignment, st.UserID, byUser[st.UserID], t.Points, sessions, preview)
		report.Rows = append(report.Rows, row)
	}
	report.Counts = map[string]int{}
	for _, r := range report.Rows {
		report.Counts[r.Status]++
	}
	report.Notes = append(report.Notes, "Fudge points count in the quiz's own points, as in SpeedGrader; Canvas applies any late deduction after them.")
	if !preview && report.Counts["changed"] > 0 {
		report.Notes = append(report.Notes, "Any earlier \"Score: X/Y\" comment still shows the total from before this change.")
	}
	return report, nil
}

// quizTarget is what a per-student New Quiz result change needs.
type quizTarget struct {
	s      *Service
	course domain.Course
	quiz   Assignment
	roster []workspace.Student
	byUser map[int64]Submission
}

// openQuizTarget checks the course and quiz allow result changes and reads the
// roster and submissions; what names the change in refusals.
func (outer *Service) openQuizTarget(ctx context.Context, nickname string, assignmentID int64, what string, courseName, quizName *string) (*quizTarget, error) {
	course, err := outer.Course(nickname)
	if err != nil {
		return nil, err
	}
	*courseName = course.Nickname
	s, err := outer.ForCourse(ctx, course)
	if err != nil {
		return nil, err
	}
	if _, owned, e := outer.Owned(course); e != nil {
		return nil, e
	} else if owned {
		return nil, fmt.Errorf("this course is team-taught (owner set); changing %s is not supported there yet, so nothing was written", what)
	}
	assignment, err := GetAssignment(ctx, s.Client, course.ID, assignmentID)
	if err != nil {
		return nil, err
	}
	*quizName = assignment.Name
	switch {
	case !assignment.NewQuiz:
		return nil, fmt.Errorf("%q is not a New Quiz; %s exist only on New Quiz results", assignment.Name, what)
	case assignment.Anonymous || assignment.Moderated:
		return nil, fmt.Errorf("%q uses anonymous or moderated grading, which isn't supported", assignment.Name)
	case assignment.InClosedGradingPeriod:
		return nil, fmt.Errorf("%q is in a closed grading period", assignment.Name)
	}

	students, err := workspace.OpenStudents(s.Root)
	if err != nil {
		return nil, err
	}
	enrollments, err := StudentEnrollments(ctx, s.Client, course.ID)
	if err != nil {
		return nil, err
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
			return nil, e
		}
		roster = append(roster, st)
	}
	if err = students.Save(); err != nil {
		return nil, err
	}
	subs, err := Submissions(ctx, s.Client, course.ID, assignmentID, true)
	if err != nil {
		return nil, err
	}
	byUser := map[int64]Submission{}
	for _, sub := range subs {
		byUser[sub.UserID] = sub
	}

	return &quizTarget{s: s, course: course, quiz: assignment, roster: roster, byUser: byUser}, nil
}

func (s *Service) setFudge(ctx context.Context, row *FudgePointsRow, courseID int64, assignment Assignment, userID int64, sub Submission, target domain.Decimal, sessions *quizSessions, preview bool) {
	hold := func(reason string) { row.Status, row.Reason = "held", reason }
	if sub.UserID == 0 {
		hold("Canvas has no submission for this student")
		return
	}
	if sub.Excused {
		hold("excused; nothing to adjust")
		return
	}
	ps, qs := newQuizSessionIDs(sub)
	if ps == "" {
		hold("Canvas did not report a quiz attempt for this student; nothing to adjust")
		return
	}
	if reason := s.scoringLockHold(courseID, assignment.ID, userID, sub.Attempt); reason != "" {
		hold(reason)
		return
	}
	session, err := sessions.get(ctx, s, courseID, assignment.ID)
	var g *canvas.NewQuizGrading
	if err == nil {
		g, err = session.Grading(ctx, ps, qs)
	}
	if err != nil {
		hold("could not read the current quiz result: " + err.Error())
		return
	}
	if g.FudgePoints == nil {
		hold("the quiz result did not report its fudge points; change them in SpeedGrader")
		return
	}
	current := domain.MustDecimal("0")
	if raw := strings.TrimSpace(string(g.FudgePoints)); raw != "null" {
		d, e := domain.ParseDecimal(raw)
		if e != nil {
			hold("the quiz result's fudge points could not be read; change them in SpeedGrader")
			return
		}
		current = d
	}
	row.Current = trimZeros(current.String())
	row.QuizTotal = quizTotal(g)
	if prior := priorFloorRaise(sub, attemptRef(sub)); prior.Sign() > 0 {
		row.Reason = fmt.Sprintf("includes the Engine's honest-effort raise of +%s; a later honest_effort re-score holds if the fudge points end up below that", trimZeros(prior.String()))
	}
	if current.Cmp(target) == 0 {
		row.Status = "nothing"
		return
	}
	if preview {
		row.Status = "change"
		if total, e := domain.ParseDecimal(g.Score); e == nil && g.PointsPossible != "" {
			after := new(big.Rat).Add(new(big.Rat).Sub(total.Rat(), current.Rat()), target.Rat())
			row.QuizTotal = fmt.Sprintf("%s/%s, %s after", trimZeros(g.Score), trimZeros(g.PointsPossible), trimZeros(domain.RoundRat(after, 2).String()))
		}
		return
	}
	// Removing sends null, the state of a result that never had fudge points.
	g.FudgePoints = json.RawMessage("null")
	if target.Sign() != 0 {
		g.FudgePoints = json.RawMessage(target.String())
	}
	if _, err := g.PostScores(ctx, nil, nil); err != nil {
		o := failedOutcome(err)
		row.Status, row.Reason = "held", "Canvas did not save the fudge points: "+err.Error()
		if o.Status == "uncertain" {
			row.Status, row.Reason = "uncertain", "the save may have landed; check SpeedGrader before repeating it"
		}
		return
	}
	row.Status, row.QuizTotal = "changed", quizTotal(g)
}
