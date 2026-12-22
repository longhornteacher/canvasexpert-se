package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

// A date edit must not open a restricted assignment to the whole course.
func TestDateEditKeepsAssignmentRestriction(t *testing.T) {
	const reopens, stuck = 1, 2 // Canvas drops the restriction once, or always
	for _, tc := range []struct {
		name            string
		restricted      bool
		canvas          int
		writes          int
		status, message string
	}{
		{"unrestricted", false, 0, 1, "succeeded", ""},
		{"kept", true, 0, 1, "succeeded", ""},
		{"restored", true, reopens, 2, "succeeded", "restriction was restored"},
		{"not restored", true, stuck, 2, "partial", "check Assign To in Canvas now"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			live := fixtureAssignment()
			live.OnlyVisibleToOverrides = &tc.restricted
			var writes []map[string]any
			s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPut {
					var in struct {
						Assignment map[string]any `json:"assignment"`
					}
					if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
						t.Error(err)
					}
					writes = append(writes, in.Assignment)
					if due, ok := in.Assignment["due_at"].(string); ok {
						live.DueAt = &due
					}
					only := tc.restricted && tc.canvas != stuck && (tc.canvas != reopens || len(writes) > 1)
					live.OnlyVisibleToOverrides = &only
				}
				_ = json.NewEncoder(w).Encode(live)
			})
			snapshot, err := Snapshot(live, s.Client.Origin())
			if err != nil {
				t.Fatal(err)
			}
			due := "2027-01-08T22:00:00Z"
			doc := domain.AssignmentDocument{Schema: 1, Kind: "assignment", Operation: "update", Course: "TEST", Instance: snapshot.Instance, CourseID: 1, AssignmentID: live.ID, Title: live.Name, Points: snapshot.Points, SubmissionTypes: live.SubmissionTypes, Rubric: snapshot.Rubric, DueAt: &due, Observed: &snapshot}
			path := filepath.Join(s.Root, "courses", "TEST", "edit.md")
			if err = workspace.WriteDocument(path, doc, live.Description); err != nil {
				t.Fatal(err)
			}
			report, err := s.Push(context.Background(), path)
			if err != nil || report.Status != tc.status || !strings.Contains(report.Message, tc.message) || tc.message == "" && report.Message != "" {
				t.Fatalf("report %+v %v", report, err)
			}
			if len(writes) != tc.writes || writes[0]["due_at"] != due {
				t.Fatalf("writes %+v", writes)
			}
			if sent, ok := writes[0]["only_visible_to_overrides"]; ok != tc.restricted || ok && sent != true {
				t.Fatalf("restriction sent: %v", writes[0])
			}
		})
	}
}
