package workflow

import (
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func setEnteredGrade(t *testing.T, path, grade string) {
	t.Helper()
	var doc domain.ResultsDocument
	body, e := workspace.ReadDocument(path, &doc)
	if e != nil {
		t.Fatal(e)
	}
	doc.Students[0].Grade.EnteredGrade = grade
	if e = workspace.WriteDocument(path, doc, body); e != nil {
		t.Fatal(e)
	}
}

func TestEnteredGradeKeepsEarnedScore(t *testing.T) {
	for _, entered := range []string{"15", "75%", "complete", "incomplete", "B+"} {
		t.Run(entered, func(t *testing.T) {
			var posted string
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
							posted = v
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
			path := writeNoRubricResults(t, s, overallBasis())
			setEnteredGrade(t, path, entered)
			report, e := s.Post(context.Background(), path)
			if e != nil {
				t.Fatal(e)
			}
			if report.Students[0].Status != "completed" {
				t.Fatalf("expected completed row, got %#v", report.Students[0])
			}
			if posted != entered {
				t.Fatalf("posted %q want %q", posted, entered)
			}
			comment := live.Comments[0].Comment
			if !strings.HasPrefix(comment, "Overall: 12/20\n") {
				t.Fatalf("comment must keep the earned score: %q", comment)
			}
			var saved domain.ResultsDocument
			if _, e = workspace.ReadDocument(path, &saved); e != nil {
				t.Fatal(e)
			}
			if saved.Students[0].Grade.Assessment.String() != "12" {
				t.Fatalf("assessment changed to %s", saved.Students[0].Grade.Assessment.String())
			}
		})
	}
}

func TestPostRecoversLostResponseAgainstEnteredGrade(t *testing.T) {
	live := fixtureSubmission(5)
	live.EnteredScore, live.Score = nil, nil
	gradeWrites := 0
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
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
					gradeWrites++
					n := json.Number(v)
					live.EnteredScore, live.Score = &n, &n
					w.WriteHeader(500)
					return
				}
				if req.Comment.Text != "" {
					a := req.Comment.Attempt
					live.Comments = append(live.Comments, SubmissionComment{ID: 90, Comment: req.Comment.Text, Attempt: &a})
				}
			}
			_ = json.NewEncoder(w).Encode(live)
			return
		}
		_ = json.NewEncoder(w).Encode(noRubricAssignment())
	})
	f := domain.MustDecimal("75")
	s.Config.Courses[0].EffortFloor = &f
	path := writeNoRubricResults(t, s, overallBasis())
	setEnteredGrade(t, path, "15")
	if _, e := s.Post(context.Background(), path); e != nil {
		t.Fatal(e)
	}
	second, e := s.Post(context.Background(), path)
	if e != nil {
		t.Fatal(e)
	}
	if gradeWrites != 1 || second.Students[0].Status != "completed" || second.Students[0].Outcomes.Grade.Status != "preserved" {
		t.Fatalf("entered grade was not recovered without replay: writes=%d %#v", gradeWrites, second.Students[0])
	}
}
