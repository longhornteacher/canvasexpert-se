package workflow

import (
	"context"
	"encoding/json"

	"fmt"
	"html"
	"math/big"
	"net/url"

	"sort"
	"strconv"
	"strings"
	"sync"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/render"
	"canvasexpertse/internal/workspace"
)

// postItemScores writes each part's item points and item comment into the
// New Quiz result before any whole-assignment comment, using the internal
// call SpeedGrader uses. It sends at
// most one write per run: a pending or uncertain write is reconciled against
// the quiz result and never repeated blindly, and a grade someone entered in
// Canvas since the pull is not overwritten.
func (s *Service) postItemScores(ctx context.Context, doc *domain.ResultsDocument, c *domain.CommentOnlyOperation, v domain.ValidatedStudent, source postSource, live Submission, sessions *quizSessions, save func() error) error {
	o := &c.ItemScoresOutcome
	parts, err := partPoints(doc, source.writtenItems, v.Interpretation)
	if err != nil {
		return err
	}
	items := render.QuizItems(*doc.Basis(), v.Interpretation, c.Components, parts)
	want, comments := map[string]string{}, map[string]string{}
	// blank holds the items of parts the student left blank (evidence missing):
	// a blank essay has no row in the quiz result, so it is scored 0 by
	// Canvas and skipped here instead of holding the student.
	blank := map[string]bool{}
	evidence := map[string]string{}
	for _, cs := range c.Components {
		evidence[cs.Key] = cs.Evidence
	}
	for _, ic := range v.Interpretation.Components {
		if ic.ItemID == "" && evidence[ic.Key] == "missing" {
			continue
		}
		entry := ""
		for _, item := range source.writtenItems {
			if ic.ItemID == item.ItemID || ic.ItemID == item.EntryID {
				entry = item.EntryID
				if entry == "" {
					entry = item.ItemID
				}
			}
		}
		if _, dup := want[entry]; dup {
			holdOutcome(o, fmt.Sprintf("two parts score item %s; give each written item one part", ic.ItemID))
			return save()
		}
		want[entry] = items[ic.Key].Points.String()
		if evidence[ic.Key] == "missing" {
			blank[entry] = true
		}
		if text := workspace.ReplaceStudentName(items[ic.Key].Comment, source.student); text != "" {
			comments[entry] = commentHTML(text)
		}
	}

	ps, qs := newQuizSessionIDs(live)
	if ps == "" {
		holdOutcome(o, "Canvas did not report this attempt's quiz session; enter the item points in SpeedGrader")
		return save()
	}
	if sessions == nil {
		sessions = &quizSessions{}
	}
	var g *canvas.NewQuizGrading
	session, err := sessions.get(ctx, s, doc.Assignment.CourseID, doc.Assignment.AssignmentID)
	if err == nil {
		g, err = session.Grading(ctx, ps, qs)
	}
	if err != nil {
		holdOutcome(o, "could not read the current quiz result: "+err.Error())
		return save()
	}
	// A question edited after this attempt was submitted keeps the attempt's
	// answer under its earlier item ID; the pull recorded it on the response.
	// The points go to that item. When the result also carries an ungraded
	// row for the current item (no answer), that row is scored 0, or New
	// Quizzes keeps the attempt in Needs Grading.
	var emptied []string
	for entry := range want {
		actual := earlierItemID(source.writtenItems, source.work.Current.WrittenResponses, entry)
		if _, ok := g.Item(actual); actual == "" || actual == entry || !ok {
			continue
		}
		if _, dup := want[actual]; dup {
			continue
		}
		want[actual], comments[actual], blank[actual] = want[entry], comments[entry], blank[entry]
		delete(want, entry)
		delete(comments, entry)
		delete(blank, entry)
		if current, ok := g.Item(entry); ok && (current.GradeStatus != "graded" || !sameNumber(current.Score, "0")) {
			emptied = append(emptied, entry)
		}
	}
	for _, entry := range emptied {
		current, _ := g.Item(entry)
		want[entry], comments[entry] = "0", current.Comment
	}
	// A written item no part names keeps the whole attempt in Canvas's
	// pending review while its row is ungraded, even at 0 points. A 0-point
	// item (a choice or reflection outside the rubric) is scored 0 in the same
	// save; an answered item worth points holds, since no part judged it.
	var cleared []string
	for _, item := range source.writtenItems {
		entry := writtenEntry(item)
		if _, named := want[entry]; named {
			continue
		}
		row := entry
		if earlier := earlierItemID(source.writtenItems, source.work.Current.WrittenResponses, entry); earlier != "" {
			if _, ok := g.Item(earlier); ok {
				row = earlier
			}
		}
		if _, named := want[row]; named {
			continue
		}
		current, ok := g.Item(row)
		if !ok || current.GradeStatus == "graded" {
			continue
		}
		zero := item.Points.IsSet() && item.Points.Sign() == 0 || !item.Points.IsSet() && sameNumber(current.PointsPossible, "0")
		switch {
		case zero:
			want[row], comments[row] = "0", current.Comment
			cleared = append(cleared, row)
		case current.Answered:
			points := trimZeros(item.Points.String())
			holdOutcome(o, fmt.Sprintf("written item %s (%s points) has an answer but no part scores it; add a part for it, or score it in SpeedGrader", entry, points))
			return save()
		}
	}
	sort.Strings(cleared)
	// Blank items the result does not carry are skipped; the rest are written.
	var skipped []string
	for entry := range want {
		if _, ok := g.Item(entry); !ok && blank[entry] {
			delete(want, entry)
			delete(comments, entry)
			skipped = append(skipped, entry)
		}
	}
	sort.Strings(skipped)
	summary := itemScoreSummary(want)
	if len(skipped) > 0 {
		summary += "; blank, not in the quiz result (0): item " + strings.Join(skipped, ", item ")
	}
	if len(cleared) > 0 {
		summary += "; unnamed 0-point written item scored 0 to clear pending review: item " + strings.Join(cleared, ", item ")
	}
	if other := resultAttemptConflict(g, c.Attempt.Attempt); other != "" {
		holdOutcome(o, fmt.Sprintf("the quiz result is for attempt %s, not the pulled attempt %d; pull-work for this student", other, c.Attempt.Attempt))
		return save()
	}
	landed := true
	if c.FudgePoints != "" {
		current, readErr := quizFudge(g)
		if readErr != nil {
			holdOutcome(o, readErr.Error())
			return save()
		}
		landed = sameNumber(c.FudgePoints, current.String())
		summary += "; fudge points " + c.FudgePoints
	}
	for entry, score := range want {
		current, ok := g.Item(entry)
		if !ok {
			holdOutcome(o, "item "+entry+" is not in the current quiz result")
			return save()
		}
		if !sameNumber(current.Score, score) || current.Comment != comments[entry] {
			landed = false
		}
	}
	if landed {
		*o = domain.ActionOutcome{Status: "preserved", PostedText: summary, Message: "the quiz result already shows these item points and comments"}
		if len(want) == 0 {
			o.Message = "no item points to write"
		}
		o.Message += pendingWrittenNote(g, source.writtenItems, source.work.Current.WrittenResponses, want)
		recordQuizComment(c, g, source.student)
		return save()
	}
	if ambiguous(*o) {
		o.Status, o.Message = "uncertain", "item score write remains uncertain; check SpeedGrader before repeating it"
		return save()
	}
	if source.work.ObservedQuizResult == "" {
		holdOutcome(o, "this pull did not record the quiz result version; pull-work for this student")
		return save()
	}
	if g.ResultID != source.work.ObservedQuizResult || !sameScore(live.Score, source.work.ObservedScore) || gradedSince(live.GradedAt, source.work.ObservedGradedAt) {
		holdOutcome(o, "the quiz was graded in Canvas since the pull; not overwritten, pull-work for this student")
		return save()
	}
	if reason := s.scoringLockHold(doc.Assignment.CourseID, doc.Assignment.AssignmentID, source.student.UserID, c.Attempt.Attempt); reason != "" {
		holdOutcome(o, reason)
		return save()
	}
	if err := setQuizFudge(g, c.FudgePoints); err != nil {
		holdOutcome(o, err.Error())
		return save()
	}
	*o = domain.ActionOutcome{Status: "pending", PostedText: summary}
	if err := save(); err != nil {
		return err
	}
	for id, comment := range comments {
		if comment == "" {
			delete(comments, id)
		}
	}
	version, err := g.PostScores(ctx, want, comments)
	if err != nil {
		*o = failedOutcome(err)
		o.PostedText = summary
		return save()
	}
	*o = domain.ActionOutcome{Status: "succeeded", PostedText: summary, Message: "quiz result version " + version}
	o.Message += pendingWrittenNote(g, source.writtenItems, source.work.Current.WrittenResponses, want)
	recordQuizComment(c, g, source.student)
	if id, e := strconv.ParseInt(version, 10, 64); e == nil {
		o.ID = id
	}
	return save()
}

// pendingReviewNote leads the outcome message part naming written items the
// write left ungraded; the post report repeats it after the comment lands.
const pendingReviewNote = "; still pending review in Canvas: "

// pendingWrittenNote names each written item whose row in the result is still
// ungraded after the write (an unanswered unnamed item worth points), since
// Canvas keeps the attempt in Needs Grading until it is scored. g holds the
// rows as read before the write; want is what the write graded.
func pendingWrittenNote(g *canvas.NewQuizGrading, items []domain.WrittenItem, responses []domain.WrittenResponse, want map[string]string) string {
	written := map[string]bool{}
	for _, item := range items {
		written[item.ItemID], written[item.EntryID] = true, true
	}
	for _, r := range responses {
		written[r.QuizItemID] = true
	}
	var pending []string
	for _, id := range g.ItemIDs() {
		if _, graded := want[id]; graded || id == "" {
			continue
		}
		current, _ := g.Item(id)
		if written[id] && current.GradeStatus != "graded" {
			pending = append(pending, "item "+id)
		}
	}
	if len(pending) == 0 {
		return ""
	}
	return pendingReviewNote + strings.Join(pending, ", ") + "; score them in SpeedGrader"
}

// writtenEntry is the result row ID of a written item: its entry ID when the
// pull recorded one.
func writtenEntry(item domain.WrittenItem) string {
	if item.EntryID != "" {
		return item.EntryID
	}
	return item.ItemID
}

// quizSessions opens one native New Quizzes session per assignment on first
// use and shares it across that assignment's students, at pull and at post,
// so a class costs one sign-in instead of one per student. Safe for
// concurrent use.
type quizSessions struct {
	once    sync.Once
	session *canvas.NewQuizSession
	err     error
}

func (r *quizSessions) get(ctx context.Context, s *Service, courseID, assignmentID int64) (*canvas.NewQuizSession, error) {
	r.once.Do(func() { r.session, r.err = s.Client.NewQuizSession(ctx, courseID, assignmentID) })
	return r.session, r.err
}

func quizResultFacts(g *canvas.NewQuizGrading, attempt int) (*domain.QuizResult, string) {
	unknown := &domain.QuizResult{}
	if g == nil || g.ResultID == "" {
		return unknown, "could not read the current quiz result"
	}
	score, err := domain.ParseDecimal(g.Score)
	if err != nil {
		return unknown, "quiz score was not reported"
	}
	if _, err := domain.ParseDecimal(g.PointsPossible); err != nil {
		return unknown, "quiz points possible were not reported"
	}
	fudge, err := quizFudge(g)
	if err != nil {
		return unknown, err.Error()
	}
	result := &domain.QuizResult{Version: g.ResultID, Score: trimZeros(g.Score), PointsPossible: trimZeros(g.PointsPossible), EarnedTotal: trimZeros(new(big.Rat).Sub(score.Rat(), fudge.Rat()).FloatString(256))}
	if string(g.FudgePoints) != "null" {
		n := trimZeros(fudge.String())
		result.FudgePoints = &n
	}
	if resultAttemptConflict(g, attempt) != "" {
		return unknown, "the result belongs to a different attempt"
	}
	for _, id := range g.ItemIDs() {
		item, _ := g.Item(id)
		if _, err := domain.ParseDecimal(item.PointsPossible); err != nil {
			return unknown, "item points possible were not reported"
		}
		row := domain.QuizResultItem{ItemID: id, PointsPossible: trimZeros(item.PointsPossible)}
		if item.Score != "" {
			if _, err := domain.ParseDecimal(item.Score); err != nil {
				return unknown, "item score was unreadable"
			}
			n := trimZeros(item.Score)
			row.Points = &n
		}
		result.Items = append(result.Items, row)
	}
	return result, ""
}

// resultAttemptConflict returns the attempt an item row reports when it is not
// the expected one, or "" when every row agrees. A result with no item rows has
// no attempt evidence to contradict.
func resultAttemptConflict(g *canvas.NewQuizGrading, attempt int) string {
	want := strconv.Itoa(attempt)
	for _, id := range g.ItemIDs() {
		if item, _ := g.Item(id); item.Attempt != want {
			return item.Attempt
		}
	}
	return ""
}

// quizTotal is the quiz total Canvas reported, as X/Y, or empty if unknown.
func quizTotal(g *canvas.NewQuizGrading) string {
	if g.Score == "" || g.PointsPossible == "" {
		return ""
	}
	return trimZeros(g.Score) + "/" + trimZeros(g.PointsPossible)
}

// newQuizSessionIDs reads the participant and quiz session IDs from the
// launch URL Canvas reports on a New Quiz submission.
func newQuizSessionIDs(sub Submission) (participant, quiz string) {
	raw := sub.ExternalToolURL
	if raw == "" {
		raw = sub.URL
	}
	for i := 0; i < 2 && raw != ""; i++ {
		u, err := url.Parse(raw)
		if err != nil {
			return "", ""
		}
		q := u.Query()
		if ps := q.Get("participant_session_id"); ps != "" {
			return ps, q.Get("quiz_session_id")
		}
		raw = q.Get("url")
	}
	return "", ""
}

// commentHTML turns plain item feedback into the paragraphs SpeedGrader
// stores: blank lines separate paragraphs, single line breaks stay breaks.
func commentHTML(text string) string {
	var b strings.Builder
	text = strings.ReplaceAll(strings.TrimSpace(text), "\r\n", "\n")
	for _, para := range strings.Split(text, "\n\n") {
		if para = strings.TrimSpace(para); para == "" {
			continue
		}
		b.WriteString("<p>" + strings.ReplaceAll(html.EscapeString(para), "\n", "<br>") + "</p>")
	}
	return b.String()
}

func itemScoreSummary(want map[string]string) string {
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("item " + k + ": " + want[k])
	}
	return b.String()
}

func sameNumber(a, b string) bool {
	x, e1 := domain.ParseDecimal(a)
	y, e2 := domain.ParseDecimal(b)
	return e1 == nil && e2 == nil && x.Cmp(y) == 0
}

// gradedSince reports a SpeedGrader save after the pull, including one that
// changed only an item comment and left the score alone. Older pulls did not
// record graded_at; for them only the score comparison applies.
func gradedSince(live *string, pulled string) bool {
	if pulled == "" {
		return false
	}
	return live == nil || *live != pulled
}

func sameScore(live *json.Number, pulled *domain.Decimal) bool {
	if live == nil || pulled == nil {
		return live == nil && pulled == nil
	}
	return sameNumber(live.String(), pulled.String())
}

// trimZeros shows a decimal without trailing zeros: 10.0 reads 10, 7.50
// reads 7.5.
func trimZeros(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// earlierItemID is the item ID this student's attempt carries for the written
// item whose current entry is entry, when the question was edited after the
// attempt (recorded at pull); empty when none.
func earlierItemID(items []domain.WrittenItem, responses []domain.WrittenResponse, entry string) string {
	for _, item := range items {
		if item.EntryID != entry && item.ItemID != entry {
			continue
		}
		for _, r := range responses {
			if r.QuizItemID != "" && (r.ItemID == item.ItemID || r.ItemID == item.EntryID) {
				return r.QuizItemID
			}
		}
	}
	return ""
}

// Keep the exact comment with the accepted item outcome so an interrupted
// run can continue without writing the quiz again.
func recordQuizComment(c *domain.CommentOnlyOperation, g *canvas.NewQuizGrading, student workspace.Student) {
	if c.Outcome.PostedText != "" || definite(c.Outcome) || ambiguous(c.Outcome) {
		return
	}
	text := strings.TrimSpace(workspace.ReplaceStudentName(c.Feedback, student))
	if c.Header != "none" {
		total := quizTotal(g)
		if total == "" {
			return
		}
		header := fmt.Sprintf("Score: %s (attempt %d)", total, c.Attempt.Attempt)
		if text != "" {
			header += "\n\n" + text
		}
		text = header
	}
	c.Outcome.PostedText = text
}
