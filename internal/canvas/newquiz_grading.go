package canvas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
)

// NewQuizGrading is one attempt's current New Quiz result, read through the
// chain SpeedGrader uses. Items are the raw session_item_results rows, kept
// whole so a write can send back every field it does not change. The grading
// token stays unexported and is never persisted.
//
// This follows an undocumented internal New Quizzes protocol observed in
// SpeedGrader on 2026-10-29 (docs/new-quiz-written-work-spec.md).
type NewQuizGrading struct {
	QuizSessionID string
	ResultID      string
	// FudgePoints is the current result's fudge_points exactly as read
	// (null or a number); nil means the field was absent, so it is unknown.
	FudgePoints json.RawMessage
	// Score and PointsPossible are the current result's quiz total as Canvas
	// reports it (auto-scored items, written items and fudge points).
	Score, PointsPossible string
	Items                 []map[string]any

	httpc  *http.Client
	host   string
	token  string
	client *Client
}

// NewQuizSession is one assignment's native New Quizzes session, shared by
// the students read through it, so a class of students costs one sign-in
// instead of one per student. It is safe for concurrent use. Its token stays
// unexported. When the native host rejects the token, the session signs in
// again once and repeats the read.
type NewQuizSession struct {
	client                 *Client
	courseID, assignmentID int64
	mu                     sync.Mutex
	n                      *nqNative
}

// NewQuizSession opens the native session for one assignment.
func (c *Client) NewQuizSession(ctx context.Context, courseID, assignmentID int64) (*NewQuizSession, error) {
	if courseID <= 0 || assignmentID <= 0 {
		return nil, &Error{Kind: "validation"}
	}
	n, err := c.newQuizNative(ctx, courseID, assignmentID)
	if err != nil {
		return nil, c.mapNative(err)
	}
	return &NewQuizSession{client: c, courseID: courseID, assignmentID: assignmentID, n: n}, nil
}

func (s *NewQuizSession) native() *nqNative {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n
}

// renew signs in again unless another caller already replaced stale.
func (s *NewQuizSession) renew(ctx context.Context, stale *nqNative) (*nqNative, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.n != stale {
		return s.n, nil
	}
	n, err := s.client.newQuizNative(ctx, s.courseID, s.assignmentID)
	if err != nil {
		return nil, s.client.mapNative(err)
	}
	s.n = n
	return n, nil
}

// withNative runs a read on the current native session, signing in again
// once if the native host rejected its token.
func withNative[T any](ctx context.Context, s *NewQuizSession, read func(*nqNative) (T, error)) (T, error) {
	n := s.native()
	out, err := read(n)
	var ce *Error
	if err == nil || !errors.As(err, &ce) || ce.Kind != "authentication" {
		return out, err
	}
	if n, err = s.renew(ctx, n); err != nil {
		return out, err
	}
	return read(n)
}

// ResultVersion reads the ID of the attempt's current result. Every
// SpeedGrader save creates a new one, including a save that changes only an
// item comment.
func (s *NewQuizSession) ResultVersion(ctx context.Context, participantSessionID, quizSessionID string) (string, error) {
	g, err := withNative(ctx, s, func(n *nqNative) (*NewQuizGrading, error) {
		return n.session(ctx, participantSessionID, quizSessionID)
	})
	if err != nil {
		return "", err
	}
	return g.ResultID, nil
}

// NewQuizFilesRead is one attempt's uploaded files and, when the read went
// through the grading session for the expected quiz session, the attempt's
// current result version (as ResultVersion reads it).
type NewQuizFilesRead struct {
	Files         []NewQuizFile
	ResultVersion string
	Result        *NewQuizGrading
}

// Files reads one attempt's uploaded files, as Client.NewQuizFiles does,
// through this session, and the result version it sees on the way, so a pull
// needs no separate ResultVersion read for that student.
func (s *NewQuizSession) Files(ctx context.Context, userID int64, attempt int, itemIDs map[string]bool, participantSessionID, quizSessionID string) (NewQuizFilesRead, error) {
	return withNative(ctx, s, func(n *nqNative) (NewQuizFilesRead, error) {
		files, result, err := n.files(ctx, userID, attempt, itemIDs, participantSessionID, quizSessionID)
		read := NewQuizFilesRead{Files: files, Result: result}
		if result != nil {
			read.ResultVersion = result.ResultID
		}
		return read, err
	})
}

// NewQuizGrading reads the current result of the attempt behind one
// participant session. quizSessionID, when known from the Canvas submission,
// must match the session the grading token is for.
func (c *Client) NewQuizGrading(ctx context.Context, courseID, assignmentID int64, participantSessionID, quizSessionID string) (*NewQuizGrading, error) {
	if strings.TrimSpace(participantSessionID) == "" {
		return nil, &Error{Kind: "validation"}
	}
	s, err := c.NewQuizSession(ctx, courseID, assignmentID)
	if err != nil {
		return nil, err
	}
	return s.Grading(ctx, participantSessionID, quizSessionID)
}

// Grading reads the current result of one attempt, as Client.NewQuizGrading
// does, through this session.
func (s *NewQuizSession) Grading(ctx context.Context, participantSessionID, quizSessionID string) (*NewQuizGrading, error) {
	if strings.TrimSpace(participantSessionID) == "" {
		return nil, &Error{Kind: "validation"}
	}
	g, err := withNative(ctx, s, func(n *nqNative) (*NewQuizGrading, error) {
		return n.session(ctx, participantSessionID, quizSessionID)
	})
	if err != nil {
		return nil, err
	}
	var raw json.RawMessage
	if err = secureJSON(ctx, g.client, g.httpc, http.MethodGet, g.host+"/api/quiz_sessions/"+url.PathEscape(g.QuizSessionID)+"/results/"+url.PathEscape(g.ResultID)+"/session_item_results", g.token, "Signature", nil, &raw); err != nil {
		return nil, g.client.mapNative(fmt.Errorf("item results step failed: %w", err))
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&g.Items) != nil || len(g.Items) == 0 {
		return nil, fmt.Errorf("item results step failed: %w", &Error{Kind: "validation"})
	}
	return g, nil
}

// session reads the grading token and the quiz session's current result.
func (n *nqNative) session(ctx context.Context, participantSessionID, quizSessionID string) (*NewQuizGrading, error) {
	if strings.TrimSpace(participantSessionID) == "" {
		return nil, &Error{Kind: "validation"}
	}
	var grade struct {
		Host      string           `json:"host"`
		Token     string           `json:"token"`
		SessionID nativeResourceID `json:"quiz_api_quiz_session_id"`
	}
	if err := secureJSON(ctx, n.client, n.httpc, http.MethodGet, n.backend+"/api/participant_sessions/"+url.PathEscape(participantSessionID)+"/grade", "Bearer "+n.token, "", nil, &grade); err != nil {
		return nil, n.mapped(fmt.Errorf("grading session step failed: %w", err))
	}
	host, err := trustedInstructureOrigin(grade.Host)
	if err != nil || grade.Token == "" || grade.SessionID == "" {
		return nil, fmt.Errorf("grading session step failed: %w", &Error{Kind: "validation"})
	}
	if quizSessionID != "" && string(grade.SessionID) != quizSessionID {
		return nil, fmt.Errorf("the quiz session changed since Canvas reported this attempt: %w", &Error{Kind: "validation"})
	}
	g := &NewQuizGrading{QuizSessionID: string(grade.SessionID), httpc: n.httpc, host: host, token: grade.Token, client: n.client}
	var session struct {
		Authoritative map[string]json.RawMessage `json:"authoritative_result"`
	}
	if err = secureJSON(ctx, n.client, n.httpc, http.MethodGet, host+"/api/quiz_sessions/"+url.PathEscape(g.QuizSessionID), grade.Token, "Signature", nil, &session); err != nil {
		return nil, n.mapped(fmt.Errorf("quiz session step failed: %w", err))
	}
	var id json.Number
	if json.Unmarshal(session.Authoritative["id"], &id) != nil || id == "" {
		return nil, fmt.Errorf("quiz session step failed: %w", &Error{Kind: "validation"})
	}
	g.ResultID = id.String()
	g.FudgePoints = session.Authoritative["fudge_points"]
	var score, possible json.Number
	if json.Unmarshal(session.Authoritative["score"], &score) == nil && json.Unmarshal(session.Authoritative["points_possible"], &possible) == nil {
		g.Score, g.PointsPossible = score.String(), possible.String()
	}
	return g, nil
}

// NewQuizItemResult is one item's current state in the quiz result.
type NewQuizItemResult struct {
	// Score is empty when the item is ungraded (no score or null); an explicit
	// zero is "0". Any other value is passed through for the caller to parse.
	Score, GradeStatus, Attempt string
	// Comment is the grader's item comment (HTML), empty when there is none.
	Comment string
	// PointsPossible is the item's points as the result reports them.
	PointsPossible string
	// Answered: the row carries a non-empty student response value.
	Answered bool
}

// Item reads one item's current score, grade status, attempt and grader
// comment.
func (g *NewQuizGrading) Item(entryID string) (NewQuizItemResult, bool) {
	for _, it := range g.Items {
		if fmt.Sprint(it["item_id"]) != entryID {
			continue
		}
		scored, _ := it["scored_data"].(map[string]any)
		feedback, _ := it["feedback"].(map[string]any)
		grader, _ := feedback["grader_feedback"].(map[string]any)
		comment, _ := grader["content"].(string)
		answered := false
		switch v := scored["value"].(type) {
		case nil:
		case string:
			answered = strings.TrimSpace(v) != ""
		case []any:
			answered = len(v) > 0
		case map[string]any:
			answered = len(v) > 0
		default:
			answered = true
		}
		score := ""
		if v, ok := it["score"]; ok && v != nil {
			score = fmt.Sprint(v)
		}
		return NewQuizItemResult{Score: score, GradeStatus: fmt.Sprint(scored["grade_status"]), Attempt: fmt.Sprint(it["attempt"]), Comment: comment, PointsPossible: fmt.Sprint(it["points_possible"]), Answered: answered}, true
	}
	return NewQuizItemResult{}, false
}

// ItemIDs lists the item IDs of every row in the result, in order.
func (g *NewQuizGrading) ItemIDs() []string {
	ids := make([]string, 0, len(g.Items))
	for _, it := range g.Items {
		ids = append(ids, fmt.Sprint(it["item_id"]))
	}
	return ids
}

// PostScores sends SpeedGrader's result write: every item of the attempt,
// with only the named items' scores changed, their grade status set to
// graded and, where given, their grader comment (HTML) set, and the fudge
// points read with the result. It returns the new result version's ID and
// stores the new quiz total in Score and PointsPossible. There is no retry.
func (g *NewQuizGrading) PostScores(ctx context.Context, scores, comments map[string]string) (string, error) {
	if g.FudgePoints == nil {
		return "", fmt.Errorf("current fudge points were not readable: %w", &Error{Kind: "validation"})
	}
	body, err := newQuizResultBody(g.Items, scores, comments, g.FudgePoints)
	if err != nil {
		return "", err
	}
	var out struct {
		ID             json.Number `json:"id"`
		Score          json.Number `json:"score"`
		PointsPossible json.Number `json:"points_possible"`
	}
	path := "/api/quiz_sessions/" + url.PathEscape(g.QuizSessionID) + "/results"
	if err = secureJSON(context.WithoutCancel(ctx), g.client, g.httpc, http.MethodPost, g.host+path, g.token, "Signature", body, &out); err != nil {
		// A write that may have landed is uncertain, as for ordinary Canvas
		// writes: lost connection, timeout, redirect or server error, or a
		// success whose body could not be used.
		var ce *Error
		if errors.As(err, &ce) && (ce.Kind == "transport" || writeStatusUncertain(ce.Status) || (ce.Status >= 200 && ce.Status < 300)) {
			ce.Uncertain = true
		}
		g.noteWrite(path, err)
		return "", g.client.mapNative(fmt.Errorf("item score write failed: %w", err))
	}
	g.noteWrite(path, nil)
	if out.ID == "" {
		return "", fmt.Errorf("item score write returned no result version: %w", &Error{Kind: "validation", Uncertain: true})
	}
	g.Score, g.PointsPossible = out.Score.String(), out.PointsPossible.String()
	return out.ID.String(), nil
}

// snakeKey matches field names made of lowercase words joined by
// underscores. Keys that are IDs (choice UUIDs, numbered blanks) do not
// match and keep their exact spelling.
var snakeKey = regexp.MustCompile(`^[a-z]+(_[a-z]+)+$`)

func camelKey(k string) string {
	if !snakeKey.MatchString(k) {
		return k
	}
	parts := strings.Split(k, "_")
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return strings.Join(parts, "")
}

func camelize(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[camelKey(k)] = camelize(x)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = camelize(x)
		}
		return out
	}
	return v
}

// newQuizResultBody builds the observed request: each read row in camelCase
// at every level, without grading_method, with errors {} and graderId null;
// gradedAt stays as read. An item comment is feedback.graderFeedback.content
// beside the untouched itemFeedback. Every named item must be in the result.
func newQuizResultBody(items []map[string]any, scores, comments map[string]string, fudge json.RawMessage) (map[string]any, error) {
	seen := map[string]bool{}
	results := make([]any, 0, len(items))
	for _, it := range items {
		row := camelize(it).(map[string]any)
		delete(row, "gradingMethod")
		row["errors"] = map[string]any{}
		row["graderId"] = nil
		id := fmt.Sprint(it["item_id"])
		if score, ok := scores[id]; ok {
			row["score"] = json.Number(score)
			scored, _ := row["scoredData"].(map[string]any)
			if scored == nil {
				scored = map[string]any{}
				row["scoredData"] = scored
			}
			scored["gradeStatus"] = "graded"
			seen[id] = true
		}
		if comment, ok := comments[id]; ok {
			feedback, _ := row["feedback"].(map[string]any)
			if feedback == nil {
				feedback = map[string]any{}
				row["feedback"] = feedback
			}
			feedback["graderFeedback"] = map[string]any{"content": comment}
		}
		results = append(results, row)
	}
	for id := range scores {
		if !seen[id] {
			return nil, fmt.Errorf("item %s is not in the current quiz result: %w", id, &Error{Kind: "validation"})
		}
	}
	return map[string]any{"results": results, "fudge_points": fudge}, nil
}

// noteWrite reports the grading write to the client's audit hook once, with
// the path only (no host, token or query).
func (g *NewQuizGrading) noteWrite(path string, err error) {
	if g.client == nil || g.client.OnWrite == nil {
		return
	}
	status, uncertain := 200, false
	if err != nil {
		status = 0
		var ce *Error
		if errors.As(err, &ce) {
			status, uncertain = ce.Status, ce.Uncertain
		}
	}
	g.client.OnWrite(http.MethodPost, path, status, uncertain)
}

// mapNative applies the client's error mapping, tolerating a nil client.
func (c *Client) mapNative(err error) error {
	if c != nil && c.MapError != nil {
		return c.MapError(err)
	}
	return err
}
