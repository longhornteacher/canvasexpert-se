package workflow

import (
	"context"
	"encoding/json"
	"net/http"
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
