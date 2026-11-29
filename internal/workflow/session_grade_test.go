package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

func TestSessionFindsFirstSubmissionAfterMissingWorkGrade(t *testing.T) {
	for _, score := range []string{"0", "17.75", "100"} {
		t.Run(score, func(t *testing.T) {
			assignment := fixtureAssignment()
			assignment.Points = "100"
			needsGrading := 0
			assignment.NeedsGradingCount = &needsGrading
			due, graded := "2026-11-17T12:00:00Z", "2026-11-17T14:00:00Z"
			assignment.DueAt = &due
			live := Submission{
				AssignmentID: assignment.ID, UserID: 5, User: CanvasUser{ID: 5, Name: "Synthetic Student"},
				Score: num(score), EnteredScore: num(score), Grade: &score, GradedAt: &graded,
				State: "graded", GradeMatchesCurrentSubmission: boolPtr(true), Missing: true, CachedDueDate: &due,
			}
			s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v1/courses/1/enrollments":
					_ = json.NewEncoder(w).Encode([]Enrollment{{UserID: live.UserID, Type: "StudentEnrollment", State: "active", User: live.User}})
				case "/api/v1/courses/1/assignments":
					_ = json.NewEncoder(w).Encode([]Assignment{assignment})
				case "/api/v1/courses/1/assignment_groups":
					_ = json.NewEncoder(w).Encode([]AssignmentGroup{})
				case "/api/v1/courses/1/assignments/10":
					_ = json.NewEncoder(w).Encode(assignment)
				case "/api/v1/courses/1/assignments/10/submissions":
					_ = json.NewEncoder(w).Encode([]Submission{live})
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					http.NotFound(w, r)
				}
			})
			check := func(wantList string, wantStudents, wantMissing int) {
				t.Helper()
				list, err := s.PullWorkWithOptions(context.Background(), "TEST", "", PullWorkOptions{Session: true, List: true})
				if err != nil || len(list.Assignments) != 1 || list.Assignments[0].Outcome != wantList || list.Partial {
					t.Fatalf("list: %+v, err=%v", list, err)
				}
				pull, err := s.PullWorkWithOptions(context.Background(), "TEST", "10", PullWorkOptions{Session: true})
				if err != nil || pull.Partial || pull.Students != wantStudents || len(pull.Packets) != wantStudents || len(pull.Assignments) != 1 || pull.Assignments[0].Missing != wantMissing {
					t.Fatalf("pull: %+v, err=%v", pull, err)
				}
				if wantStudents == 1 {
					var packet domain.PacketDocument
					if _, err := workspace.ReadDocument(pull.Packets[0], &packet); err != nil || len(packet.Students) != 1 {
						t.Fatalf("packet students=%v err=%v", packet.Students, err)
					}
					var work domain.StudentWorkDocument
					if _, err := workspace.ReadDocument(filepath.Join(s.Root, packet.Students[0]), &work); err != nil || work.Current.Ref != attemptRef(live) || work.Current.ReadableText != "My late submission." {
						t.Fatalf("pulled wrong attempt: %+v err=%v", work.Current, err)
					}
				}
			}
			check("skipped", 0, 1)

			submitted := "2026-11-18T08:00:00Z"
			live.Attempt, live.SubmittedAt = 1, &submitted
			live.Type, live.Body = "online_text_entry", "<p>My late submission.</p>"
			live.State, live.GradeMatchesCurrentSubmission = "graded", boolPtr(false)
			// Keep the manually applied Missing label even after the work arrives.
			live.Late = true
			needsGrading = 1
			check("listed", 1, 0)

			graded = "2026-11-18T10:00:00Z"
			live.GradeMatchesCurrentSubmission = boolPtr(true)
			needsGrading = 0
			check("skipped", 0, 0)
		})
	}
}
