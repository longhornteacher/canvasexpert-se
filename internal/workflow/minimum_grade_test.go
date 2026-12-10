package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

func percent(v string) *domain.Decimal {
	d := domain.MustDecimal(v)
	return &d
}

// markBlankWork sets the agent's blank-work judgment on the fixture row.
func markBlankWork(t *testing.T, path string) {
	t.Helper()
	var doc domain.ResultsDocument
	body, e := workspace.ReadDocument(path, &doc)
	if e != nil {
		t.Fatal(e)
	}
	doc.Students[0].Grade.BlankWork = true
	if e = workspace.WriteDocument(path, doc, body); e != nil {
		t.Fatal(e)
	}
}

func TestBlankWorkEntersCourseMinimumAndKeepsEarnedScore(t *testing.T) {
	for _, tc := range []struct {
		name    string
		minimum *domain.Decimal
		entered string
		note    bool
	}{
		{"below the minimum", percent("75"), "15", true},
		{"earned above the minimum", percent("50"), "12", false},
		{"no minimum set", nil, "12", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			live := fixtureSubmission(5)
			live.EnteredScore, live.Score = nil, nil
			s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if strings.Contains(r.URL.Path, "submissions/5") {
					if r.Method == "PUT" {
						var req struct {
							Submission map[string]string `json:"submission"`
							Comment    struct {
								Text    string `json:"text_comment"`
								Attempt int    `json:"attempt"`
							} `json:"comment"`
						}
						_ = json.NewDecoder(r.Body).Decode(&req)
						if v, ok := req.Submission["posted_grade"]; ok {
							n := json.Number(v)
							live.EnteredScore, live.Score = &n, &n
						}
						if req.Comment.Text != "" {
							a := req.Comment.Attempt
							live.Comments = append(live.Comments, SubmissionComment{ID: 70, Comment: req.Comment.Text, Attempt: &a})
						}
					}
					_ = json.NewEncoder(w).Encode(live)
					return
				}
				_ = json.NewEncoder(w).Encode(noRubricAssignment())
			})
			// A floor for honest attempts never applies to a blank_work row.
			s.Config.Courses[0].EffortFloor = percent("90")
			s.Config.Courses[0].MinimumGrade = tc.minimum
			path := writeNoRubricResults(t, s, overallBasis())
			markBlankWork(t, path)
			report, e := s.Post(context.Background(), path)
			if e != nil {
				t.Fatal(e)
			}
			if report.Students[0].Status != "completed" {
				t.Fatalf("expected completed row, got %#v", report.Students[0])
			}
			if live.EnteredScore == nil || live.EnteredScore.String() != tc.entered {
				t.Fatalf("entered grade %v, want %s", live.EnteredScore, tc.entered)
			}
			comment := live.Comments[0].Comment
			if !strings.HasPrefix(comment, "Overall: 12/20\n") {
				t.Fatalf("comment must keep the earned score: %q", comment)
			}
			if got := strings.Contains(comment, "Entered as 15/20 (class minimum)\n"); got != tc.note {
				t.Fatalf("entered line present=%v, want %v: %q", got, tc.note, comment)
			}
		})
	}
}

func TestResultsRejectBothEffortMarks(t *testing.T) {
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {})
	path := writeNoRubricResults(t, s, overallBasis())
	var doc domain.ResultsDocument
	if _, e := workspace.ReadDocument(path, &doc); e != nil {
		t.Fatal(e)
	}
	doc.Students[0].Grade.HonestEffort, doc.Students[0].Grade.BlankWork = true, true
	if _, e := domain.ValidateResults(&doc); e == nil || !strings.Contains(e.Error(), "exclude each other") {
		t.Fatalf("both marks accepted: %v", e)
	}
}

// unsubmitted is a student with nothing turned in, due in the past.
func unsubmitted(user int64) Submission {
	var s Submission
	_ = json.Unmarshal([]byte(`{"id":40,"assignment_id":10,"attempt":null,"submitted_at":null,"score":null,"entered_score":null,"workflow_state":"unsubmitted","cached_due_date":"2026-10-01T12:00:00Z","missing":true,"user":{"id":5,"name":"Jordan Sample","short_name":"Jordan"}}`), &s)
	s.UserID, s.User.ID = user, user
	s.CachedDueDatePresent = true
	return s
}

// writeNotTurnedInResults builds a packet listing student 5 as not turned in
// and a results row entering the course minimum for them.
func writeNotTurnedInResults(t *testing.T, s *Service, feedback string) string {
	t.Helper()
	snapshot, e := Snapshot(noRubricAssignment(), s.Client.Origin())
	if e != nil {
		t.Fatal(e)
	}
	store, e := workspace.OpenStudents(s.Root)
	if e != nil {
		t.Fatal(e)
	}
	st, e := store.Upsert(s.Client.Origin(), 5, "Jordan Sample", "Jordan", "", "")
	if e != nil {
		t.Fatal(e)
	}
	if e = store.Save(); e != nil {
		t.Fatal(e)
	}
	packet := domain.PacketDocument{Schema: 1, Kind: "packet", Course: "TEST", Assignment: snapshot, NotTurnedIn: []domain.NotTurnedInStudent{{StudentRef: st.Ref, Alias: st.Alias, DueAt: "2026-10-01T12:00:00Z"}}}
	if e = workspace.WriteDocument(filepath.Join(s.Root, "courses", "TEST", "packet.md"), packet, "packet"); e != nil {
		t.Fatal(e)
	}
	results := domain.ResultsDocument{Schema: 1, Kind: "results", Packet: "courses/TEST/packet.md", Assignment: snapshot,
		Students: []domain.StudentResult{{StudentRef: st.Ref, Operation: "not-turned-in", NotTurnedIn: &domain.NotTurnedInOperation{Feedback: feedback}}}}
	path := filepath.Join(s.Root, "courses", "TEST", "results.md")
	if e = workspace.WriteDocument(path, results, "results"); e != nil {
		t.Fatal(e)
	}
	return path
}

func TestNotTurnedInEntersMinimumOnlyWhenCanvasStillShowsNothing(t *testing.T) {
	for _, tc := range []struct {
		name     string
		live     func(*Submission)
		missing  bool // Canvas's own missing-submission policy is on
		minimum  *domain.Decimal
		entered  string // "" means nothing written
		status   string
		feedback string
	}{
		{name: "enters the minimum with the comment", minimum: percent("20"), entered: "4", status: "completed", feedback: "{{student_name}}, nothing was turned in."},
		{name: "points only without feedback", minimum: percent("20"), entered: "4", status: "completed"},
		{name: "a grade entered since is left alone", minimum: percent("20"), live: func(s *Submission) { n := json.Number("9"); s.EnteredScore, s.Score = &n, &n }, status: "held"},
		{name: "a submission since is left alone", minimum: percent("20"), live: func(s *Submission) { at := "2026-10-02T12:00:00Z"; s.SubmittedAt, s.Attempt = &at, 1 }, status: "held"},
		{name: "Canvas's own missing policy is on", minimum: percent("20"), missing: true, status: "held"},
		{name: "no minimum set", status: "held"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			live := unsubmitted(5)
			if tc.live != nil {
				tc.live(&live)
			}
			var posted map[string]any
			s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case strings.HasSuffix(r.URL.Path, "/late_policy"):
					_ = json.NewEncoder(w).Encode(map[string]any{"late_policy": map[string]any{"missing_submission_deduction_enabled": tc.missing, "missing_submission_deduction": 80}})
				case strings.Contains(r.URL.Path, "submissions/5"):
					if r.Method == "PUT" {
						_ = json.NewDecoder(r.Body).Decode(&posted)
					}
					_ = json.NewEncoder(w).Encode(live)
				default:
					_ = json.NewEncoder(w).Encode(noRubricAssignment())
				}
			})
			s.Config.Courses[0].MinimumGrade = tc.minimum
			path := writeNotTurnedInResults(t, s, tc.feedback)
			report, e := s.Post(context.Background(), path)
			if e != nil {
				t.Fatal(e)
			}
			if report.Students[0].Status != tc.status {
				t.Fatalf("status %q, want %q: %#v", report.Students[0].Status, tc.status, report.Students[0])
			}
			if tc.entered == "" {
				if posted != nil {
					t.Fatalf("wrote to Canvas: %#v", posted)
				}
				return
			}
			sub, _ := posted["submission"].(map[string]any)
			if sub["posted_grade"] != tc.entered {
				t.Fatalf("posted %#v, want grade %s", posted, tc.entered)
			}
			comment, hasComment := posted["comment"].(map[string]any)
			if (tc.feedback != "") != hasComment {
				t.Fatalf("comment present=%v for feedback %q", hasComment, tc.feedback)
			}
			if hasComment && comment["text_comment"] != "Jordan, nothing was turned in." {
				t.Fatalf("comment %#v", comment)
			}
			if _, ok := comment["attempt"]; ok {
				t.Fatalf("a comment on work never turned in names no attempt: %#v", comment)
			}
		})
	}
}

func TestPullRecordsNotTurnedInOnlyWithAMinimum(t *testing.T) {
	for _, tc := range []struct {
		name    string
		minimum *domain.Decimal
		missing bool
		live    func(*Submission)
		want    int
	}{
		{name: "minimum set", minimum: percent("20"), want: 1},
		{name: "no minimum", want: 0},
		{name: "Canvas's missing policy on", minimum: percent("20"), missing: true, want: 0},
		{name: "not due yet", minimum: percent("20"), live: func(s *Submission) {
			d := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
			s.CachedDueDate = &d
		}, want: 0},
		{name: "already graded", minimum: percent("20"), live: func(s *Submission) { n := json.Number("0"); s.EnteredScore, s.Score = &n, &n }, want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			done := fixtureSubmission(6)
			nothing := unsubmitted(5)
			if tc.live != nil {
				tc.live(&nothing)
			}
			s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case strings.HasSuffix(r.URL.Path, "/late_policy"):
					_ = json.NewEncoder(w).Encode(map[string]any{"late_policy": map[string]any{"missing_submission_deduction_enabled": tc.missing}})
				case strings.HasSuffix(r.URL.Path, "/enrollments"):
					_ = json.NewEncoder(w).Encode([]Enrollment{{UserID: 5, Type: "StudentEnrollment", State: "active", User: CanvasUser{ID: 5, Name: "Jordan Sample"}}, {UserID: 6, Type: "StudentEnrollment", State: "active", User: CanvasUser{ID: 6, Name: "Sam Sample"}}})
				case strings.HasSuffix(r.URL.Path, "/submissions"):
					_ = json.NewEncoder(w).Encode([]Submission{done, nothing})
				default:
					_ = json.NewEncoder(w).Encode(fixtureAssignment())
				}
			})
			s.Config.Courses[0].MinimumGrade = tc.minimum
			report, e := s.PullWork(context.Background(), "TEST", "10")
			if e != nil || len(report.Packets) != 1 {
				t.Fatalf("pull: %#v %v", report, e)
			}
			var packet domain.PacketDocument
			if _, e = workspace.ReadDocument(report.Packets[0], &packet); e != nil {
				t.Fatal(e)
			}
			if len(packet.NotTurnedIn) != tc.want || report.Assignments[0].NotTurnedIn != tc.want || len(packet.Students) != 1 {
				t.Fatalf("not turned in %d (summary %d), want %d; students %d", len(packet.NotTurnedIn), report.Assignments[0].NotTurnedIn, tc.want, len(packet.Students))
			}
			if tc.want == 1 && (packet.NotTurnedIn[0].DueAt != "2026-10-01T12:00:00Z" || packet.NotTurnedIn[0].Alias == "" || packet.NotTurnedIn[0].Alias == "Jordan Sample") {
				t.Fatalf("recorded row %#v", packet.NotTurnedIn[0])
			}
		})
	}
}

func TestReportsStillSayNotTurnedInForTheMinimumGrade(t *testing.T) {
	a := noRubricAssignment()
	sub := unsubmitted(5)
	n := json.Number("4")
	sub.EnteredScore, sub.Score, sub.Missing = &n, &n, false
	item := ParentReportItem{AssignmentID: a.ID, Title: a.Name}
	if got := workDueRow(item, sub, a, false, percent("20")).Submission; got != "not_turned_in" {
		t.Fatalf("minimum grade on nothing turned in reads %q", got)
	}
	if got := workDueRow(item, sub, a, false, nil).Submission; got != "unknown" {
		t.Fatalf("without a minimum the grade reads %q, want unknown as before", got)
	}
	other := json.Number("9")
	sub.EnteredScore, sub.Score = &other, &other
	if got := workDueRow(item, sub, a, false, percent("20")).Submission; got != "unknown" {
		t.Fatalf("a different grade reads %q, want unknown", got)
	}
}

func TestQuizBlankWorkRaisesToTheMinimumGrade(t *testing.T) {
	g := &canvas.NewQuizGrading{Score: "5", PointsPossible: "100", FudgePoints: json.RawMessage("null"), Items: []map[string]any{{"item_id": "8856743", "score": json.Number("0")}}}
	s := &Service{Config: domain.CourseConfig{Courses: []domain.Course{{ID: 1, EffortFloor: percent("50"), MinimumGrade: percent("20")}}}}
	want := map[string]string{"8856743": "0"}
	plan, why := s.planQuizFloor(1, domain.MustDecimal("100"), g, want, domain.MustDecimal("0"), true)
	if why != "" || plan.minimum.String() != "20" || plan.raise.String() != "15" || !strings.Contains(plan.note(), "minimum grade:") {
		t.Fatalf("blank work should rise to 20, not the floor: %#v %q %s", plan, why, plan.note())
	}
	s.Config.Courses[0].MinimumGrade = nil
	if _, why = s.planQuizFloor(1, domain.MustDecimal("100"), g, want, domain.MustDecimal("0"), true); !strings.Contains(why, "minimum grade") {
		t.Fatalf("blank_work without a minimum must hold: %q", why)
	}
}

func TestQuizRescoreReadsAnEarlierClassMinimumRaise(t *testing.T) {
	a := 1
	live := Submission{UserID: 5, Comments: []SubmissionComment{{ID: 7, AuthorID: 99, Attempt: &a, Comment: "Score: 20/100 (attempt 1)\n" + blankCommentPrefix + "+15"}}}
	if got := priorFloorRaise(live, domain.AttemptRef{Attempt: 1}); got.String() != "15" {
		t.Fatalf("earlier class-minimum raise read as %s", got.String())
	}
}
