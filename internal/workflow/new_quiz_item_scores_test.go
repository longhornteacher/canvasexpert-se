package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

type anyHostTransport struct {
	destination *url.URL
	base        http.RoundTripper
}

func (t anyHostTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c := r.Clone(r.Context())
	u := *r.URL
	c.Host = u.Host
	u.Scheme, u.Host = t.destination.Scheme, t.destination.Host
	c.URL = &u
	return t.base.RoundTrip(c)
}

// itemScoreFixture fakes Canvas and the New Quizzes hosts for one student
// whose essay item 8001 (quiz item 21, 15 points) is scored 80/100 on the
// rubric, so 12 item points.
func itemScoreFixture(t *testing.T, liveScore string, failFirstPost bool, closing string, liveGradedAt ...string) (s *Service, resultsPath string, posts, comments *int, body *map[string]any, commentText *string) {
	t.Helper()
	t.Cleanup(func() {
		fixtureFudge, fixturePriorFudge = "", ""
		fixtureEarlierItem, fixtureEmptyCurrentRow = false, false
		fixtureUnnamed = nil
	})
	posts, comments, body, commentText = new(int), new(int), new(map[string]any), new(string)
	assignment := fixtureAssignment()
	assignment.NewQuiz = true
	assignmentJSON, _ := json.Marshal(assignment)
	live := fixtureSubmission(5)
	live.Score = (*json.Number)(&liveScore)
	pulledGradedAt, pulledResult := "2026-10-07T13:00:00Z", "900"
	if liveScore == "result-changed" {
		liveScore, pulledResult = "15", "899"
	}
	live.GradedAt = &pulledGradedAt
	if len(liveGradedAt) > 0 {
		live.GradedAt = &liveGradedAt[0]
	}
	landed := false
	resultItem, quizItem := "8001", ""
	if fixtureEarlierItem {
		resultItem, quizItem = "7001", "7001"
	}
	fudge, fudgeValue := "null", 0.0
	if fixturePriorFudge != "" {
		fudge = fixturePriorFudge
	}
	live.ExternalToolURL = "https://quiz-lti.instructure.com/lti/launch?participant_session_id=ps1&quiz_session_id=qs1"
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/courses/1/assignments/10":
			_, _ = w.Write(assignmentJSON)
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/submissions/5"):
			_ = json.NewEncoder(w).Encode(live)
		case strings.HasSuffix(r.URL.Path, "/external_tools/sessionless_launch"):
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, `<script>window.ENV={"ACCOUNT_ID":7,"NEW_QUIZZES":{"signature":"sig","params":{"backend_url":"https://backend.instructure.com"}}};</script>`)
		case r.URL.Path == "/api/v1/jwts":
			io.WriteString(w, `{"token":"workflow-jwt"}`)
		case r.URL.Path == "/api/native/launch":
			io.WriteString(w, `{"access_token":"native-jwt","entry_path":{"resourceId":55}}`)
		case r.URL.Path == "/api/participant_sessions/ps1/grade":
			io.WriteString(w, `{"host":"https://quiz.instructure.com","token":"grading-token","quiz_api_quiz_session_id":"qs1"}`)
		case r.URL.Path == "/api/quiz_sessions/qs1":
			total := "5.0"
			if landed {
				total = fmt.Sprint(17.0 + fudgeValue)
			}
			io.WriteString(w, `{"authoritative_result":{"id":"900","fudge_points":`+fudge+`,"score":`+total+`,"points_possible":20.0}}`)
		case r.URL.Path == "/api/quiz_sessions/qs1/results/900/session_item_results":
			score, status, grader := "0.0", "ungraded", ""
			if landed {
				score, status, grader = "12.0", "graded", `,"grader_feedback":{"content":"<p>12/15<br>Clear claim. Next, add a second example.</p>"}`
			}
			extra := ""
			if u := fixtureUnnamed; u != nil {
				uStatus, uScore := "ungraded", "null"
				if landed && *posts > 0 {
					if row := unnamedPosted(*body); row != nil {
						uStatus, uScore = "graded", fmt.Sprint(row["score"])
					}
				}
				extra += `,{"item_id":"8002","attempt":2,"score":` + uScore + `,"points_possible":` + u.points + `,"position":3,"graded_at":null,"grading_method":"manual_grading","feedback":{"item_feedback":{}},"scored_data":{"grade_status":"` + uStatus + `","value":"` + u.value + `"}}`
			}
			if fixtureEmptyCurrentRow {
				extra = `,{"item_id":"8001","attempt":2,"score":null,"points_possible":15.0,"position":2,"graded_at":null,"grading_method":"manual_grading","feedback":{"item_feedback":{}},"scored_data":{"grade_status":"ungraded","value":""}}`
			}
			io.WriteString(w, `[{"item_id":"`+resultItem+`","attempt":2,"score":`+score+`,"points_possible":15.0,"position":1,"graded_at":null,"grading_method":"manual_grading","feedback":{"item_feedback":{}`+grader+`},"scored_data":{"grade_status":"`+status+`","value":"<p>Current response.</p>"}}`+extra+`]`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/quiz_sessions/qs1/results":
			*posts++
			_ = json.NewDecoder(r.Body).Decode(body)
			landed = true
			if f, ok := (*body)["fudge_points"].(float64); ok {
				fudge, fudgeValue = fmt.Sprint(f), f
			}
			if failFirstPost && *posts == 1 {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			w.WriteHeader(http.StatusCreated)
			io.WriteString(w, fmt.Sprintf(`{"id":"901","score":%v,"points_possible":20.0,"status":"graded"}`, 17.0+fudgeValue))
		case r.Method == http.MethodPut:
			*comments++
			var put map[string]map[string]any
			_ = json.NewDecoder(r.Body).Decode(&put)
			*commentText = fmt.Sprint(put["comment"]["text_comment"])
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s host=%s", r.Method, r.URL.Path, r.Host)
			http.NotFound(w, r)
		}
	})
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	dest, _ := url.Parse(server.URL)
	previous := http.DefaultTransport
	http.DefaultTransport = anyHostTransport{destination: dest, base: server.Client().Transport}
	client, err := canvas.New(server.URL, "FIXTURE-ONLY-TOKEN")
	http.DefaultTransport = previous
	if err != nil {
		t.Fatal(err)
	}
	s = &Service{Root: t.TempDir(), Client: client, Config: domain.CourseConfig{Schema: 1, Instance: server.URL, Aliases: true, Courses: []domain.Course{{Nickname: "TEST", ID: 1, Current: true}}}}
	snapshot, err := Snapshot(assignment, s.Client.Origin())
	if err != nil {
		t.Fatal(err)
	}
	store, err := workspace.OpenStudents(s.Root)
	if err != nil {
		t.Fatal(err)
	}
	student, err := store.Upsert(s.Client.Origin(), 5, "Synthetic Student", "Synthetic Student", "", "")
	if err != nil || store.Save() != nil {
		t.Fatal(err)
	}
	ref := attemptRef(live)
	pulled := domain.MustDecimal("15")
	work := domain.StudentWorkDocument{Schema: 1, Kind: "student-work", StudentRef: student.Ref, Alias: student.Alias, AssignmentID: 10, ObservedScore: &pulled, ObservedGradedAt: pulledGradedAt, ObservedQuizResult: pulledResult, QuizResult: &domain.QuizResult{Version: pulledResult, FudgePoints: &fixturePriorFudge}, Current: domain.AttemptWork{Ref: ref, WrittenResponses: []domain.WrittenResponse{{ItemID: "21", QuizItemID: quizItem, Type: "essay", Text: "Current response."}}}, EnteredGradeKnown: true}
	workPath := "courses/TEST/" + student.Ref + ".md"
	if err = workspace.WriteDocument(filepath.Join(s.Root, filepath.FromSlash(workPath)), work, "work"); err != nil {
		t.Fatal(err)
	}
	packet := domain.PacketDocument{Schema: 1, Kind: "packet", Course: "TEST", Assignment: snapshot, Students: []string{workPath},
		WrittenItems: []domain.WrittenItem{{ItemID: "21", EntryID: "8001", Type: "essay", Points: domain.MustDecimal("15")}}}
	if u := fixtureUnnamed; u != nil {
		packet.WrittenItems = append(packet.WrittenItems, domain.WrittenItem{ItemID: "22", EntryID: "8002", Type: "essay", Points: domain.MustDecimal(u.points)})
	}
	if err = workspace.WriteDocument(filepath.Join(s.Root, "courses", "TEST", "packet.md"), packet, "packet"); err != nil {
		t.Fatal(err)
	}
	results := domain.ResultsDocument{Schema: 1, Kind: "results", Packet: "courses/TEST/packet.md", Assignment: snapshot,
		Interpretation: domain.Interpretation{Mapping: "repeated", Rationale: "Use the rubric for the essay.", Components: []domain.Component{{Key: "essay", Label: "Q1 Essay", Weight: domain.MustDecimal("1"), ItemID: "21"}}},
		Students: []domain.StudentResult{{StudentRef: student.Ref, Operation: "comment-only", CommentOnly: &domain.CommentOnlyOperation{Attempt: ref, ItemScores: true, FudgePoints: fixtureFudge,
			Components: []domain.ComponentScore{{Key: "essay", Evidence: "present", Criteria: []domain.CriterionScore{{CriterionID: "c1", Points: domain.MustDecimal("80")}}, Feedback: "Clear claim. Next, add a second example."}}, Feedback: closing}}}}
	resultsPath = filepath.Join(s.Root, "courses", "TEST", "results.md")
	if err = workspace.WriteDocument(resultsPath, results, "results"); err != nil {
		t.Fatal(err)
	}
	return s, resultsPath, posts, comments, body, commentText
}

func TestItemScoresPostBeforeTheCommentAndNeverRepeat(t *testing.T) {
	s, path, posts, comments, body, commentText := itemScoreFixture(t, "15", false, "Strong evidence overall.")
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 1 || *comments != 1 || report.Students[0].Status != "completed" {
		t.Fatalf("posts=%d comments=%d report=%#v", *posts, *comments, report.Students)
	}
	row := (*body)["results"].([]any)[0].(map[string]any)
	if row["itemId"] != "8001" || row["score"] != float64(12) || row["scoredData"].(map[string]any)["gradeStatus"] != "graded" || (*body)["fudge_points"] != nil {
		t.Fatalf("item score body: %#v", *body)
	}
	if grader := row["feedback"].(map[string]any)["graderFeedback"]; fmt.Sprint(grader) != "map[content:<p>12/15<br>Clear claim. Next, add a second example.</p>]" {
		t.Fatalf("item comment: %v", grader)
	}
	if *commentText != "Score: 17/20 (attempt 2)\n\nStrong evidence overall." {
		t.Fatalf("the whole-assignment comment should state Canvas's total and attempt, then the closing remarks; got %q", *commentText)
	}
	if _, err = s.Post(context.Background(), path); err != nil || *posts != 1 || *comments != 1 {
		t.Fatalf("rerun wrote again: posts=%d comments=%d err=%v", *posts, *comments, err)
	}
}

func TestItemScoresHoldWhenCanvasWasGradedSinceThePull(t *testing.T) {
	s, path, posts, comments, _, _ := itemScoreFixture(t, "14", false, "Strong evidence overall.")
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 0 || *comments != 0 || report.Students[0].Status != "held" || !strings.Contains(report.Students[0].Message, "graded in Canvas since the pull") {
		t.Fatalf("expected a hold with no writes: posts=%d comments=%d report=%#v", *posts, *comments, report.Students)
	}
}

func TestUncertainItemScoreWriteReconcilesInsteadOfRepeating(t *testing.T) {
	s, path, posts, comments, _, _ := itemScoreFixture(t, "15", true, "Strong evidence overall.")
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 1 || *comments != 0 || report.Students[0].Status != "uncertain" {
		t.Fatalf("a failed write must leave the comment unsent: posts=%d comments=%d report=%#v", *posts, *comments, report.Students)
	}
	report, err = s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 1 || *comments != 1 || report.Students[0].Status != "completed" || report.Students[0].Outcomes.Grade.Status != "preserved" {
		t.Fatalf("rerun should find the landed scores and post only the comment: posts=%d comments=%d report=%#v", *posts, *comments, report.Students)
	}
}

func TestItemScoresWholeCommentStatesTheQuizTotal(t *testing.T) {
	s, path, posts, comments, _, commentText := itemScoreFixture(t, "15", false, "")
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 1 || *comments != 1 || report.Students[0].Status != "completed" || *commentText != "Score: 17/20 (attempt 2)" {
		t.Fatalf("posts=%d comments=%d text=%q report=%#v", *posts, *comments, *commentText, report.Students)
	}
}

// A SpeedGrader save that changed only an item comment leaves the score
// alone but moves graded_at; the Engine must not overwrite it.
func TestItemScoresHoldWhenOnlyGradedAtMoved(t *testing.T) {
	s, path, posts, comments, _, _ := itemScoreFixture(t, "15", false, "Strong evidence overall.", "2026-10-29T16:00:00Z")
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 0 || *comments != 0 || report.Students[0].Status != "held" {
		t.Fatalf("expected a hold with no writes: posts=%d comments=%d report=%#v", *posts, *comments, report.Students)
	}
}

// An item-comment-only SpeedGrader save changes neither the Canvas score nor
// graded_at (observed 2026-10-29), only the quiz result version.
func TestItemScoresHoldWhenTheQuizResultChangedSinceThePull(t *testing.T) {
	s, path, posts, comments, _, _ := itemScoreFixture(t, "result-changed", false, "Strong evidence overall.")
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 0 || *comments != 0 || report.Students[0].Status != "held" {
		t.Fatalf("expected a hold with no writes: posts=%d comments=%d report=%#v", *posts, *comments, report.Students)
	}
}

var fixtureFudge, fixturePriorFudge string
var fixtureEarlierItem, fixtureEmptyCurrentRow bool

func TestPostAbsoluteFudgeAndReview(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  any
	}{{"3", float64(3)}, {"0", nil}, {"", float64(17.5)}} {
		t.Run("fudge="+tc.value, func(t *testing.T) {
			fixtureFudge, fixturePriorFudge = tc.value, "17.5"
			s, path, posts, _, body, _ := itemScoreFixture(t, "15", false, "Reviewed.")
			if tc.value == "" {
				model, err := BuildReview(s.Root, path)
				if err != nil || !strings.Contains(fmt.Sprint(model.Cards), "keeps fudge 17.5") {
					t.Fatalf("review: %v %+v", err, model.Cards)
				}
			}
			report, err := s.Post(context.Background(), path)
			if err != nil || *posts != 1 || (*body)["fudge_points"] != tc.want {
				t.Fatalf("save %v %v %+v", err, *body, report)
			}
			if _, err = s.Post(context.Background(), path); err != nil || *posts != 1 {
				t.Fatalf("repeat save: %v %d", err, *posts)
			}
		})
	}
}
func TestItemScoresWriteToTheItemAnEditedQuestionLeftInTheAttempt(t *testing.T) {
	fixtureEarlierItem = true
	s, path, posts, _, body, _ := itemScoreFixture(t, "15", false, "Strong evidence overall.")
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 1 || report.Students[0].Status != "completed" {
		t.Fatalf("posts=%d report=%#v", *posts, report.Students)
	}
	row := (*body)["results"].([]any)[0].(map[string]any)
	if row["itemId"] != "7001" || row["score"] != float64(12) || row["scoredData"].(map[string]any)["gradeStatus"] != "graded" {
		t.Fatalf("score should land on the attempt's earlier item: %#v", *body)
	}
}

func TestItemScoresGradeTheEarlierItemAndZeroTheEmptyCurrentRow(t *testing.T) {
	fixtureEarlierItem, fixtureEmptyCurrentRow = true, true
	s, path, posts, _, body, _ := itemScoreFixture(t, "15", false, "Strong evidence overall.")
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 1 || report.Students[0].Status != "completed" {
		t.Fatalf("posts=%d report=%#v", *posts, report.Students)
	}
	rows := (*body)["results"].([]any)
	answered, empty := rows[0].(map[string]any), rows[1].(map[string]any)
	if answered["itemId"] != "7001" || answered["score"] != float64(12) || answered["scoredData"].(map[string]any)["gradeStatus"] != "graded" {
		t.Fatalf("points should land on the answered earlier item: %#v", answered)
	}
	if empty["itemId"] != "8001" || empty["score"] != float64(0) || empty["scoredData"].(map[string]any)["gradeStatus"] != "graded" {
		t.Fatalf("the empty current row should be graded 0: %#v", empty)
	}
	if _, ok := empty["feedback"].(map[string]any)["graderFeedback"]; ok {
		t.Fatalf("an omitted comment must not become an explicit clear: %#v", empty)
	}
}

// fixtureUnnamed adds written item 8002 (quiz item 22) that no part names,
// with its points and the student's response value ("" for unanswered).
var fixtureUnnamed *struct{ points, value string }

func unnamedPosted(body map[string]any) map[string]any {
	rows, _ := body["results"].([]any)
	for _, r := range rows {
		if row, _ := r.(map[string]any); row["itemId"] == "8002" {
			if graded, _ := row["scoredData"].(map[string]any); graded["gradeStatus"] == "graded" {
				return row
			}
		}
	}
	return nil
}

func TestItemScoresClearAnUnnamedZeroPointWrittenItemInTheSameSave(t *testing.T) {
	fixtureUnnamed = &struct{ points, value string }{"0.0", "<p>I chose the second option.</p>"}
	s, path, posts, comments, body, _ := itemScoreFixture(t, "15", false, "Strong evidence overall.")
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 1 || *comments != 1 || report.Students[0].Status != "completed" {
		t.Fatalf("posts=%d comments=%d report=%#v", *posts, *comments, report.Students)
	}
	row := unnamedPosted(*body)
	if row == nil || row["score"] != float64(0) {
		t.Fatalf("the unnamed 0-point essay should be graded 0 in the same save: %#v", *body)
	}
	if strings.Contains(report.Students[0].Message, "pending review") {
		t.Fatalf("nothing should remain pending: %q", report.Students[0].Message)
	}
	if _, err = s.Post(context.Background(), path); err != nil || *posts != 1 {
		t.Fatalf("rerun wrote again: posts=%d err=%v", *posts, err)
	}
}

func TestItemScoresHoldWhenAnAnsweredUnnamedWrittenItemIsWorthPoints(t *testing.T) {
	fixtureUnnamed = &struct{ points, value string }{"5.0", "<p>My extra answer.</p>"}
	s, path, posts, comments, _, _ := itemScoreFixture(t, "15", false, "Strong evidence overall.")
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 0 || *comments != 0 || report.Students[0].Status != "held" || !strings.Contains(report.Students[0].Message, "written item 8002 (5 points) has an answer but no part scores it") {
		t.Fatalf("expected a hold with no writes: posts=%d comments=%d report=%#v", *posts, *comments, report.Students)
	}
}

func TestItemScoresReportAnUnansweredUnnamedItemStillPendingReview(t *testing.T) {
	fixtureUnnamed = &struct{ points, value string }{"5.0", ""}
	s, path, posts, _, body, _ := itemScoreFixture(t, "15", false, "Strong evidence overall.")
	report, err := s.Post(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if *posts != 1 || report.Students[0].Status != "completed" || unnamedPosted(*body) != nil {
		t.Fatalf("posts=%d report=%#v body=%#v", *posts, report.Students, *body)
	}
	if !strings.Contains(report.Students[0].Message, "still pending review in Canvas: item 8002") {
		t.Fatalf("the report should name the item left pending: %q", report.Students[0].Message)
	}
}

func TestQuizResultFacts(t *testing.T) {
	g := &canvas.NewQuizGrading{ResultID: "7", Score: "17.5", PointsPossible: "20", FudgePoints: json.RawMessage("3"), Items: []map[string]any{{"item_id": "abc", "score": "4", "points_possible": "5", "attempt": 2}}}
	result, why := quizResultFacts(g, 2)
	if why != "" || result.EarnedTotal != "14.5" || len(result.Items) != 1 || *result.Items[0].Points != "4" || *result.FudgePoints != "3" {
		t.Fatalf("%+v %s", result, why)
	}
	if result, why = quizResultFacts(nil, 2); result.Version != "" || why == "" {
		t.Fatalf("unknown %+v %s", result, why)
	}
}
