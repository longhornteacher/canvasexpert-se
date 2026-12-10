package workflow

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/render"
	"canvasexpertse/internal/workspace"
)

type StudentPostReport struct {
	StudentRef, Operation, Status, Message string
	Outcomes                               domain.ActionOutcomes
	Revision                               domain.ActionOutcome
}
type PostReport struct {
	Path     string
	Students []StudentPostReport
	Requests int64
	Elapsed  time.Duration
	// Set for a teammate's course: the teammate's name, whether Canvas was
	// confirmed to hide grades this run, and students held because their grade
	// was already visible.
	Owner, Course, Assignment string
	Hidden                    bool
	HeldVisible               int
	// StoppedBefore counts students not started because the operation was asked to stop.
	StoppedBefore int
}
type postSource struct {
	student      workspace.Student
	work         domain.StudentWorkDocument
	writtenItems []domain.WrittenItem // New Quiz written items from the packet
	// quizSessions, when set, is the run's shared New Quizzes session; nil
	// opens one for this student.
	quizSessions *quizSessions
}

func (s *Service) Post(ctx context.Context, path string) (report PostReport, err error) {
	start := time.Now()
	outer := s // requests are counted across whichever key each course used
	requests := outer.requestCount()
	report.Path = path
	defer func() { report.Elapsed = time.Since(start); report.Requests = outer.requestCount() - requests }()
	var doc domain.ResultsDocument
	body, err := ReadResultsDocument(s.Root, path, &doc)
	if err != nil {
		return report, err
	}
	validated, err := domain.ValidateResults(&doc)
	if err != nil {
		return report, err
	}
	// Even a local persistence error after remote success returns the known
	// in-memory action outcomes; it must not imply nothing reached Canvas.
	defer func() {
		report.Students = nil
		for _, row := range doc.Students {
			report.Students = append(report.Students, postReport(row))
		}
		report.HeldVisible = countVisibleHolds(report.Students)
	}()
	if doc.Assignment.Instance != s.Client.Origin() {
		return report, fmt.Errorf("results target a different Canvas instance")
	}
	configured := false
	var course domain.Course
	for _, c := range s.Config.Courses {
		if c.ID == doc.Assignment.CourseID {
			configured, course = true, c
		}
	}
	if !configured {
		return report, fmt.Errorf("results course is not configured")
	}
	owner, owned, err := s.Owned(course)
	if err != nil {
		return report, err
	}
	if s, err = s.ForCourse(ctx, course); err != nil {
		return report, err
	}
	if owned {
		s = s.forScoring(owner)
		report.Owner, report.Course, report.Assignment = owner.Name, course.Nickname, doc.Assignment.Title
	}
	allComplete := true
	for _, r := range doc.Students {
		if !resultComplete(r) {
			allComplete = false
		}
	}
	if allComplete {
		report.Hidden = owned // nothing needed writing
		for _, r := range doc.Students {
			report.Students = append(report.Students, postReport(r))
		}
		return report, nil
	}
	// Resolve every referenced identity and packet assertion before the first
	// Canvas write. A malformed later row cannot cause partial earlier writes.
	sources, err := s.postSources(doc)
	if err != nil {
		return report, err
	}
	save := func() error { return workspace.WriteDocument(path, &doc, body) }
	locks, err := workspace.ReadScoringLocks(s.Root)
	if err != nil {
		return report, fmt.Errorf("scoring locks could not be checked: %w", err)
	}
	ready, held := 0, make(map[string]bool)
	for i := range doc.Students {
		row := &doc.Students[i]
		if resultComplete(*row) || s.Skip[row.StudentRef] {
			continue
		}
		userID := sources[row.StudentRef].student.UserID
		if locks.Match(doc.Assignment.Instance, doc.Assignment.CourseID, doc.Assignment.AssignmentID, userID, resultAttempt(*row)) {
			holdScoringRow(row, scoringLockedReason)
			held[row.StudentRef] = true
			continue
		}
		ready++
	}
	if len(held) > 0 {
		if err := save(); err != nil || ready == 0 {
			return report, err
		}
	}
	liveAssignment, err := GetAssignment(ctx, s.Client, doc.Assignment.CourseID, doc.Assignment.AssignmentID)
	if err != nil {
		return report, err
	}
	if liveAssignment.CourseID == 0 {
		liveAssignment.CourseID = doc.Assignment.CourseID
	}
	timingOnly := len(doc.Students) > 0
	for _, row := range doc.Students {
		if row.Operation != "late-only" {
			timingOnly = false
			break
		}
	}
	var liveBasis domain.AssignmentSnapshot
	if timingOnly {
		liveBasis, err = TimingSnapshot(liveAssignment, s.Client.Origin())
	} else {
		liveBasis, err = Snapshot(liveAssignment, s.Client.Origin())
	}
	if err != nil {
		return report, err
	}
	basisMatches := SameGradingBasis(doc.Assignment, liveBasis)
	if liveBasis.Instance != doc.Assignment.Instance || liveBasis.CourseID != doc.Assignment.CourseID || liveBasis.AssignmentID != doc.Assignment.AssignmentID {
		return report, fmt.Errorf("live assignment identity disagrees with requested target")
	}
	coupledRubric := liveBasis.Rubric != nil && liveBasis.Rubric.UseForGradingKnown && liveBasis.Rubric.UseForGrading
	var guard *discussionGuard
	for _, row := range doc.Students {
		if row.Operation != "late-only" {
			guard = s.newDiscussionGuard(ctx, doc, liveBasis)
			break
		}
	}
	if owned {
		// A teammate's grades are written only for an assignment tagged (CE) right
		// now, and only after Canvas confirms it will hide them from students.
		hold := ""
		if !domain.HasConsentTag(liveAssignment.Name) {
			hold = notTaggedHold
		} else if e := s.hideGrades(ctx, doc.Assignment.AssignmentID); e != nil {
			hold = cantHideHold
		}
		if hold != "" {
			for i := range doc.Students {
				if r := &doc.Students[i]; !resultComplete(*r) && !s.Skip[r.StudentRef] && !held[r.StudentRef] {
					holdStudentResult(r, hold)
				}
			}
			return report, save()
		}
		report.Hidden = true
	}
	// Students are posted postWorkers at a time; Canvas requests still share
	// the client's in-flight cap. Each worker changes only its own copy of its
	// student's row and publishes it into the document under mu before every
	// save, so every save writes a consistent document and an interrupted run
	// resumes from saved outcomes exactly as a serial run does.
	quiz := &quizSessions{}
	var mu sync.Mutex
	var firstErr error
	stopped := 0
	publish := func(i int, local *domain.StudentResult) error {
		row, e := cloneResult(*local)
		if e != nil {
			return e
		}
		mu.Lock()
		defer mu.Unlock()
		doc.Students[i] = row
		return save()
	}
	work := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < postWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				mu.Lock()
				if firstErr != nil {
					mu.Unlock()
					continue
				}
				local, e := cloneResult(doc.Students[i])
				mu.Unlock()
				if e == nil {
					rowSave := func() error { return publish(i, &local) }
					var stop bool
					stop, e = s.postStudent(ctx, &doc, &local, validated[i], sources[local.StudentRef], postRun{liveAssignment: liveAssignment, basisMatches: basisMatches, coupledRubric: coupledRubric, guard: guard, owned: owned, owner: owner, quiz: quiz}, rowSave)
					if stop {
						mu.Lock()
						stopped++
						mu.Unlock()
					}
					// Keep the in-memory row current for the report even when
					// the last change was not saved.
					if row, ce := cloneResult(local); ce == nil {
						mu.Lock()
						doc.Students[i] = row
						mu.Unlock()
					}
				}
				if e != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = e
					}
					mu.Unlock()
				}
			}
		}()
	}
	for i := range doc.Students {
		r := doc.Students[i]
		if resultComplete(r) || s.Skip[r.StudentRef] || held[r.StudentRef] {
			continue
		}
		mu.Lock()
		failed := firstErr != nil
		mu.Unlock()
		if failed {
			// Leave the rest untouched, as a serial run stops at its first error.
			break
		}
		work <- i
	}
	close(work)
	wg.Wait()
	report.StoppedBefore = stopped
	return report, firstErr
}

func resultAttempt(row domain.StudentResult) int {
	switch {
	case row.Grade != nil:
		return row.Grade.Attempt.Attempt
	case row.CommentOnly != nil:
		return row.CommentOnly.Attempt.Attempt
	case row.ReviseFeedback != nil:
		return row.ReviseFeedback.Attempt.Attempt
	case row.LateOnly != nil:
		return row.LateOnly.Attempt.Attempt
	}
	return 0
}

func holdScoringRow(row *domain.StudentResult, reason string) {
	if row.ReviseFeedback != nil {
		holdOutcome(&row.ReviseFeedback.Outcome, reason)
		return
	}
	if c := row.CommentOnly; c != nil {
		if !definite(c.Outcome) {
			holdOutcome(&c.Outcome, reason)
		}
		if c.ItemScores && !definite(c.ItemScoresOutcome) {
			holdOutcome(&c.ItemScoresOutcome, reason)
		}
		return
	}
	holdStudentResult(row, reason)
}

// postWorkers is how many students post at once; it matches the Canvas
// client's in-flight request cap.
const postWorkers = canvas.Concurrency

// postRun is what every student in one post run shares.
type postRun struct {
	liveAssignment Assignment
	basisMatches   bool
	coupledRubric  bool
	guard          *discussionGuard
	owned          bool
	owner          workspace.Teammate
	quiz           *quizSessions
}

// cloneResult deep-copies a results row through its saved YAML form, the same
// form every save writes and a resumed run reads.
func cloneResult(r domain.StudentResult) (domain.StudentResult, error) {
	b, err := yaml.Marshal(r)
	if err != nil {
		return domain.StudentResult{}, err
	}
	var out domain.StudentResult
	if err = yaml.Unmarshal(b, &out); err != nil {
		return domain.StudentResult{}, err
	}
	return out, nil
}

// postStudent posts one student's row. stopped reports that the run was asked
// to stop before this student started, leaving the row untouched.
func (s *Service) postStudent(ctx context.Context, doc *domain.ResultsDocument, r *domain.StudentResult, v domain.ValidatedStudent, source postSource, run postRun, save func() error) (stopped bool, err error) {
	if StopRequested() {
		// Writes already in flight finished and were recorded; leave this
		// student untouched so a rerun starts here.
		return true, nil
	}
	if v.Hold != "" {
		holdStudentResult(r, v.Hold)
		return false, save()
	}
	if r.Operation == "grade" && !run.basisMatches {
		holdGrade(r.Grade, "assignment/rubric grading basis changed; pull-work for reassessment")
		return false, save()
	}
	if r.Operation == "not-turned-in" && !run.basisMatches {
		holdOutcome(&r.NotTurnedIn.Outcome, "assignment points or rubric changed since the pull; pull-work again")
		return false, save()
	}
	if r.Operation == "comment-only" && !run.basisMatches {
		holdOutcome(&r.CommentOnly.Outcome, "assignment/rubric basis changed; pull-work for reassessment")
		return false, save()
	}
	source.quizSessions = run.quiz
	if run.guard != nil && r.Operation != "late-only" && r.Operation != "not-turned-in" {
		if hold := run.guard.hold(s, *r, source); hold != "" {
			holdStudentResult(r, hold)
			return false, save()
		}
	}
	if r.Operation == "late-only" {
		if reason := lateTimingAssignmentHold(run.liveAssignment, false); reason != "" {
			holdOutcome(&r.LateOnly.Outcome, reason)
			return false, save()
		}
		return false, s.postLateTiming(ctx, doc.Assignment, source.student.UserID, r.LateOnly.Attempt, &r.LateOnly.LateTiming, &r.LateOnly.Outcome, save)
	}
	live, e := GetSubmission(ctx, s.Client, doc.Assignment.CourseID, doc.Assignment.AssignmentID, source.student.UserID)
	if e != nil {
		holdStudentResult(r, e.Error())
		return false, save()
	}
	if live.UserID != source.student.UserID || live.AssignmentID != doc.Assignment.AssignmentID {
		return false, fmt.Errorf("live submission identity disagrees with requested target")
	}
	if run.owned {
		if reason := gradeVisibleHold(run.owner, live); reason != "" {
			holdStudentResult(r, reason)
			return false, save()
		}
	}
	switch r.Operation {
	case "not-turned-in":
		return false, s.postNotTurnedIn(ctx, doc, r, source, live, run.liveAssignment, save)
	case "revise-feedback":
		return false, s.postRevision(ctx, doc, r, v, source, live, save)
	case "comment-only":
		if run.liveAssignment.NewQuiz != doc.Assignment.NewQuiz {
			return false, fmt.Errorf("live assignment type changed between New Quiz and ordinary assignment")
		}
		return false, s.postCommentOnly(ctx, doc, r, v, source, live, save)
	}
	return false, s.postGrade(ctx, doc, r, v, source, live, run.coupledRubric, save)
}

func lateTimingAssignmentHold(a Assignment, allowGroup bool) string {
	if a.Anonymous {
		return "anonymous grading is unsupported for timing-only actions"
	}
	if a.Moderated {
		return "moderated grading is unsupported for timing-only actions"
	}
	if !allowGroup && a.GroupCategoryID != nil && *a.GroupCategoryID != 0 {
		return "group assignments require the group timing workflow"
	}
	// New Quizzes keep ordinary Canvas submissions, so the lateness write
	// (late_policy_status) reaches them; Classic quizzes stay refused.
	if isClassicQuiz(a) {
		return "quizzes are unsupported for timing-only actions"
	}
	if (a.HasSubAssignments != nil && *a.HasSubAssignments) || (a.Checkpoints != nil && len(*a.Checkpoints) > 0) {
		return "checkpoint assignments are unsupported for timing-only actions"
	}
	for _, kind := range a.SubmissionTypes {
		if kind == "online_quiz" {
			return "quizzes are unsupported for timing-only actions"
		}
	}
	return ""
}

func (s *Service) postCommentOnly(ctx context.Context, doc *domain.ResultsDocument, row *domain.StudentResult, v domain.ValidatedStudent, source postSource, live Submission, save func() error) error {
	c := row.CommentOnly
	if live.UserID != source.student.UserID || live.AssignmentID != doc.Assignment.AssignmentID {
		return fmt.Errorf("live submission identity disagrees with requested target")
	}
	if !sameAttempt(c.Attempt, attemptRef(live)) {
		holdOutcome(&c.Outcome, "new submission attempt since pull; pull-work for this student")
		return save()
	}
	// Item scores go in first; the comment waits until they have landed.
	if c.ItemScores && !definite(c.ItemScoresOutcome) {
		if err := s.postItemScores(ctx, doc, c, v, source, live, source.quizSessions, save); err != nil || !definite(c.ItemScoresOutcome) {
			return err
		}
	}
	if definite(c.Outcome) {
		return nil
	}
	if ambiguous(c.Outcome) {
		// Reconcile the original attempted text, even if local feedback has
		// changed. An absent comment cannot establish that a PUT failed.
		if c.Outcome.PostedText != "" {
			for _, existing := range commentsForAttempt(live, c.Attempt.Attempt) {
				if existing.Comment == c.Outcome.PostedText {
					c.Outcome.Status, c.Outcome.Message = "preserved", "exact original comment text is present on the intended attempt"
					return save()
				}
			}
		}
		c.Outcome.Status, c.Outcome.Message = "uncertain", "comment completion remains uncertain; inspect Canvas before repeating it"
		return save()
	}
	text := workspace.ReplaceStudentName(c.Feedback, source.student)
	if c.ItemScores {
		// Each item's rationale is in its own item comment; the whole comment
		// states the quiz total Canvas reported, then any closing remarks.
		if c.QuizScore == "" {
			holdOutcome(&c.Outcome, "Canvas did not report the quiz total after the item scores; check SpeedGrader")
			return save()
		}
		whole := fmt.Sprintf("Score: %s (attempt %d)", c.QuizScore, c.Attempt.Attempt)
		if c.QuizFloorAdded != "" {
			prefix := floorCommentPrefix
			if c.BlankWork {
				prefix = blankCommentPrefix
			}
			whole += "\n" + prefix + "+" + c.QuizFloorAdded
		}
		if strings.TrimSpace(text) != "" {
			whole += "\n\n" + strings.TrimSpace(text)
		}
		text = whole
	}
	if !c.FeedbackOnly() && !c.ItemScores {
		computed, err := domain.ComputeAssessment(*doc.Basis(), v.Interpretation, c.Components, doc.Assignment.Points)
		if err != nil {
			return err
		}
		parts, err := partPoints(doc, source.writtenItems, v.Interpretation)
		if err != nil {
			return err
		}
		text, err = render.RenderFeedback(render.FeedbackInput{Rubric: *doc.Basis(), Interpretation: v.Interpretation, Components: c.Components, Assessment: computed.Posted, AssignmentPoints: doc.Assignment.Points, Feedback: text, OmitAssessment: doc.Assignment.NewQuiz, AutoScored: autoScoredFor(doc, source.work, c.Attempt.Attempt), PartPoints: parts, Header: c.Header})
		if err != nil {
			return err
		}
		text = workspace.ReplaceStudentName(text, source.student)
	}
	var matches int
	for _, existing := range commentsForAttempt(live, c.Attempt.Attempt) {
		if existing.Comment == text {
			matches++
		}
	}
	if matches >= 1 {
		c.Outcome = domain.ActionOutcome{Status: "preserved", PostedText: text, Message: "exact intended text is already present; ownership not assumed"}
		return save()
	}
	if reason := s.scoringLockHold(doc.Assignment.CourseID, doc.Assignment.AssignmentID, source.student.UserID, c.Attempt.Attempt); reason != "" {
		holdOutcome(&c.Outcome, reason)
		return save()
	}
	c.Outcome = domain.ActionOutcome{Status: "pending", PostedText: text}
	if err := save(); err != nil {
		return err
	}
	err := s.Client.Write(ctx, "PUT", submissionPath(*doc, source.student.UserID), map[string]any{"comment": s.commentFields(text, c.Attempt.Attempt)}, nil)
	if err != nil {
		c.Outcome = failedOutcome(err)
		c.Outcome.PostedText = text
		return save()
	}
	// Canvas accepted the comment. This mode has no grade or rubric write and
	// deliberately does not read the submission back.
	c.Outcome = domain.ActionOutcome{Status: "succeeded", PostedText: text}
	return save()
}

func resultComplete(r domain.StudentResult) bool {
	if r.Operation == "not-turned-in" {
		return r.NotTurnedIn != nil && definite(r.NotTurnedIn.Outcome)
	}
	if r.Operation == "late-only" {
		return r.LateOnly != nil && definite(r.LateOnly.Outcome)
	}
	if r.Operation == "grade" {
		return gradeComplete(r.Grade)
	}
	if r.Operation == "comment-only" {
		return r.CommentOnly != nil && definite(r.CommentOnly.Outcome) && (!r.CommentOnly.ItemScores || definite(r.CommentOnly.ItemScoresOutcome))
	}
	return r.ReviseFeedback != nil && definite(r.ReviseFeedback.Outcome)
}
func postReport(r domain.StudentResult) StudentPostReport {
	p := StudentPostReport{StudentRef: r.StudentRef, Operation: r.Operation, Status: "partial"}
	if r.Grade != nil {
		p.Outcomes = r.Grade.Outcomes
		for _, o := range []domain.ActionOutcome{p.Outcomes.Rubric, p.Outcomes.Grade, p.Outcomes.Comment, p.Outcomes.Late} {
			if !definite(o) && o.Message != "" {
				if p.Message != "" {
					p.Message += "; "
				}
				p.Message += o.Message
			}
			if o.Status == "uncertain" || (o.Status == "held" && p.Status != "uncertain") {
				p.Status = o.Status
			}
		}
	} else if r.ReviseFeedback != nil {
		p.Revision = r.ReviseFeedback.Outcome
		p.Status = p.Revision.Status
		p.Message = p.Revision.Message
	} else if r.CommentOnly != nil {
		p.Revision = r.CommentOnly.Outcome
		p.Status = p.Revision.Status
		p.Message = p.Revision.Message
		// Item scores come first; until they land, they are what to report.
		if items := r.CommentOnly.ItemScoresOutcome; r.CommentOnly.ItemScores {
			p.Outcomes.Grade = items
			if items.Status != "" && !definite(items) {
				p.Status, p.Message = items.Status, "item points: "+items.Message
			}
		}
	} else if r.NotTurnedIn != nil {
		p.Outcomes.Grade = r.NotTurnedIn.Outcome
		p.Status = r.NotTurnedIn.Outcome.Status
		p.Message = r.NotTurnedIn.Outcome.Message
	} else if r.LateOnly != nil {
		p.Outcomes.Late = r.LateOnly.Outcome
		p.Status = r.LateOnly.Outcome.Status
		p.Message = r.LateOnly.Outcome.Message
	}
	if resultComplete(r) {
		p.Status = "completed"
		if c := r.CommentOnly; c != nil && c.ItemScores {
			if i := strings.Index(c.ItemScoresOutcome.Message, pendingReviewNote); i >= 0 {
				p.Message = strings.TrimPrefix(p.Message+c.ItemScoresOutcome.Message[i:], "; ")
			}
		}
	}
	return p
}

// effortFloor is the course's honest-effort floor, if the teacher set one.
func (s *Service) effortFloor(courseID int64) *domain.Decimal {
	for _, c := range s.Config.Courses {
		if c.ID == courseID {
			return c.EffortFloor
		}
	}
	return nil
}

// gradeMinimums are the course's honest-effort floor and minimum grade.
func (s *Service) gradeMinimums(courseID int64) domain.GradeMinimums {
	for _, c := range s.Config.Courses {
		if c.ID == courseID {
			return domain.GradeMinimums{Floor: c.EffortFloor, Blank: c.MinimumGrade}
		}
	}
	return domain.GradeMinimums{}
}
func holdGrade(g *domain.GradeOperation, message string) {
	for _, o := range []*domain.ActionOutcome{&g.Outcomes.Rubric, &g.Outcomes.Grade, &g.Outcomes.Comment, &g.Outcomes.Late} {
		if !definite(*o) {
			if !ambiguous(*o) {
				o.Status = "held"
			}
			o.Message = message
		}
	}
}
func holdOutcome(o *domain.ActionOutcome, message string) {
	if !ambiguous(*o) {
		o.Status = "held"
	}
	o.Message = message
}

// sameAttempt identifies an attempt by its number alone. Canvas gives every
// resubmission a new attempt number, and the same moment is reported with or
// without milliseconds, so comparing timestamps only creates false "new
// attempt" holds.
func sameAttempt(a, b domain.AttemptRef) bool {
	return a.Attempt == b.Attempt
}
func (s *Service) postSources(doc domain.ResultsDocument) (map[string]postSource, error) {
	packetPath, e := workspace.ConstrainPath(s.Root, doc.Packet)
	if e != nil {
		return nil, e
	}
	var packet domain.PacketDocument
	if _, e = workspace.ReadDocument(packetPath, &packet); e != nil {
		return nil, e
	}
	if packet.Assignment.Instance != doc.Assignment.Instance || packet.Assignment.CourseID != doc.Assignment.CourseID || packet.Assignment.AssignmentID != doc.Assignment.AssignmentID {
		return nil, fmt.Errorf("results target differs from source packet")
	}
	for _, row := range doc.Students {
		if row.Operation != "late-only" && !SameGradingBasis(packet.Assignment, doc.Assignment) {
			return nil, fmt.Errorf("results grading basis differs from source packet in %s", strings.Join(GradingBasisDiff(packet.Assignment, doc.Assignment), ", "))
		}
	}
	store, e := workspace.OpenStudents(s.Root)
	if e != nil {
		return nil, e
	}
	workByRef := map[string]domain.StudentWorkDocument{}
	for _, rel := range packet.Students {
		path, e := workspace.ConstrainPath(s.Root, rel)
		if e != nil {
			return nil, e
		}
		var work domain.StudentWorkDocument
		if _, e = workspace.ReadDocument(path, &work); e != nil {
			return nil, e
		}
		if work.AssignmentID != doc.Assignment.AssignmentID {
			return nil, fmt.Errorf("student-work assignment differs from packet")
		}
		if _, exists := workByRef[work.StudentRef]; exists {
			return nil, fmt.Errorf("packet duplicates student_ref %s", work.StudentRef)
		}
		workByRef[work.StudentRef] = work
	}
	notTurnedIn := map[string]bool{}
	for _, nt := range packet.NotTurnedIn {
		notTurnedIn[nt.StudentRef] = true
	}
	sources := map[string]postSource{}
	for _, r := range doc.Students {
		if resultComplete(r) || s.Skip[r.StudentRef] {
			continue
		}
		st, e := store.Resolve(s.Client.Origin(), r.StudentRef)
		if e != nil {
			return nil, e
		}
		if r.NotTurnedIn != nil {
			if !notTurnedIn[r.StudentRef] {
				return nil, fmt.Errorf("student %s is not listed as not turned in by the source packet", r.StudentRef)
			}
			sources[r.StudentRef] = postSource{student: st}
			continue
		}
		work, ok := workByRef[r.StudentRef]
		if !ok {
			return nil, fmt.Errorf("student %s is absent from source packet", r.StudentRef)
		}
		if r.Grade != nil {
			g := r.Grade
			if !sameAttempt(g.Attempt, work.Current.Ref) {
				return nil, fmt.Errorf("%s target attempt differs from pulled work", r.StudentRef)
			}
			if g.StrongestPrior != nil && !hasAttempt(work.Prior, g.StrongestPrior.Attempt) {
				return nil, fmt.Errorf("%s strongest prior is absent from actual pulled history", r.StudentRef)
			}

		} else if r.CommentOnly != nil {
			if !sameAttempt(r.CommentOnly.Attempt, work.Current.Ref) {
				return nil, fmt.Errorf("%s target attempt differs from pulled work", r.StudentRef)
			}
		} else if r.LateOnly != nil {
			if !sameAttempt(r.LateOnly.Attempt, work.Current.Ref) {
				return nil, fmt.Errorf("%s target attempt differs from pulled work", r.StudentRef)
			}
			if !timingMatchesBaselineFromWork(r.LateOnly.LateTiming.Observed, work.Current.ObservedTiming) {
				return nil, fmt.Errorf("%s timing baseline differs from source packet", r.StudentRef)
			}
		} else {
			rv := r.ReviseFeedback
			if !sameAttempt(rv.Attempt, work.Current.Ref) && !hasAttempt(work.Prior, rv.Attempt) {
				return nil, fmt.Errorf("%s revision target attempt is absent from packet", r.StudentRef)
			}
			found := false
			for _, c := range work.Comments {
				if c.ID == rv.CommentID {
					found = true
					if c.Attempt != nil && *c.Attempt != rv.Attempt.Attempt {
						return nil, fmt.Errorf("revision comment belongs to another attempt")
					}
				}
			}
			if !found {
				return nil, fmt.Errorf("revision comment ID is absent from pulled comments")
			}
		}
		sources[r.StudentRef] = postSource{student: st, work: work, writtenItems: packet.WrittenItems}
	}
	return sources, nil
}
func hasAttempt(prior []domain.AttemptWork, a domain.AttemptRef) bool {
	for _, p := range prior {
		if sameAttempt(p.Ref, a) {
			return true
		}
	}
	return false
}
func submissionPath(d domain.ResultsDocument, userID int64) string {
	return fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions/%d", d.Assignment.CourseID, d.Assignment.AssignmentID, userID)
}
func rubricFields(a domain.Assessment) map[string]any {
	m := map[string]any{}
	for _, c := range a.Criteria {
		v := map[string]any{"points": domain.RoundRat(c.Points, 8)}
		if c.RatingID != "" {
			v["rating_id"] = c.RatingID
		}
		if c.Comment != "" {
			v["comments"] = c.Comment
		}
		m[c.CriterionID] = v
	}
	return m
}
func rubricMatches(sub Submission, a domain.Assessment) bool {
	if len(sub.RubricAssessment) != len(a.Criteria) {
		return false
	}
	for _, c := range a.Criteria {
		r, ok := sub.RubricAssessment[c.CriterionID]
		p := decimalPointer(r.Points)
		if !ok || p == nil || p.Cmp(domain.RoundRat(c.Points, 8)) != 0 || r.RatingID != c.RatingID || r.Comments != c.Comment {
			return false
		}
	}
	return true
}
func ambiguous(o domain.ActionOutcome) bool { return o.Status == "pending" || o.Status == "uncertain" }

func (s *Service) postGrade(ctx context.Context, doc *domain.ResultsDocument, row *domain.StudentResult, v domain.ValidatedStudent, source postSource, live Submission, coupledRubric bool, save func() error, beforeNumeric ...func() string) error {
	g := row.Grade
	checkNumeric := func() string {
		if reason := s.scoringLockHold(doc.Assignment.CourseID, doc.Assignment.AssignmentID, source.student.UserID, g.Attempt.Attempt); reason != "" {
			return reason
		}
		if len(beforeNumeric) > 0 {
			return beforeNumeric[0]()
		}
		return ""
	}
	if reason := unsupportedSubmission(live); reason != "" {
		holdGrade(g, reason)
		return save()
	}
	if !sameAttempt(g.Attempt, attemptRef(live)) {
		holdGrade(g, "new submission attempt since pull; pull-work for this student")
		return save()
	}
	// Without a Canvas rubric the agent's scoring_basis supplies criteria for the
	// arithmetic and feedback lines; nothing rubric-shaped is written to Canvas.
	rubric := doc.Basis()
	noCanvasRubric := doc.Assignment.Rubric == nil
	if rubric == nil {
		holdGrade(g, "scoring basis is absent; provide common-sense criteria for this work")
		return save()
	}
	if noCanvasRubric {
		if !definite(g.Outcomes.Rubric) {
			g.Outcomes.Rubric = domain.ActionOutcome{Status: "not-requested", Message: "assignment has no Canvas rubric"}
		}
	}
	// Unknown writes are reconciled, never replayed based on an empty lookup.
	if ambiguous(g.Outcomes.Rubric) {
		if rubricMatches(live, *v.Assessment) {
			g.Outcomes.Rubric = domain.ActionOutcome{Status: "preserved", Message: "intended rubric values are present"}
		} else {
			g.Outcomes.Rubric.Status = "uncertain"
			g.Outcomes.Rubric.Message = "rubric write completion remains uncertain; inspect current assessment"
		}
	}
	// The course's effort floor may raise the entered grade above the honest
	// assessment; the rubric and the comment's score lines stay as assessed.
	entered := s.gradeMinimums(doc.Assignment.CourseID).Entered(g.Assessment, doc.Assignment.Points, g.HonestEffort, g.BlankWork)
	// Retake credit already awarded is never silently taken back by a re-score.
	if amount, ok := retakeCreditAmount(live); ok && entered.Rat().Cmp(amount) < 0 && !definite(g.Outcomes.Grade) {
		holdGrade(g, fmt.Sprintf("retake credit of %s applied; not lowered", shortRat(amount)))
		return save()
	}
	if ambiguous(g.Outcomes.Grade) {
		if grade := decimalPointer(live.EnteredScore); grade != nil && grade.Cmp(entered) == 0 {
			g.Outcomes.Grade = domain.ActionOutcome{Status: "preserved", Message: "computed assessment is present on intended attempt"}
		} else {
			g.Outcomes.Grade.Status = "uncertain"
			g.Outcomes.Grade.Message = "grade completion remains uncertain; a different live score is not proof of failure"
		}
	}
	if err := save(); err != nil {
		return err
	}
	// Canvas applies a coupled rubric's raw sum after a simultaneous grade,
	// which can replace the computed assessment when their scales differ.
	// Confirm the honest rubric first, then post the computed grade separately.
	if coupledRubric && !definite(g.Outcomes.Rubric) && !ambiguous(g.Outcomes.Rubric) && !ambiguous(g.Outcomes.Grade) {
		if hold := checkNumeric(); hold != "" {
			holdGrade(g, hold)
			return save()
		}
		g.Outcomes.Rubric = domain.ActionOutcome{Status: "pending"}
		g.Outcomes.Grade = domain.ActionOutcome{}
		if err := save(); err != nil {
			return err
		}
		var response Submission
		err := s.Client.Write(ctx, "PUT", submissionPath(*doc, source.student.UserID), map[string]any{"rubric_assessment": rubricFields(*v.Assessment)}, &response)
		if err != nil {
			g.Outcomes.Rubric = failedOutcome(err)
		} else {
			g.Outcomes.Rubric = domain.ActionOutcome{Status: "succeeded"}
			live = response
		}
		if err = save(); err != nil {
			return err
		}
	}
	if !noCanvasRubric && !coupledRubric && !ambiguous(g.Outcomes.Rubric) && !ambiguous(g.Outcomes.Grade) && (!definite(g.Outcomes.Rubric) || !definite(g.Outcomes.Grade)) {
		if hold := checkNumeric(); hold != "" {
			holdGrade(g, hold)
			return save()
		}
		g.Outcomes.Rubric = domain.ActionOutcome{Status: "pending"}
		g.Outcomes.Grade = domain.ActionOutcome{Status: "pending"}
		if err := save(); err != nil {
			return err
		}
		var response Submission
		err := s.Client.Write(ctx, "PUT", submissionPath(*doc, source.student.UserID), map[string]any{"rubric_assessment": rubricFields(*v.Assessment), "submission": map[string]any{"posted_grade": entered.String()}}, &response)
		if err != nil {
			g.Outcomes.Rubric, g.Outcomes.Grade = failedOutcome(err), failedOutcome(err)
		} else {
			g.Outcomes.Rubric = domain.ActionOutcome{Status: "succeeded"}
			g.Outcomes.Grade = domain.ActionOutcome{Status: "succeeded"}
			live = response
		}
		if err = save(); err != nil {
			return err
		}
	}
	if (noCanvasRubric || (coupledRubric && definite(g.Outcomes.Rubric))) && !definite(g.Outcomes.Grade) && !ambiguous(g.Outcomes.Grade) {
		fresh, e := GetSubmission(ctx, s.Client, doc.Assignment.CourseID, doc.Assignment.AssignmentID, source.student.UserID)
		if e != nil {
			g.Outcomes.Grade = domain.ActionOutcome{Status: "held", Message: e.Error()}
		} else if !sameAttempt(g.Attempt, attemptRef(fresh)) {
			holdGrade(g, "student resubmitted between actions")
			return save()
		} else {
			if hold := checkNumeric(); hold != "" {
				holdGrade(g, hold)
				return save()
			}
			g.Outcomes.Grade = domain.ActionOutcome{Status: "pending"}
			if err := save(); err != nil {
				return err
			}
			var response Submission
			e = s.Client.Write(ctx, "PUT", submissionPath(*doc, source.student.UserID), map[string]any{"submission": map[string]any{"posted_grade": entered.String()}}, &response)
			if e != nil {
				g.Outcomes.Grade = failedOutcome(e)
			} else {
				g.Outcomes.Grade = domain.ActionOutcome{Status: "succeeded"}
				live = response
			}
		}
		if e = save(); e != nil {
			return e
		}
	}
	if !definite(g.Outcomes.Comment) && domain.PointsOnly(g.Feedback, g.Components) {
		g.Outcomes.Comment = domain.ActionOutcome{Status: "not-requested", Message: "points only; no feedback written"}
		if e := save(); e != nil {
			return e
		}
	}
	if !definite(g.Outcomes.Comment) {
		text, e := render.RenderFeedback(render.FeedbackInput{Rubric: *rubric, Interpretation: v.Interpretation, Components: g.Components, Assessment: g.Assessment, AssignmentPoints: doc.Assignment.Points, Feedback: workspace.ReplaceStudentName(g.Feedback, source.student), Late: isLate(g.LateTiming), Entered: entered, EnteredBlank: g.BlankWork, Header: g.Header})
		if e != nil {
			return e
		}
		text = workspace.ReplaceStudentName(text, source.student)
		// Once an add has begun, retain its exact text across retries even if a
		// teacher subsequently changes the entered grade or the file's feedback.
		if g.Outcomes.Comment.PostedText != "" && (ambiguous(g.Outcomes.Comment) || g.Outcomes.Comment.ID > 0) {
			text = g.Outcomes.Comment.PostedText
		}
		fresh, e := GetSubmission(ctx, s.Client, doc.Assignment.CourseID, doc.Assignment.AssignmentID, source.student.UserID)
		if e != nil {
			holdOutcome(&g.Outcomes.Comment, e.Error())
			g.Outcomes.Comment.PostedText = text
		} else if !sameAttempt(g.Attempt, attemptRef(fresh)) {
			holdGrade(g, "student resubmitted before feedback")
			return save()
		} else {
			e = s.addFeedback(ctx, *doc, source.student.UserID, g.Attempt, text, &g.Outcomes.Comment, fresh, save)
			if e != nil {
				return e
			}
			live = fresh
		}
		if e = save(); e != nil {
			return e
		}
	}
	if g.LateTiming == nil {
		if !definite(g.Outcomes.Late) {
			g.Outcomes.Late = domain.ActionOutcome{Status: "not-requested"}
		}
	} else if !definite(g.Outcomes.Late) {
		if err := s.postLate(ctx, *doc, source.student.UserID, g, save); err != nil {
			return err
		}
	}
	return save()
}

// submissionComments includes comments returned only with prior attempts. A
// history context supplies an association only when all observed contexts agree;
// repeated unscoped comments must not be assigned arbitrarily to one attempt.
func submissionComments(s Submission) []SubmissionComment {
	byID := map[int64]SubmissionComment{}
	associations := map[int64]map[int]bool{}
	add := func(c SubmissionComment, context int) {
		if c.ID <= 0 {
			return
		}
		if _, exists := byID[c.ID]; !exists {
			byID[c.ID] = c
		}
		attempt := context
		if c.Attempt != nil {
			attempt = *c.Attempt
		}
		if attempt > 0 {
			if associations[c.ID] == nil {
				associations[c.ID] = map[int]bool{}
			}
			associations[c.ID][attempt] = true
		}
	}
	for _, c := range s.Comments {
		add(c, 0)
	}
	for _, h := range s.History {
		for _, c := range h.Comments {
			add(c, h.Attempt)
		}
	}
	var out []SubmissionComment
	for _, c := range byID {
		c.Attempt = nil
		if len(associations[c.ID]) == 1 {
			for attempt := range associations[c.ID] {
				a := attempt
				c.Attempt = &a
			}
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func commentsForAttempt(s Submission, attempt int) []SubmissionComment {
	var out []SubmissionComment
	for _, c := range submissionComments(s) {
		if c.Attempt != nil && *c.Attempt == attempt {
			out = append(out, c)
		}
	}
	return out
}
func (s *Service) addFeedback(ctx context.Context, doc domain.ResultsDocument, userID int64, attempt domain.AttemptRef, text string, out *domain.ActionOutcome, live Submission, save func() error) error {
	if out.ID > 0 {
		for _, c := range submissionComments(live) {
			if c.ID == out.ID {
				out.Status = "preserved"
				out.Message = "known comment remains present"
				if c.Comment != out.PostedText {
					out.Message = "known comment was edited in Canvas; the teacher's version is kept"
				}
				return nil
			}
		}
		out.Status = "preserved"
		out.Message = "known comment was deleted in Canvas; it is not posted again"
		return nil
	}
	matches := []SubmissionComment{}
	for _, c := range commentsForAttempt(live, attempt.Attempt) {
		if c.Comment == text {
			matches = append(matches, c)
		}
	}
	if len(matches) >= 1 {
		*out = domain.ActionOutcome{Status: "preserved", PostedText: text, Message: "exact intended text is already present; ownership not assumed"}
		return nil
	}
	before := map[int64]bool{}
	for _, c := range submissionComments(live) {
		before[c.ID] = true
	}
	if reason := s.scoringLockHold(doc.Assignment.CourseID, doc.Assignment.AssignmentID, userID, attempt.Attempt); reason != "" {
		holdOutcome(out, reason)
		return nil
	}
	*out = domain.ActionOutcome{Status: "pending", PostedText: text}
	if err := save(); err != nil {
		return err
	}
	var response Submission
	err := s.Client.Write(ctx, "PUT", submissionPath(doc, userID), map[string]any{"comment": s.commentFields(text, attempt.Attempt)}, &response)
	if err != nil {
		*out = failedOutcome(err)
		out.PostedText = text
		return nil
	}
	// Canvas accepted the write. Its reply does not reliably echo the new
	// comment, and the teacher sees the result in Canvas, so do not second-guess it.
	id := int64(0)
	for _, c := range response.Comments {
		if !before[c.ID] && c.ID > id && c.Comment == text {
			id = c.ID
		}
	}
	*out = domain.ActionOutcome{Status: "succeeded", ID: id, PostedText: text}
	return nil
}

func (s *Service) postRevision(ctx context.Context, doc *domain.ResultsDocument, row *domain.StudentResult, v domain.ValidatedStudent, source postSource, live Submission, save func() error) error {
	r := row.ReviseFeedback
	var original *domain.ExistingComment
	for i := range source.work.Comments {
		if source.work.Comments[i].ID == r.CommentID {
			original = &source.work.Comments[i]
		}
	}
	var current *SubmissionComment
	comments := submissionComments(live)
	for i := range comments {
		if comments[i].ID == r.CommentID {
			current = &comments[i]
		}
	}
	if current == nil {
		holdOutcome(&r.Outcome, "selected comment was deleted; no recreation")
		r.Outcome.ID = r.CommentID
		return save()
	}
	if current.Attempt == nil || *current.Attempt != r.Attempt.Attempt {
		holdOutcome(&r.Outcome, "selected comment attempt association is unavailable or differs from target")
		return save()
	}
	text := workspace.ReplaceStudentName(r.Feedback, source.student)
	if r.Assessment != nil {
		parts, e := partPoints(doc, source.writtenItems, v.Interpretation)
		if e != nil {
			return e
		}
		text, e = render.RenderFeedback(render.FeedbackInput{Rubric: *doc.Basis(), Interpretation: v.Interpretation, Components: r.Assessment.Components, Assessment: r.Assessment.Assessment, AssignmentPoints: doc.Assignment.Points, Feedback: text, OmitAssessment: doc.Assignment.NewQuiz, AutoScored: autoScoredFor(doc, source.work, r.Attempt.Attempt), PartPoints: parts, Header: r.Header})
		if e != nil {
			return e
		}
		text = workspace.ReplaceStudentName(text, source.student)
	}
	if ambiguous(r.Outcome) {
		if current.Comment == r.Outcome.PostedText {
			r.Outcome.Status = "preserved"
			r.Outcome.Message = "requested replacement already present"
			return save()
		}
		r.Outcome.Status = "uncertain"
		r.Outcome.Message = "previous edit completion uncertain; do not restore over live text"
		return save()
	}
	if original == nil || current.Comment != original.Text {
		r.Outcome = domain.ActionOutcome{Status: "held", ID: r.CommentID, Message: "selected comment changed since pull; pull the current comment before revising"}
		return save()
	}
	if current.Comment == text {
		r.Outcome = domain.ActionOutcome{Status: "preserved", ID: r.CommentID, PostedText: text}
		return save()
	}
	if reason := s.scoringLockHold(doc.Assignment.CourseID, doc.Assignment.AssignmentID, source.student.UserID, r.Attempt.Attempt); reason != "" {
		holdOutcome(&r.Outcome, reason)
		return save()
	}
	r.Outcome = domain.ActionOutcome{Status: "pending", ID: r.CommentID, PostedText: text}
	if e := save(); e != nil {
		return e
	}
	var response SubmissionComment
	e := s.Client.Write(ctx, "PUT", submissionPath(*doc, source.student.UserID)+fmt.Sprintf("/comments/%d", r.CommentID), map[string]any{"comment": text}, &response)
	if e != nil {
		r.Outcome = failedOutcome(e)
		r.Outcome.ID = r.CommentID
		r.Outcome.PostedText = text
	} else if response.ID == r.CommentID && response.Comment == text {
		r.Outcome = domain.ActionOutcome{Status: "succeeded", ID: r.CommentID, PostedText: text}
	} else {
		r.Outcome = domain.ActionOutcome{Status: "uncertain", ID: r.CommentID, PostedText: text, Message: "comment edit response did not confirm selected ID/text"}
	}
	return save()
}

// isLate reports whether the agent's late timing marks the attempt late.
func isLate(t *domain.LateTiming) bool { return t != nil && t.Status == "late" }

// commentFields is an ordinary submission comment. While individual group
// results are posting, group_comment is explicitly false so Canvas never copies
// the private text to clubmates.
func (s *Service) commentFields(text string, attempt int) map[string]any {
	fields := map[string]any{"text_comment": text, "attempt": attempt}
	if s.privateGroupComments {
		fields["group_comment"] = false
	}
	return fields
}
