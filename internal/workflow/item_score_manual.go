package workflow

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
)

// ItemScoreTarget is one student's requested points (and optional comment) for
// one item of a New Quiz result.
type ItemScoreTarget struct {
	Student string // student_ref or saved alias
	ItemID  string
	Points  domain.Decimal
	Comment string // plain text; empty leaves the item's comment as it is
}

// ItemScoreRow is one target's plan or outcome.
type ItemScoreRow struct {
	StudentRef string `json:"student_ref"`
	Alias      string `json:"alias"`
	ItemID     string `json:"item_id"`
	Status     string `json:"status"` // change, nothing, changed, held, uncertain
	Current    string `json:"current,omitempty"`
	New        string `json:"new,omitempty"`
	QuizTotal  string `json:"quiz_total,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

type ItemScoreReport struct {
	Course         string         `json:"course"`
	AssignmentID   int64          `json:"assignment_id"`
	AssignmentName string         `json:"assignment_name,omitempty"`
	Preview        bool           `json:"preview"`
	Counts         map[string]int `json:"counts,omitempty"`
	Rows           []ItemScoreRow `json:"students"`
}

// SetItemScores sets one item's points and comment on named students' New Quiz
// results, as a teacher does in SpeedGrader: the manual path when post_results
// holds a student. Targets for the same student are saved together in one
// write; every other item and the fudge points go back as Canvas has them.
// Preview writes nothing; a write is never retried.
func (s *Service) SetItemScores(ctx context.Context, nickname string, assignmentID int64, targets []ItemScoreTarget, preview bool) (ItemScoreReport, error) {
	report := ItemScoreReport{Preview: preview, AssignmentID: assignmentID}
	if len(targets) == 0 {
		return report, fmt.Errorf("name at least one student, item and points")
	}
	t, err := s.openQuizTarget(ctx, nickname, assignmentID, "item scores", &report.Course, &report.AssignmentName)
	if err != nil {
		return report, err
	}
	// Group by student, keeping the order given.
	var order []int64
	groups := map[int64][]ItemScoreTarget{}
	rows := map[int64][]*ItemScoreRow{}
	for _, tg := range targets {
		row := &ItemScoreRow{ItemID: strings.TrimSpace(tg.ItemID), New: trimZeros(tg.Points.String())}
		var userID int64
		want := strings.TrimSpace(tg.Student)
		for i := range t.roster {
			if strings.EqualFold(want, t.roster[i].Ref) || strings.EqualFold(want, t.roster[i].Alias) {
				userID = t.roster[i].UserID
				row.StudentRef, row.Alias = t.roster[i].Ref, t.roster[i].Alias
				if !t.s.Config.Aliases {
					row.Alias = t.roster[i].Name
				}
			}
		}
		if userID == 0 {
			row.StudentRef, row.Status, row.Reason = want, "held", "not an active student in this course; check the student_ref or alias"
			rows[0] = append(rows[0], row)
			continue
		}
		if tg.Points.Sign() < 0 {
			row.Status, row.Reason = "held", "item points cannot be negative; use set_fudge_points for an adjustment"
			rows[0] = append(rows[0], row)
			continue
		}
		if _, ok := groups[userID]; !ok {
			order = append(order, userID)
		}
		groups[userID] = append(groups[userID], tg)
		rows[userID] = append(rows[userID], row)
	}
	report.Rows = nil
	report.Rows = append(report.Rows, derefRows(rows[0])...)
	sessions := &quizSessions{}
	for _, userID := range order {
		rs := rows[userID]
		t.s.setItems(ctx, rs, groups[userID], t.course.ID, t.quiz, userID, t.byUser[userID], sessions, preview)
		report.Rows = append(report.Rows, derefRows(rs)...)
	}
	report.Counts = map[string]int{}
	for _, r := range report.Rows {
		report.Counts[r.Status]++
	}
	return report, nil
}

func derefRows(in []*ItemScoreRow) []ItemScoreRow {
	out := make([]ItemScoreRow, len(in))
	for i, r := range in {
		out[i] = *r
	}
	return out
}

func (s *Service) setItems(ctx context.Context, rows []*ItemScoreRow, targets []ItemScoreTarget, courseID int64, quiz Assignment, userID int64, sub Submission, sessions *quizSessions, preview bool) {
	holdAll := func(reason string) {
		for _, r := range rows {
			r.Status, r.Reason = "held", reason
		}
	}
	if sub.UserID == 0 {
		holdAll("Canvas has no submission for this student")
		return
	}
	if sub.Excused {
		holdAll("excused; nothing to score")
		return
	}
	ps, qs := newQuizSessionIDs(sub)
	if ps == "" {
		holdAll("Canvas did not report a quiz attempt for this student; nothing to score")
		return
	}
	if reason := s.scoringLockHold(courseID, quiz.ID, userID, sub.Attempt); reason != "" {
		holdAll(reason)
		return
	}
	session, err := sessions.get(ctx, s, courseID, quiz.ID)
	var g *canvas.NewQuizGrading
	if err == nil {
		g, err = session.Grading(ctx, ps, qs)
	}
	if err != nil {
		holdAll("could not read the current quiz result: " + err.Error())
		return
	}
	scores, comments := map[string]string{}, map[string]string{}
	changing := false
	for i, tg := range targets {
		r := rows[i]
		id := strings.TrimSpace(tg.ItemID)
		cur, ok := g.Item(id)
		switch {
		case !ok:
			r.Status, r.Reason = "held", "item "+id+" is not in this student's quiz result (a blank answer has no row; Canvas already counts it as 0)"
			continue
		case cur.Attempt != strconv.Itoa(sub.Attempt):
			r.Status, r.Reason = "held", fmt.Sprintf("the quiz result is for attempt %s, not the current attempt %d", cur.Attempt, sub.Attempt)
			continue
		}
		if _, dup := scores[id]; dup {
			r.Status, r.Reason = "held", "item named twice for this student"
			continue
		}
		r.Current = trimZeros(cur.Score)
		r.QuizTotal = quizTotal(g)
		newComment := ""
		if text := strings.TrimSpace(tg.Comment); text != "" {
			newComment = commentHTML(text)
		}
		if sameNumber(cur.Score, tg.Points.String()) && (newComment == "" || newComment == cur.Comment) {
			r.Status = "nothing"
			continue
		}
		r.Status = "change"
		scores[id] = tg.Points.String()
		if newComment != "" {
			comments[id] = newComment
		}
		changing = true
	}
	if preview || !changing {
		return
	}
	_, err = g.PostScores(ctx, scores, comments)
	if err != nil {
		o := failedOutcome(err)
		for _, r := range rows {
			if r.Status != "change" {
				continue
			}
			r.Status, r.Reason = "held", "Canvas did not save the item points: "+err.Error()
			if o.Status == "uncertain" {
				r.Status, r.Reason = "uncertain", "the save may have landed; check SpeedGrader before repeating it"
			}
		}
		return
	}
	for _, r := range rows {
		if r.Status == "change" {
			r.Status, r.QuizTotal = "changed", quizTotal(g)
		}
	}
}
