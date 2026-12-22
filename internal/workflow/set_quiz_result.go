package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"time"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
)

type SetQuizResultInput struct {
	Course       string          `json:"course"`
	AssignmentID int64           `json:"assignment_id"`
	Rows         []QuizResultRow `json:"rows"`
	Preview      bool            `json:"preview,omitempty"`
}

type QuizResultRow struct {
	Student         string           `json:"student"`
	Attempt         *int             `json:"attempt,omitempty"`
	ExpectedVersion string           `json:"expected_version,omitempty"`
	FudgePoints     string           `json:"fudge_points,omitempty"`
	Items           []QuizItemChange `json:"items,omitempty"`
	// Comment is a whole-quiz submission comment sent on the attempt after the
	// result is saved, so each adjustment carries its explanation.
	Comment string `json:"comment,omitempty"`
}

type QuizItemChange struct {
	ItemID  string  `json:"item_id"`
	Points  string  `json:"points"`
	Comment *string `json:"comment,omitempty"`
}

func (s *Service) SetQuizResult(ctx context.Context, in SetQuizResultInput) (DirectReport, error) {
	report := DirectReport{AssignmentID: in.AssignmentID, Preview: in.Preview, Rows: []DirectRow{}, Notes: []string{}}
	if len(in.Rows) == 0 {
		return report, fmt.Errorf("name at least one student and a quiz result change")
	}
	course, err := s.Course(in.Course)
	if err != nil {
		return report, err
	}
	report.Course = course.Nickname
	quiz, err := GetAssignment(ctx, s.Client, course.ID, in.AssignmentID)
	if err != nil {
		return report, err
	}
	switch {
	case !quiz.NewQuiz:
		return report, fmt.Errorf("%q is not a New Quiz", quiz.Name)
	case quiz.Anonymous || quiz.Moderated:
		return report, fmt.Errorf("%q uses anonymous or moderated grading", quiz.Name)
	case quiz.InClosedGradingPeriod:
		return report, fmt.Errorf("%q is in a closed grading period", quiz.Name)
	}
	roster, err := s.directStudents(ctx, course.ID)
	if err != nil {
		return report, err
	}
	subs, err := Submissions(ctx, s.Client, course.ID, in.AssignmentID, true)
	if err != nil {
		return report, err
	}
	byUser := make(map[int64]Submission, len(subs))
	for _, sub := range subs {
		byUser[sub.UserID] = sub
	}
	var teacherID int64
	for _, input := range in.Rows {
		if input.Comment != "" {
			if teacherID, err = s.currentTeacherID(ctx); err != nil {
				return report, err
			}
			break
		}
	}
	counts := map[int64]int{}
	for _, input := range in.Rows {
		if student := roster.resolve(input.Student); student != nil {
			counts[student.UserID]++
		}
	}
	sessions := &quizSessions{}
	for _, input := range in.Rows {
		row := DirectRow{Flags: []string{}}
		student := roster.resolve(input.Student)
		switch {
		case student == nil:
			row.Status, row.Reason = "held", "not an active student in this course; check the student_ref or alias"
		case counts[student.UserID] > 1:
			row.StudentRef, row.Alias = student.Ref, student.Alias
			row.Status, row.Reason = "held", "student named twice; give each student one row"
		case StopRequested():
			row.StudentRef, row.Alias = student.Ref, student.Alias
			row.Status = statusNotStarted
		default:
			row.StudentRef, row.Alias = student.Ref, student.Alias
			s.setQuizResultRow(ctx, &row, input, course.ID, quiz, student.UserID, byUser[student.UserID], sessions, in.Preview, teacherID)
		}
		report.Rows = append(report.Rows, row)
	}
	report.countRows()
	return report, nil
}

func (s *Service) setQuizResultRow(ctx context.Context, row *DirectRow, input QuizResultRow, courseID int64, quiz Assignment, userID int64, sub Submission, sessions *quizSessions, preview bool, teacherID int64) {
	hold := func(reason string) { row.Status, row.Reason = "held", reason }
	if sub.UserID == 0 {
		hold("Canvas has no submission for this student")
		return
	}
	ps, qs := newQuizSessionIDs(sub)
	if ps == "" {
		hold("Canvas did not report a quiz attempt for this student")
		return
	}
	if input.Attempt != nil && *input.Attempt != sub.Attempt {
		hold(fmt.Sprintf("attempt is now %d, not %d", sub.Attempt, *input.Attempt))
		return
	}
	if input.FudgePoints == "" && len(input.Items) == 0 {
		hold("name fudge points or at least one item")
		return
	}
	locked, err := s.scoringLock(courseID, quiz.ID, userID, sub.Attempt)
	if err != nil {
		hold("scoring locks could not be checked: " + err.Error())
		return
	}
	if locked {
		row.Flags = append(row.Flags, "locked")
	}
	if sub.Excused {
		row.Flags = append(row.Flags, "excused")
	}
	session, err := sessions.get(ctx, s, courseID, quiz.ID)
	var g *canvas.NewQuizGrading
	if err == nil {
		g, err = session.Grading(ctx, ps, qs)
	}
	if err != nil {
		hold("could not read the current quiz result: " + err.Error())
		return
	}
	if resultAttemptConflict(g, sub.Attempt) != "" {
		hold("the quiz result does not match the current attempt")
		return
	}
	currentFudge, err := quizFudge(g)
	if err != nil {
		hold(err.Error())
		return
	}
	row.Current = map[string]any{"version": g.ResultID}
	row.Requested = map[string]any{}
	total, err := domain.ParseDecimal(g.Score)
	if err != nil {
		hold("the quiz result did not report a readable total")
		return
	}
	row.Current["quiz_total"] = quizTotal(g)
	resulting := total.Rat()
	changed := false
	var fudge domain.Decimal
	if input.FudgePoints != "" {
		fudge, err = domain.ParseDecimal(input.FudgePoints)
		if err != nil {
			hold("fudge points must be a decimal")
			return
		}
		row.Current["fudge_points"] = trimZeros(currentFudge.String())
		row.Requested["fudge_points"] = trimZeros(fudge.String())
		if currentFudge.Cmp(fudge) != 0 {
			changed = true
			resulting.Add(resulting, new(big.Rat).Sub(fudge.Rat(), currentFudge.Rat()))
		}
	}
	scores, comments, seenItems := map[string]string{}, map[string]string{}, map[string]bool{}
	currentItems, requestedItems := map[string]any{}, map[string]any{}
	for _, item := range input.Items {
		id := strings.TrimSpace(item.ItemID)
		if seenItems[id] {
			hold("item named twice for this student")
			return
		}
		seenItems[id] = true
		points, err := domain.ParseDecimal(item.Points)
		if err != nil || points.Sign() < 0 {
			hold("item points must be a non-negative decimal")
			return
		}
		current, ok := g.Item(id)
		if !ok {
			hold("item " + id + " is not in this student's result; a blank answer has no row and already counts 0")
			return
		}
		oldPoints := domain.MustDecimal("0")
		if current.Score != "" {
			oldPoints, err = domain.ParseDecimal(current.Score)
		}
		if err != nil {
			hold("item " + id + " has unreadable current points")
			return
		}
		encodedPoints, err := json.Marshal(points)
		if err != nil {
			hold("item points could not be encoded: " + err.Error())
			return
		}
		currentItem := map[string]any{"points": trimZeros(oldPoints.String())}
		requestedItem := map[string]any{"points": trimZeros(points.String())}
		if item.Comment != nil {
			comment := ""
			if *item.Comment != "" {
				comment = commentHTML(*item.Comment)
			}
			currentItem["comment"], requestedItem["comment"] = current.Comment, *item.Comment
			comments[id] = comment
			changed = changed || current.Comment != comment
		}
		currentItems[id], requestedItems[id] = currentItem, requestedItem
		if oldPoints.Cmp(points) != 0 || current.Score == "" {
			scores[id] = string(encodedPoints)
			changed = true
			resulting.Add(resulting, new(big.Rat).Sub(points.Rat(), oldPoints.Rat()))
		}
		if possible, err := domain.ParseDecimal(current.PointsPossible); err == nil && points.Cmp(possible) > 0 {
			row.Flags = appendUniqueFlag(row.Flags, "above_points_possible")
		}
	}
	if len(input.Items) != 0 {
		row.Current["items"], row.Requested["items"] = currentItems, requestedItems
	}
	row.Requested["quiz_total"] = trimZeros(resulting.FloatString(256))
	quizPossible, quizErr := domain.ParseDecimal(g.PointsPossible)
	assignmentPossible, assignmentErr := domain.ParseDecimal(quiz.Points.String())
	if quizErr == nil && assignmentErr == nil && quizPossible.Cmp(assignmentPossible) != 0 {
		row.Flags = append(row.Flags, "scales_differ")
		row.Current["quiz_points_possible"] = trimZeros(quizPossible.String())
		row.Current["assignment_points_possible"] = trimZeros(assignmentPossible.String())
	}
	if resulting.Cmp(total.Rat()) < 0 {
		row.Flags = append(row.Flags, "lowers_grade")
	}
	if quizErr == nil && resulting.Cmp(quizPossible.Rat()) > 0 {
		row.Flags = appendUniqueFlag(row.Flags, "above_points_possible")
	}
	commentNeeded := false
	if input.Comment != "" {
		present := false
		for _, c := range sub.Comments {
			if c.AuthorID == teacherID && c.Comment == input.Comment {
				present = true
				break
			}
		}
		row.Current["comment_present"], row.Requested["comment"] = present, input.Comment
		commentNeeded = !present
	}
	if !changed && !commentNeeded {
		row.Status = "nothing"
		return
	}
	if changed && input.ExpectedVersion != "" && input.ExpectedVersion != g.ResultID {
		hold("saved in SpeedGrader since; pull again")
		return
	}
	if preview {
		row.Status = "change"
		return
	}
	path := fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions/%d", courseID, quiz.ID, userID)
	if !changed {
		// The result already holds the requested values (an earlier run saved
		// it); send only its explanation.
		if s.sendQuizComment(ctx, row, path, input.Comment, sub.Attempt) {
			row.Status = "changed"
		}
		return
	}
	if err := setQuizFudge(g, input.FudgePoints); err != nil {
		hold(err.Error())
		return
	}
	version, err := g.PostScores(ctx, scores, comments)
	if err != nil {
		row.Status, row.Reason = "held", "Canvas did not save the quiz result: "+err.Error()
		if failedOutcome(err).Status == "uncertain" {
			row.Status, row.Reason = "uncertain", "the save may have landed; check SpeedGrader before repeating it"
		}
		return
	}
	row.Status = "changed"
	row.Observed = map[string]any{"version": version, "quiz_total": quizTotal(g)}
	if commentNeeded && !s.sendQuizComment(ctx, row, path, input.Comment, sub.Attempt) {
		row.Reason = "the quiz result was saved; " + row.Reason
		return
	}
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		row.Observed["gradebook_note"] = "gradebook score was not read: " + ctx.Err().Error()
		return
	case <-timer.C:
	}
	fresh, err := GetSubmission(ctx, s.Client, courseID, quiz.ID, userID)
	if err != nil {
		row.Observed["gradebook_note"] = "gradebook score could not be read: " + err.Error()
		return
	}
	if fresh.Score == nil {
		row.Observed["gradebook_score"] = nil
	} else {
		row.Observed["gradebook_score"] = fresh.Score.String()
	}
}

func quizFudge(g *canvas.NewQuizGrading) (domain.Decimal, error) {
	raw := strings.TrimSpace(string(g.FudgePoints))
	if raw == "null" {
		return domain.MustDecimal("0"), nil
	}
	if raw == "" {
		return domain.Decimal{}, fmt.Errorf("the quiz result did not report its fudge points")
	}
	d, err := domain.ParseDecimal(raw)
	if err != nil {
		return domain.Decimal{}, fmt.Errorf("the quiz result's fudge points could not be read")
	}
	return d, nil
}
func setQuizFudge(g *canvas.NewQuizGrading, raw string) error {
	if raw == "" {
		return nil
	}
	value, err := domain.ParseDecimal(raw)
	if err != nil {
		return fmt.Errorf("fudge points must be a decimal")
	}
	if value.Sign() == 0 {
		g.FudgePoints = json.RawMessage("null")
		return nil
	}
	g.FudgePoints, err = json.Marshal(value)
	return err
}

func (s *Service) sendQuizComment(ctx context.Context, row *DirectRow, path, text string, attempt int) bool {
	if err := s.Client.Write(ctx, "PUT", path, map[string]any{"comment": s.commentFields(text, attempt)}, nil); err != nil {
		row.Status, row.Reason = "held", "the comment was refused: "+err.Error()
		if failedOutcome(err).Status == "uncertain" {
			row.Status, row.Reason = "uncertain", "the comment may have landed; check before repeating it"
		}
		return false
	}
	return true
}
