package workflow

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

// Paper corrections: Engine facts only. Wording lives in the teacher's
// context/grading.md `corrections` block; the Engine reads templates, matches
// them and does the exact arithmetic. Canvas writes go through SetSubmission.

// correctionExplainWindow is how close a teacher comment must be to a
// version's graded_at for the comment to explain that version. CE-SE posts
// write score and comment together; a hand edit in the gradebook has none.
const correctionExplainWindow = 5 * time.Minute

// DefaultTrayDays is how far back the tray reads. It limits reading only; it
// is not a correction window.
const DefaultTrayDays = 30

var correctionsNow = time.Now

// CorrectionRow is one student on one assignment.
type CorrectionRow struct {
	StudentRef string `json:"student_ref"`
	Alias      string `json:"alias"`
	Attempt    int    `json:"attempt"`
	// Earned is the first score given; see scoreChanges.
	Earned string `json:"earned"`
	// Entered is the current entered score in Canvas.
	Entered string `json:"entered"`
	// NewScore is the score the teacher's policy suggests: half back, held to
	// any cap (equals Earned when the policy would not raise it).
	NewScore string `json:"new_score"`
	// CanCorrect is false when the policy suggests no raise, or when
	// AboveHalfBack is true. It never limits what the teacher may post.
	CanCorrect bool `json:"can_correct"`
	// AboveHalfBack is true when an explained Entered score (a regraded new
	// attempt, a "My call") already meets NewScore; posting would lower it.
	AboveHalfBack bool `json:"above_half_back"`
	// Done is true when a teacher comment already matches the corrections
	// comment template (one round only).
	Done bool `json:"done"`
	// HandEntered is true when Entered differs from Earned and no teacher
	// comment explains it.
	HandEntered bool `json:"hand_entered"`
}

// CorrectionsRoster is the per-assignment read for the corrections box.
type CorrectionsRoster struct {
	Course         string          `json:"course"`
	AssignmentID   int64           `json:"assignment_id"`
	AssignmentName string          `json:"assignment_name"`
	PointsPossible string          `json:"points_possible"`
	Rows           []CorrectionRow `json:"rows"`
}

// TrayRow is one unexplained score change in a saved course.
type TrayRow struct {
	AssignmentID   int64  `json:"assignment_id"`
	AssignmentName string `json:"assignment_name"`
	PointsPossible string `json:"points_possible"`
	StudentRef     string `json:"student_ref"`
	Alias          string `json:"alias"`
	Attempt        int    `json:"attempt"`
	From           string `json:"from"`
	To             string `json:"to"`
	Earned         string `json:"earned"`
	// HalfBack is the score the teacher's policy suggests.
	HalfBack string `json:"half_back"`
	// DiffersFromHalfBack is true when To is not that suggestion.
	DiffersFromHalfBack bool   `json:"differs_from_half_back"`
	GradedAt            string `json:"graded_at"`
}

// CorrectionsTray is the changed-in-Canvas read for one course.
type CorrectionsTray struct {
	Course string    `json:"course"`
	Days   int       `json:"days"`
	Rows   []TrayRow `json:"rows"`
}

// CorrectionsPolicy returns the corrections block of context/grading.md; an
// absent file or block yields an empty policy.
func (s *Service) CorrectionsPolicy() (domain.CorrectionsPolicy, error) {
	var cfg domain.GradingConfig
	_, err := workspace.ReadTeacherDocument(s.Root, "context/grading.md", &cfg)
	if errors.Is(err, os.ErrNotExist) {
		return domain.CorrectionsPolicy{}, nil
	}
	if err != nil {
		return domain.CorrectionsPolicy{}, err
	}
	if cfg.Corrections == nil {
		return domain.CorrectionsPolicy{}, nil
	}
	if err := cfg.Corrections.Validate(); err != nil {
		return domain.CorrectionsPolicy{}, err
	}
	return *cfg.Corrections, nil
}

// RenderCorrectionTemplate fills {date}, {from}, {to} and {earned}. Unknown
// keys in values are ignored and missing ones are left as written.
func RenderCorrectionTemplate(template string, values map[string]string) string {
	return correctionPlaceholder.ReplaceAllStringFunc(template, func(m string) string {
		if v, ok := values[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

var correctionPlaceholder = regexp.MustCompile(`\{(date|from|to|earned)\}`)

// correctionMatcher recognises comments written from one template.
type correctionMatcher struct {
	re    *regexp.Regexp
	names []string
}

func compileCorrectionTemplate(template string) (*correctionMatcher, error) {
	if strings.TrimSpace(template) == "" {
		return nil, fmt.Errorf("empty template")
	}
	var b strings.Builder
	b.WriteString(`(?s)^\s*`)
	m := &correctionMatcher{}
	last := 0
	for _, loc := range correctionPlaceholder.FindAllStringSubmatchIndex(template, -1) {
		b.WriteString(regexp.QuoteMeta(template[last:loc[0]]))
		b.WriteString(`(.+?)`)
		m.names = append(m.names, template[loc[2]:loc[3]])
		last = loc[1]
	}
	b.WriteString(regexp.QuoteMeta(template[last:]))
	b.WriteString(`\s*$`)
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, err
	}
	m.re = re
	return m, nil
}

// match returns the text each placeholder matched, or nil.
func (m *correctionMatcher) match(text string) map[string]string {
	caps := m.re.FindStringSubmatch(text)
	if caps == nil {
		return nil
	}
	out := map[string]string{}
	for i, name := range m.names {
		out[name] = strings.TrimSpace(caps[i+1])
	}
	return out
}

type correctionMatchers struct {
	comment, call *correctionMatcher
	policy        domain.CorrectionsPolicy
}

func (s *Service) correctionMatchers(needCall bool) (correctionMatchers, error) {
	policy, err := s.CorrectionsPolicy()
	if err != nil {
		return correctionMatchers{}, err
	}
	out := correctionMatchers{policy: policy}
	if strings.TrimSpace(policy.Daily) == "" {
		return out, fmt.Errorf("context/grading.md has no corrections block (corrections.daily is missing); add it before using paper corrections")
	}
	if out.comment, err = compileCorrectionTemplate(policy.Comment); err != nil {
		return out, fmt.Errorf("context/grading.md is missing corrections.comment (the corrections comment template)")
	}
	if needCall {
		if out.call, err = compileCorrectionTemplate(policy.TeacherCall); err != nil {
			return out, fmt.Errorf("context/grading.md is missing corrections.teacher_call (the \"my call\" comment template)")
		}
	}
	return out, nil
}

func parseScore(n interface{ String() string }) *big.Rat {
	r, ok := new(big.Rat).SetString(strings.TrimSpace(n.String()))
	if !ok {
		return nil
	}
	return r
}

func ratText(r *big.Rat) string { return domain.RoundRat(r, 6).String() }

func scoreOf(sub Submission) *big.Rat {
	if sub.EnteredScore == nil {
		return nil
	}
	return parseScore(sub.EnteredScore)
}

// scoreFeed reads every grading version of one assignment, oldest first, by
// student. submission_history cannot be used here: it keeps one version per
// attempt, so a score changed by hand hides the score before it.
func (s *Service) scoreFeed(ctx context.Context, courseID, assignmentID int64) (map[int64][]Submission, error) {
	var versions []Submission
	path := fmt.Sprintf("/api/v1/courses/%d/gradebook_history/feed?assignment_id=%d&ascending=true&per_page=100", courseID, assignmentID)
	if err := s.Client.List(ctx, path, &versions); err != nil {
		return nil, fmt.Errorf("read score history: %w", err)
	}
	out := map[int64][]Submission{}
	for _, v := range versions {
		out[v.UserID] = append(out[v.UserID], v)
	}
	return out, nil
}

// scoreChanges returns the versions that set a different entered score, oldest
// first and ending at the submission's current score. The first is the earned
// score, before any late deduction. A zero before a real score is a
// placeholder for work not yet turned in, not the earned score.
func scoreChanges(sub Submission, feed []Submission) []Submission {
	if scoreOf(sub) == nil {
		return nil
	}
	var out []Submission
	for _, v := range append(append([]Submission(nil), feed...), sub) {
		score := scoreOf(v)
		if score == nil || len(out) > 0 && scoreOf(out[len(out)-1]).Cmp(score) == 0 {
			continue
		}
		out = append(out, v)
	}
	if len(out) > 1 && scoreOf(out[0]).Sign() == 0 {
		out = out[1:]
	}
	return out
}

func teacherComments(sub Submission, teacherID int64) []SubmissionComment {
	var out []SubmissionComment
	for _, c := range sub.Comments {
		if c.AuthorID == teacherID {
			out = append(out, c)
		}
	}
	return out
}

// versionExplained reports whether a teacher comment accounts for version v.
// Either the comment was created within correctionExplainWindow of v's
// graded_at (CE-SE writes score and comment together), or it is a later
// comment matching the comment or teacher_call template whose {to} equals v's
// entered score (a "My call" comment is posted after the hand edit).
func versionExplained(comments []SubmissionComment, v Submission, m correctionMatchers) bool {
	to := scoreOf(v)
	var gradedAt time.Time
	if v.GradedAt != nil {
		gradedAt, _ = time.Parse(time.RFC3339, *v.GradedAt)
	}
	for _, c := range comments {
		if !gradedAt.IsZero() {
			if created, err := time.Parse(time.RFC3339, c.CreatedAt); err == nil {
				d := created.Sub(gradedAt)
				if d < 0 {
					d = -d
				}
				if d <= correctionExplainWindow {
					return true
				}
			}
		}
		for _, tm := range []*correctionMatcher{m.comment, m.call} {
			if tm == nil || to == nil {
				continue
			}
			if caps := tm.match(c.Comment); caps != nil {
				if said, ok := new(big.Rat).SetString(caps["to"]); ok && said.Cmp(to) == 0 {
					return true
				}
			}
		}
	}
	return false
}

func commentDone(comments []SubmissionComment, m correctionMatchers) bool {
	for _, c := range comments {
		if m.comment.match(c.Comment) != nil {
			return true
		}
	}
	return false
}

func pointsDecimal(a Assignment) (domain.Decimal, error) {
	return domain.ParseDecimal(a.Points.String())
}

// CorrectionsRoster reads one assignment for the corrections box.
func (s *Service) CorrectionsRoster(ctx context.Context, courseNickname string, assignmentID int64) (CorrectionsRoster, error) {
	out := CorrectionsRoster{AssignmentID: assignmentID, Rows: []CorrectionRow{}}
	matchers, err := s.correctionMatchers(false)
	if err != nil {
		return out, err
	}
	course, err := s.Course(courseNickname)
	if err != nil {
		return out, err
	}
	out.Course = course.Nickname
	assignment, err := GetAssignment(ctx, s.Client, course.ID, assignmentID)
	if err != nil {
		return out, err
	}
	possible, err := pointsDecimal(assignment)
	if err != nil {
		return out, fmt.Errorf("%q has no point value to correct against", assignment.Name)
	}
	out.AssignmentName, out.PointsPossible = assignment.Name, possible.String()
	roster, err := s.directStudents(ctx, course.ID)
	if err != nil {
		return out, err
	}
	subs, err := Submissions(ctx, s.Client, course.ID, assignmentID, true)
	if err != nil {
		return out, err
	}
	teacherID, err := s.currentTeacherID(ctx)
	if err != nil {
		return out, err
	}
	feed, err := s.scoreFeed(ctx, course.ID, assignmentID)
	if err != nil {
		return out, err
	}
	byUser := map[int64]*workspace.Student{}
	for i := range roster {
		byUser[roster[i].UserID] = &roster[i]
	}
	for _, sub := range subs {
		st := byUser[sub.UserID]
		if st == nil {
			continue
		}
		versions := scoreChanges(sub, feed[sub.UserID])
		if len(versions) == 0 {
			continue
		}
		earned, latest := scoreOf(versions[0]), versions[len(versions)-1]
		current := scoreOf(latest)
		comments := teacherComments(sub, teacherID)
		row := CorrectionRow{StudentRef: st.Ref, Alias: st.Alias, Attempt: sub.Attempt,
			Earned: ratText(earned), Entered: ratText(current), NewScore: ratText(earned)}
		if next, changed := matchers.policy.Suggest(possible, domain.RoundRat(earned, 6)); changed {
			row.NewScore, row.CanCorrect = next.String(), true
		}
		row.Done = commentDone(comments, matchers)
		row.HandEntered = current.Cmp(earned) != 0 && !versionExplained(comments, latest, matchers)
		if row.CanCorrect && !row.HandEntered && current.Cmp(earned) != 0 {
			if next, ok := new(big.Rat).SetString(row.NewScore); ok && current.Cmp(next) >= 0 {
				row.CanCorrect, row.AboveHalfBack = false, true
			}
		}
		out.Rows = append(out.Rows, row)
	}
	sort.Slice(out.Rows, func(i, j int) bool { return out.Rows[i].Alias < out.Rows[j].Alias })
	return out, nil
}

// CorrectionsTray lists score changes in a saved course that no teacher
// comment explains. days limits how far back it reads (0 means DefaultTrayDays).
func (s *Service) CorrectionsTray(ctx context.Context, courseNickname string, days int) (CorrectionsTray, error) {
	if days <= 0 {
		days = DefaultTrayDays
	}
	out := CorrectionsTray{Days: days, Rows: []TrayRow{}}
	matchers, err := s.correctionMatchers(true)
	if err != nil {
		return out, err
	}
	course, err := s.Course(courseNickname)
	if err != nil {
		return out, err
	}
	out.Course = course.Nickname
	since := correctionsNow().UTC().AddDate(0, 0, -days).Format(time.RFC3339)
	var subs []Submission
	path := fmt.Sprintf("/api/v1/courses/%d/students/submissions?student_ids[]=all&graded_since=%s&include[]=submission_comments&per_page=100", course.ID, since)
	if err := s.Client.List(ctx, path, &subs); err != nil {
		return out, err
	}
	var assignments []Assignment
	if err := s.Client.List(ctx, fmt.Sprintf("/api/v1/courses/%d/assignments?per_page=100", course.ID), &assignments); err != nil {
		return out, err
	}
	byAssignment := map[int64]Assignment{}
	for _, a := range assignments {
		byAssignment[a.ID] = a
	}
	roster, err := s.directStudents(ctx, course.ID)
	if err != nil {
		return out, err
	}
	teacherID, err := s.currentTeacherID(ctx)
	if err != nil {
		return out, err
	}
	byUser := map[int64]*workspace.Student{}
	for i := range roster {
		byUser[roster[i].UserID] = &roster[i]
	}
	feeds := map[int64]map[int64][]Submission{}
	for _, sub := range subs {
		st, assignment := byUser[sub.UserID], byAssignment[sub.AssignmentID]
		// Canvas gives a person's ID as grader only for scores a person entered;
		// quiz autograding is not a hand edit. History is read only for
		// assignments that still have something to explain.
		if st == nil || assignment.ID == 0 || scoreOf(sub) == nil || sub.GraderID == nil || *sub.GraderID <= 0 ||
			versionExplained(teacherComments(sub, teacherID), sub, matchers) {
			continue
		}
		feed, read := feeds[assignment.ID]
		if !read {
			if feed, err = s.scoreFeed(ctx, course.ID, assignment.ID); err != nil {
				return out, err
			}
			feeds[assignment.ID] = feed
		}
		row, ok := trayRow(sub, feed[sub.UserID], assignment, teacherID, matchers)
		if !ok {
			continue
		}
		row.StudentRef, row.Alias = st.Ref, st.Alias
		out.Rows = append(out.Rows, row)
	}
	sort.Slice(out.Rows, func(i, j int) bool {
		if out.Rows[i].GradedAt != out.Rows[j].GradedAt {
			return out.Rows[i].GradedAt > out.Rows[j].GradedAt
		}
		return out.Rows[i].Alias < out.Rows[j].Alias
	})
	return out, nil
}

// trayRow applies the unexplained rule: the latest score change has a score
// before it and no teacher comment explains it.
func trayRow(sub Submission, feed []Submission, assignment Assignment, teacherID int64, m correctionMatchers) (TrayRow, bool) {
	versions := scoreChanges(sub, feed)
	if len(versions) < 2 {
		return TrayRow{}, false
	}
	latest, before := versions[len(versions)-1], versions[len(versions)-2]
	from, to := scoreOf(before), scoreOf(latest)
	if versionExplained(teacherComments(sub, teacherID), latest, m) {
		return TrayRow{}, false
	}
	earned := scoreOf(versions[0])
	row := TrayRow{AssignmentID: assignment.ID, AssignmentName: assignment.Name, Attempt: sub.Attempt,
		From: ratText(from), To: ratText(to), Earned: ratText(earned), HalfBack: ratText(earned)}
	if latest.GradedAt != nil {
		row.GradedAt = *latest.GradedAt
	}
	if possible, err := pointsDecimal(assignment); err == nil {
		row.PointsPossible = possible.String()
		if next, changed := m.policy.Suggest(possible, domain.RoundRat(earned, 6)); changed {
			row.HalfBack = next.String()
		}
	}
	half, _ := new(big.Rat).SetString(row.HalfBack)
	row.DiffersFromHalfBack = to.Cmp(half) != 0
	return row, true
}
