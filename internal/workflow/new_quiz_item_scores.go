package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"math/big"
	"net/url"
	"regexp"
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
	var floor *quizFloorPlan
	if c.HonestEffort || c.BlankWork {
		plan, why := s.planQuizFloor(doc.Assignment.CourseID, doc.Assignment.Points, g, want, priorFloorRaise(live, c.Attempt), c.BlankWork)
		if why != "" {
			holdOutcome(o, why)
			return save()
		}
		floor = plan
	}
	landed := true
	for entry, score := range want {
		current, ok := g.Item(entry)
		if !ok {
			holdOutcome(o, "item "+entry+" is not in the current quiz result")
			return save()
		}
		if current.Attempt != strconv.Itoa(c.Attempt.Attempt) {
			holdOutcome(o, fmt.Sprintf("the quiz result is for attempt %s, not the pulled attempt %d; pull-work for this student", current.Attempt, c.Attempt.Attempt))
			return save()
		}
		if !sameNumber(current.Score, score) || current.Comment != comments[entry] {
			landed = false
		}
	}
	if landed && (floor == nil || !floor.writable || floor.change.Sign() == 0) {
		*o = domain.ActionOutcome{Status: "preserved", PostedText: summary, Message: "the quiz result already shows these item points and comments" + floor.note()}
		if len(want) == 0 {
			o.Message = "no item points to write" + floor.note()
		}
		o.Message += pendingWrittenNote(g, source.writtenItems, source.work.Current.WrittenResponses, want)
		c.QuizScore = quizTotal(g)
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
	writeFloor := floor != nil && floor.writable && floor.change.Sign() != 0
	if writeFloor {
		g.FudgePoints = json.RawMessage(floor.adjustment.String())
		summary += floor.note()
		c.QuizFloorAdded = ""
		if floor.raise.Sign() > 0 {
			c.QuizFloorAdded = trimZeros(floor.raise.String())
		}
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
	if floor != nil && !floor.writable {
		o.Message += floor.note()
	}
	o.Message += pendingWrittenNote(g, source.writtenItems, source.work.Current.WrittenResponses, want)
	c.QuizScore = quizTotal(g)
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

// quizFloorWrites enables the fudge-point write. Canvas Live 2026-11-14
// (real student, LANG ARTS 7, quiz total 100 = assignment points 100): the
// result's fudge_points moved the quiz total and the gradebook entered score
// together in the result's units, and a rerun wrote nothing. Whether the units
// still match when the quiz's points differ from the assignment's was not
// observed, so the write happens only when they are equal; otherwise
// honest_effort writes the earned item points and reports the floor numbers
// for the teacher to enter in SpeedGrader.
var quizFloorWrites = true

// quizFloorPlan is the whole-quiz floor worked out from the live result.
type quizFloorPlan struct {
	// projected is the total with the new item points and without any floor
	// raise the Engine entered earlier; existing is every other adjustment;
	// adjustment is the fudge the result should hold; raise is the floor part
	// of it; current is the fudge now; change is adjustment minus current.
	earned, existing, minimum, projected, adjustment, raise, current, change domain.Decimal
	// writable: the quiz's points equal the assignment's, the case observed live.
	writable bool
	// label names the minimum in reports: the honest-effort floor, or the
	// minimum grade for blank work.
	label string
}

// planQuizFloor works from the result as it stands: the total Canvas reports,
// with the named items' current points swapped for the points about to be
// written, so a rerun after the raise landed adds nothing. It returns a
// reason when the floor cannot be computed honestly.
func (s *Service) planQuizFloor(courseID int64, assignmentPoints domain.Decimal, g *canvas.NewQuizGrading, want map[string]string, prior domain.Decimal, blank bool) (*quizFloorPlan, string) {
	minimums := s.gradeMinimums(courseID)
	floor, label := minimums.Floor, "honest-effort floor"
	if blank {
		floor, label = minimums.Blank, "minimum grade"
	}
	if floor == nil {
		if blank {
			return nil, "blank_work needs this course's minimum grade; set it in Courses, or leave blank_work off"
		}
		return nil, "honest_effort needs this course's effort_floor; set it in Courses, or leave honest_effort off"
	}
	total, e1 := domain.ParseDecimal(g.Score)
	possible, e2 := domain.ParseDecimal(g.PointsPossible)
	if e1 != nil || e2 != nil || possible.Sign() <= 0 {
		return nil, "Canvas did not report the quiz total; enter the points and any minimum in SpeedGrader"
	}
	existing := domain.MustDecimal("0")
	if raw := strings.TrimSpace(string(g.FudgePoints)); raw != "" && raw != "null" {
		d, err := domain.ParseDecimal(raw)
		if err != nil {
			return nil, "the quiz result's adjustment could not be read; enter the minimum in SpeedGrader"
		}
		existing = d
	}
	current := existing
	if prior.Cmp(existing) > 0 {
		return nil, "the quiz result's adjustment is smaller than the floor raise the Engine entered earlier, so someone changed it; check SpeedGrader and score again after a fresh pull"
	}
	existing = domain.RoundRat(new(big.Rat).Sub(existing.Rat(), prior.Rat()), 2)
	delta := new(big.Rat).Neg(prior.Rat())
	for entry, score := range want {
		cur, _ := g.Item(entry)
		if d, err := domain.ParseDecimal(cur.Score); err == nil {
			delta.Sub(delta, d.Rat())
		}
		d, _ := domain.ParseDecimal(score)
		delta.Add(delta, d.Rat())
	}
	projected := domain.RoundRat(new(big.Rat).Add(total.Rat(), delta), 2)
	minimum, adjustment := domain.QuizFloor(possible, projected, existing, *floor)
	earned := domain.RoundRat(new(big.Rat).Sub(projected.Rat(), existing.Rat()), 2)
	raise := domain.RoundRat(new(big.Rat).Sub(adjustment.Rat(), existing.Rat()), 2)
	change := domain.RoundRat(new(big.Rat).Sub(adjustment.Rat(), current.Rat()), 2)
	return &quizFloorPlan{earned: earned, existing: existing, minimum: minimum, projected: projected, adjustment: adjustment, raise: raise, current: current, change: change, writable: quizFloorWrites && assignmentPoints.IsSet() && assignmentPoints.Cmp(possible) == 0, label: label}, ""
}

// note states the floor numbers for the teacher: earned total, the adjustment
// already in the result, the course minimum and the proposed entered total.
// Canvas applies any late deduction itself; these are before it.
func (p *quizFloorPlan) note() string {
	if p == nil {
		return ""
	}
	if p.raise.Sign() == 0 {
		if p.change.Sign() < 0 {
			return fmt.Sprintf("; %s: total %s now meets the minimum %s, the earlier floor raise of %s was removed", p.label, trimZeros(p.projected.String()), trimZeros(p.minimum.String()), trimZeros(new(big.Rat).Sub(p.current.Rat(), p.existing.Rat()).FloatString(2)))
		}
		return fmt.Sprintf("; %s: total %s already meets the minimum %s, nothing added", p.label, trimZeros(p.projected.String()), trimZeros(p.minimum.String()))
	}
	entered := domain.RoundRat(new(big.Rat).Add(p.projected.Rat(), p.raise.Rat()), 2)
	verb := "enter"
	if p.writable {
		verb = "entered"
	}
	return fmt.Sprintf("; %s: earned %s, existing adjustment %s, minimum %s, %s total %s by adding %s adjustment points (before any late deduction)", p.label, trimZeros(p.earned.String()), trimZeros(p.existing.String()), trimZeros(p.minimum.String()), verb, trimZeros(entered.String()), trimZeros(p.raise.String()))
}

// floorCommentPrefix leads the line in the whole-assignment comment that says
// fudge points were added for the honest-effort floor; a later re-score reads
// the amount back from it.
const floorCommentPrefix = "Fudge points added to boost the score to the honest-effort floor: "

// blankCommentPrefix is the same line for the minimum grade on blank work.
const blankCommentPrefix = "Fudge points added to boost the score to the class minimum: "

var floorCommentAmount = regexp.MustCompile(`(?m)^(?:` + regexp.QuoteMeta(floorCommentPrefix) + `|` + regexp.QuoteMeta(blankCommentPrefix) + `)\+([0-9]+(?:\.[0-9]+)?)\s*$`)

// priorFloorRaise is the floor raise the Engine's latest whole-assignment
// comment on this attempt says it entered (zero when that comment has no such
// line or there is none). Comments the student wrote are never read.
func priorFloorRaise(live Submission, attempt domain.AttemptRef) domain.Decimal {
	zero := domain.MustDecimal("0")
	var latest *SubmissionComment
	comments := commentsForAttempt(live, attempt.Attempt)
	for i := range comments {
		if comments[i].AuthorID != live.UserID && strings.HasPrefix(comments[i].Comment, "Score: ") {
			latest = &comments[i]
		}
	}
	if latest == nil {
		return zero
	}
	m := floorCommentAmount.FindStringSubmatch(latest.Comment)
	if m == nil {
		return zero
	}
	d, err := domain.ParseDecimal(m[1])
	if err != nil {
		return zero
	}
	return d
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

// quizResultVersion records an attempt's current result version, or nothing
// when it cannot be read; item scores then hold until a fresh pull.
func (s *Service) quizResultVersion(ctx context.Context, r *quizSessions, courseID, assignmentID int64, sub Submission) string {
	ps, qs := newQuizSessionIDs(sub)
	if ps == "" {
		return ""
	}
	session, err := r.get(ctx, s, courseID, assignmentID)
	if err != nil {
		return ""
	}
	version, err := session.ResultVersion(ctx, ps, qs)
	if err != nil {
		return ""
	}
	return version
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
