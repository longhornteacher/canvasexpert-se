package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

func TestEditAttachedRubricComments(t *testing.T) {
	for _, tc := range []struct {
		name   string
		shared bool
		apply  bool
		status string
	}{
		{"single-use", false, true, "succeeded"},
		{"shared", true, false, "held"},
		{"ignored-by-canvas", false, false, "uncertain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			live := fixtureAssignment()
			writes := 0
			s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/assignments/10":
					_ = json.NewEncoder(w).Encode(live)
				case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/rubrics/20" && r.URL.Query().Get("include[]") == "assessments":
					_, _ = w.Write([]byte(`{"id":20,"assessments":[]}`))
				case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/rubrics/20":
					associations := []RubricAssociation{{ID: 30, AssociationType: "Assignment", AssociationID: 10}}
					if tc.shared {
						associations = append(associations, RubricAssociation{ID: 31, AssociationType: "Assignment", AssociationID: 11})
					}
					_ = json.NewEncoder(w).Encode(map[string]any{
						"id": 20, "title": live.RubricSettings.Title, "context_id": 1, "context_type": "Course",
						"read_only": tc.shared, "free_form_criterion_comments": live.RubricSettings.FreeForm,
						"data": live.Rubric, "associations": associations,
					})
				case r.Method == "PUT" && r.URL.Path == "/api/v1/courses/1/rubrics/20":
					writes++
					var request struct {
						Association json.RawMessage `json:"rubric_association"`
						Rubric      struct {
							FreeForm string `json:"free_form_criterion_comments"`
							Criteria map[string]struct {
								ID      string            `json:"id"`
								Ratings map[string]Rating `json:"ratings"`
							} `json:"criteria"`
						} `json:"rubric"`
					}
					err := json.NewDecoder(r.Body).Decode(&request)
					row := request.Rubric.Criteria["0"]
					if err != nil || request.Rubric.FreeForm != "1" || len(request.Association) != 0 ||
						row.ID != "c1" || row.Ratings["0"].ID != "r100" || row.Ratings["1"].ID != "r0" {
						t.Errorf("rubric edit lost its setting, criteria, ratings or association scope: %+v %v", request, err)
					}
					live.RubricSettings.FreeForm = tc.apply
					_, _ = w.Write([]byte(`{"rubric":{"id":20}}`))
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
				}
			})
			path, err := s.PullItem(context.Background(), "TEST", "10")
			if err != nil {
				t.Fatal(err)
			}
			var edit domain.AssignmentDocument
			body, err := workspace.ReadDocument(path, &edit)
			if err != nil {
				t.Fatal(err)
			}
			edit.Rubric.FreeFormCriterionComments = true
			if err = workspace.WriteDocument(path, edit, body); err != nil {
				t.Fatal(err)
			}
			report, err := s.Push(context.Background(), path)
			if err != nil || report.Status != tc.status || (writes == 0) != tc.shared || live.Published {
				t.Fatalf("rubric edit: %+v writes=%d err=%v", report, writes, err)
			}
			if tc.apply {
				if _, err = s.Push(context.Background(), path); err != nil || writes != 1 {
					t.Fatalf("completed edit replay wrote again: %d %v", writes, err)
				}
			}
		})
	}
}

// rubricEditFixture serves one assignment whose rubric 20 (association 30) is
// course-owned; a PUT replaces its criteria with what was sent and assigns
// IDs to new criteria and ratings. shared adds a second association and
// assessed reports one rubric assessment.
func rubricEditFixture(t *testing.T, live *Assignment, shared, assessed bool, puts *int, sent *map[string]any) *Service {
	t.Helper()
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/assignments/10":
			_ = json.NewEncoder(w).Encode(live)
		case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/rubrics/20" && r.URL.Query().Get("include[]") == "assessments":
			list := "[]"
			if assessed {
				list = `[{"id":900,"score":80}]`
			}
			_, _ = w.Write([]byte(`{"id":20,"assessments":` + list + `}`))
		case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/rubrics/20":
			associations := []RubricAssociation{{ID: 30, AssociationType: "Assignment", AssociationID: 10}}
			if shared {
				associations = append(associations, RubricAssociation{ID: 31, AssociationType: "Assignment", AssociationID: 11})
			}
			data, _ := json.Marshal(live.Rubric)
			var raw []map[string]any
			_ = json.Unmarshal(data, &raw)
			raw[0]["learning_outcome_id"] = 77
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": 20, "title": live.RubricSettings.Title, "context_id": 1, "context_type": "Course",
				"read_only": false, "free_form_criterion_comments": live.RubricSettings.FreeForm,
				"data": raw, "associations": associations,
			})
		case r.Method == "PUT" && r.URL.Path == "/api/v1/courses/1/rubrics/20":
			*puts++
			var request struct {
				Rubric struct {
					Title    string                    `json:"title"`
					Criteria map[string]map[string]any `json:"criteria"`
				} `json:"rubric"`
			}
			_ = json.NewDecoder(r.Body).Decode(&request)
			*sent = map[string]any{"title": request.Rubric.Title, "criteria": request.Rubric.Criteria}
			criteria := make([]Criterion, len(request.Rubric.Criteria))
			for k, row := range request.Rubric.Criteria {
				i, _ := strconv.Atoi(k)
				c := Criterion{Description: fmt.Sprint(row["description"]), Points: json.Number(fmt.Sprint(row["points"]))}
				if id, ok := row["id"].(string); ok {
					c.ID = id
				} else {
					c.ID = "new" + k
				}
				if ld, ok := row["long_description"].(string); ok {
					c.LongDescription = ld
				}
				ratings, _ := row["ratings"].(map[string]any)
				c.Ratings = make([]Rating, len(ratings))
				for rk, rv := range ratings {
					j, _ := strconv.Atoi(rk)
					rm := rv.(map[string]any)
					rating := Rating{Description: fmt.Sprint(rm["description"]), Points: json.Number(fmt.Sprint(rm["points"]))}
					if id, ok := rm["id"].(string); ok {
						rating.ID = id
					} else {
						rating.ID = c.ID + "-r" + rk
					}
					if ld, ok := rm["long_description"].(string); ok {
						rating.LongDescription = ld
					}
					c.Ratings[j] = rating
				}
				criteria[i] = c
			}
			live.Rubric = criteria
			live.RubricSettings.Title = request.Rubric.Title
			_, _ = w.Write([]byte(`{"rubric":{"id":20}}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	return s
}

// pullForRubricEdit pulls assignment 10 and applies change to its rubric.
func pullForRubricEdit(t *testing.T, s *Service, change func(*domain.Rubric)) string {
	t.Helper()
	path, err := s.PullItem(context.Background(), "TEST", "10")
	if err != nil {
		t.Fatal(err)
	}
	var edit domain.AssignmentDocument
	body, err := workspace.ReadDocument(path, &edit)
	if err != nil {
		t.Fatal(err)
	}
	change(edit.Rubric)
	if err = workspace.WriteDocument(path, edit, body); err != nil {
		t.Fatal(err)
	}
	return path
}

func addQ11Criterion(r *domain.Rubric) {
	r.Criteria[0].Ratings[0].Description = "Complete and precise"
	r.Criteria = append(r.Criteria, domain.Criterion{ID: "q11", Description: "Q11 Replacement choice", Points: domain.MustDecimal("4"),
		Ratings: []domain.Rating{{ID: "q11-4", Points: domain.MustDecimal("4"), Description: "Justified"}, {ID: "q11-0", Points: domain.MustDecimal("0"), Description: "Missing"}}})
}

func TestEditAttachedRubricAddsACriterionAndKeepsCanvasIDs(t *testing.T) {
	live := fixtureAssignment()
	live.Published, live.NewQuiz, live.SubmissionTypes = true, true, []string{"external_tool"}
	puts, sent := 0, map[string]any{}
	s := rubricEditFixture(t, &live, false, false, &puts, &sent)
	path := pullForRubricEdit(t, s, addQ11Criterion)
	report, err := s.Push(context.Background(), path)
	if err != nil || report.Status != "succeeded" || puts != 1 {
		t.Fatalf("rubric edit on a published New Quiz: %+v puts=%d err=%v", report, puts, err)
	}
	criteria := sent["criteria"].(map[string]map[string]any)
	first, added := criteria["0"], criteria["1"]
	ratings := first["ratings"].(map[string]any)
	if first["id"] != "c1" || first["learning_outcome_id"] != float64(77) || ratings["0"].(map[string]any)["id"] != "r100" || ratings["0"].(map[string]any)["description"] != "Complete and precise" {
		t.Fatalf("existing criterion lost its IDs, outcome link or reworded rating: %#v", first)
	}
	if _, has := added["id"]; has || added["description"] != "Q11 Replacement choice" {
		t.Fatalf("new criterion should carry no Canvas ID: %#v", added)
	}
	if len(live.Rubric) != 2 || live.Points != "20" {
		t.Fatalf("live rubric or points: %#v points=%s", live.Rubric, live.Points)
	}
	if again, err := s.Push(context.Background(), path); err != nil || puts != 1 || again.Status != "completed" {
		t.Fatalf("completed edit replay: %+v puts=%d err=%v", again, puts, err)
	}
}

func TestEditAttachedRubricHoldsWhenSharedOrAssessed(t *testing.T) {
	for _, tc := range []struct {
		name             string
		shared, assessed bool
		want             string
	}{
		{"shared", true, false, "shared with other work"},
		{"assessed", false, true, "1 rubric assessment"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			live := fixtureAssignment()
			puts, sent := 0, map[string]any{}
			s := rubricEditFixture(t, &live, tc.shared, tc.assessed, &puts, &sent)
			path := pullForRubricEdit(t, s, addQ11Criterion)
			report, err := s.Push(context.Background(), path)
			if err != nil || report.Status != "held" || puts != 0 || !strings.Contains(report.Message, tc.want) {
				t.Fatalf("expected a hold with no write: %+v puts=%d err=%v", report, puts, err)
			}
		})
	}
}

func TestEditAttachedRubricHoldsWhenCanvasChangedSinceThePull(t *testing.T) {
	live := fixtureAssignment()
	puts, sent := 0, map[string]any{}
	s := rubricEditFixture(t, &live, false, false, &puts, &sent)
	path := pullForRubricEdit(t, s, addQ11Criterion)
	live.Rubric[0].Description = "Evidence (edited in Canvas)"
	report, err := s.Push(context.Background(), path)
	if err != nil || report.Status != "held" || puts != 0 {
		t.Fatalf("expected a conflict hold: %+v puts=%d err=%v", report, puts, err)
	}
}

func TestEditAttachedRubricMustStandAlone(t *testing.T) {
	doc := domain.AssignmentDocument{}
	live := fixtureAssignment()
	snap, err := Snapshot(live, "https://canvas.example")
	if err != nil {
		t.Fatal(err)
	}
	doc = domain.AssignmentDocument{Schema: 1, Kind: "assignment", Operation: "update", Course: "TEST", Instance: snap.Instance, CourseID: 1, AssignmentID: 10,
		Title: "Renamed", Points: snap.Points, SubmissionTypes: snap.SubmissionTypes, Observed: &snap}
	r := *snap.Rubric
	r.Criteria = append([]domain.Criterion(nil), r.Criteria...)
	addQ11Criterion(&r)
	doc.Rubric = &r
	if _, err = PlanEdit(doc, snap.DescriptionHTML); err == nil || !strings.Contains(err.Error(), "by itself") {
		t.Fatalf("a rubric edit with a title change should be refused: %v", err)
	}
}
