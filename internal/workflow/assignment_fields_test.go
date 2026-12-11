package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

func TestPaperAssignmentCreatePullRoundTripAndGroupMove(t *testing.T) {
	groupA, groupB := int64(7), int64(8)
	live := Assignment{}
	creates, updates := 0, 0
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && strings.Contains(r.URL.Path, "/assignment_groups/"):
			id := groupA
			if strings.HasSuffix(r.URL.Path, "/8") {
				id = groupB
			}
			_ = json.NewEncoder(w).Encode(AssignmentGroup{ID: id, Name: "Daily"})
		case r.Method == "POST" && r.URL.Path == "/api/v1/courses/1/assignments":
			creates++
			var payload struct {
				Assignment Assignment `json:"assignment"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			live = payload.Assignment
			live.ID, live.CourseID = 10, 1
			if live.Published || live.AssignmentGroupID == nil || *live.AssignmentGroupID != groupA {
				t.Errorf("wrong create target/publication: %+v", live)
			}
			_ = json.NewEncoder(w).Encode(live)
		case r.Method == "PUT":
			updates++
			var payload struct {
				Assignment map[string]json.RawMessage `json:"assignment"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if len(payload.Assignment) != 1 {
				t.Errorf("unexpected update: %+v", payload.Assignment)
			}
			var id int64
			if err := json.Unmarshal(payload.Assignment["assignment_group_id"], &id); err != nil {
				t.Fatal(err)
			}
			live.AssignmentGroupID = &id
			_ = json.NewEncoder(w).Encode(live)
		case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/assignments/10":
			_ = json.NewEncoder(w).Encode(live)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			http.Error(w, "unexpected request", http.StatusBadRequest)
		}
	})
	doc := domain.AssignmentDocument{Schema: 1, Kind: "assignment", Operation: "create", Course: "TEST", Title: "Paper practice", Points: domain.MustDecimal("100"), SubmissionTypes: []string{"on_paper"}, AssignmentGroupID: &groupA}
	path := filepath.Join(s.Root, "drafts", "paper.md")
	if err := workspace.WriteDocument(path, doc, "Practice on paper."); err != nil {
		t.Fatal(err)
	}
	report, err := s.Push(context.Background(), path)
	if err != nil || report.Status != "completed" || creates != 1 {
		t.Fatalf("create: %+v %v", report, err)
	}
	pulled, err := s.PullItem(context.Background(), "TEST", "10")
	if err != nil {
		t.Fatal(err)
	}
	var edit domain.AssignmentDocument
	body, err := workspace.ReadDocument(pulled, &edit)
	if err != nil {
		t.Fatal(err)
	}
	if edit.AssignmentGroupID == nil || *edit.AssignmentGroupID != groupA || edit.Observed.AssignmentGroupID == nil || *edit.Observed.AssignmentGroupID != groupA || edit.SubmissionTypes[0] != "on_paper" {
		t.Fatalf("pull lost paper/group: %+v", edit)
	}
	patch, err := PlanEdit(edit, body)
	if err != nil || len(patch) != 0 {
		t.Fatalf("round trip diff: %+v %v", patch, err)
	}
	edit.AssignmentGroupID = &groupB
	if err := workspace.WriteDocument(pulled, edit, body); err != nil {
		t.Fatal(err)
	}
	report, err = s.Push(context.Background(), pulled)
	if err != nil || report.Status != "succeeded" || updates != 1 || *live.AssignmentGroupID != groupB {
		t.Fatalf("move: %+v updates=%d err=%v", report, updates, err)
	}
	// Assignment group affects course weighting, not the assessment arithmetic.
	fresh, _ := Snapshot(live, s.Client.Origin())
	if !SameGradingBasis(*edit.Observed, fresh) {
		t.Fatal("assignment group change invalidated scoring basis")
	}
}

func TestAssignmentGroupTargetConflictAndRecoveryComparisons(t *testing.T) {
	a, b, c := int64(7), int64(8), int64(9)
	live := fixtureAssignment()
	live.AssignmentGroupID = &a
	snapshot, err := Snapshot(live, "https://canvas.example.edu")
	if err != nil {
		t.Fatal(err)
	}
	doc := domain.AssignmentDocument{Schema: 1, Kind: "assignment", Operation: "update", Course: "TEST", Instance: snapshot.Instance, CourseID: 1, AssignmentID: live.ID, Title: live.Name, Points: snapshot.Points, SubmissionTypes: live.SubmissionTypes, AssignmentGroupID: &b, Rubric: snapshot.Rubric, Observed: &snapshot}
	patch, err := PlanEdit(doc, live.Description)
	if err != nil || len(patch) != 1 || patch["assignment_group_id"] != b {
		t.Fatalf("patch: %+v %v", patch, err)
	}
	changed := snapshot
	changed.AssignmentGroupID = &c
	if sameEditFields(snapshot, changed, patch) {
		t.Fatal("concurrent assignment group edit ignored")
	}
	live.AssignmentGroupID = &b
	if !editPatchMatches(live, doc, live.Description, patch) {
		t.Fatal("requested group readback refused")
	}
	live.AssignmentGroupID = &c
	if editPatchMatches(live, doc, live.Description, patch) {
		t.Fatal("wrong group readback accepted")
	}
	doc.Operation = "create"
	doc.Observed, doc.Rubric = nil, nil
	live.Rubric = nil
	if sameCreateCore(live, doc, live.Description) {
		t.Fatal("recovery matched another assignment group")
	}
	doc.AssignmentGroupID = nil
	if _, exists := createFields(doc, live.Description)["assignment_group_id"]; exists {
		t.Fatal("omission must retain Canvas default")
	}
}

func TestAssignmentSyncToSISEdit(t *testing.T) {
	off, on := false, true
	live := fixtureAssignment()
	live.PostToSIS = &off
	live.Published = true
	writes := 0
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PUT" {
			writes++
			var payload struct {
				Assignment map[string]bool `json:"assignment"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Assignment) != 1 || !payload.Assignment["post_to_sis"] {
				t.Errorf("unexpected Sync to SIS patch: %+v %v", payload, err)
			}
			live.PostToSIS = &on
		}
		_ = json.NewEncoder(w).Encode(live)
	})
	path, err := s.PullItem(context.Background(), "TEST", "10")
	if err != nil {
		t.Fatal(err)
	}
	var doc domain.AssignmentDocument
	body, err := workspace.ReadDocument(path, &doc)
	if err != nil || !sameOptionalBool(doc.PostToSIS, &off) || !sameOptionalBool(doc.Observed.PostToSIS, &off) {
		t.Fatalf("pull lost Sync to SIS setting: %+v %v", doc, err)
	}
	doc.PostToSIS = &on
	if err = workspace.WriteDocument(path, doc, body); err != nil {
		t.Fatal(err)
	}
	report, err := s.Push(context.Background(), path)
	if err != nil || report.Status != "succeeded" || writes != 1 {
		t.Fatalf("Sync to SIS edit: %+v writes=%d err=%v", report, writes, err)
	}
	updated, err := Snapshot(live, s.Client.Origin())
	if err != nil || !SameGradingBasis(*doc.Observed, updated) {
		t.Fatal("Sync to SIS change invalidated the grading basis")
	}
}

func TestNewQuizGroupAndDatesPushAndConflict(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		t.Run(fmt.Sprintf("conflict=%t", conflict), func(t *testing.T) {
			groupA, groupB := int64(7), int64(8)
			live := Assignment{ID: 10, CourseID: 1, Name: "Quiz", Description: "<p>Quiz</p>", Points: json.Number("20"), SubmissionTypes: []string{"external_tool"}, NewQuiz: true, AssignmentGroupID: &groupA}
			writes := 0
			s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/assignment_groups/8":
					_ = json.NewEncoder(w).Encode(AssignmentGroup{ID: 8, Name: "Major"})
				case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/assignments/10":
					_ = json.NewEncoder(w).Encode(live)
				case r.Method == "PUT" && r.URL.Path == "/api/v1/courses/1/assignments/10":
					writes++
					var payload struct {
						Assignment map[string]json.RawMessage `json:"assignment"`
					}
					_ = json.NewDecoder(r.Body).Decode(&payload)
					if len(payload.Assignment) != 4 {
						t.Errorf("unexpected patch: %v", payload.Assignment)
					}
					_ = json.Unmarshal(payload.Assignment["assignment_group_id"], &live.AssignmentGroupID)
					_ = json.Unmarshal(payload.Assignment["due_at"], &live.DueAt)
					_ = json.Unmarshal(payload.Assignment["unlock_at"], &live.UnlockAt)
					_ = json.Unmarshal(payload.Assignment["lock_at"], &live.LockAt)
					_ = json.NewEncoder(w).Encode(live)
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			})
			path, err := s.PullItem(context.Background(), "TEST", "10")
			if err != nil {
				t.Fatal(err)
			}
			var d domain.AssignmentDocument
			body, err := workspace.ReadDocument(path, &d)
			if err != nil {
				t.Fatal(err)
			}
			due, unlock, lock := "2026-11-20T22:00:00Z", "2026-11-20T14:00:00Z", "2026-11-20T22:00:00Z"
			d.AssignmentGroupID, d.DueAt, d.UnlockAt, d.LockAt = &groupB, &due, &unlock, &lock
			if err = workspace.WriteDocument(path, d, body); err != nil {
				t.Fatal(err)
			}
			if conflict {
				other := "2026-11-21T22:00:00Z"
				live.DueAt = &other
			}
			report, err := s.Push(context.Background(), path)
			if err != nil {
				t.Fatal(err)
			}
			if conflict {
				if report.Status != "held" || writes != 0 {
					t.Fatalf("conflict report=%+v writes=%d", report, writes)
				}
				var saved domain.AssignmentDocument
				if _, err := workspace.ReadDocument(path, &saved); err != nil || *saved.DueAt != due {
					t.Fatal("unsent edit lost")
				}
				return
			}
			if report.Status != "succeeded" || writes != 1 {
				t.Fatalf("report=%+v writes=%d", report, writes)
			}
		})
	}
}

func TestPaperSubmissionValidationAndWrongCourseGroup(t *testing.T) {
	doc := domain.AssignmentDocument{Schema: 1, Kind: "assignment", Operation: "create", Course: "TEST", Title: "Paper practice", Points: domain.MustDecimal("100"), SubmissionTypes: []string{"online_upload", "on_paper"}}
	if err := domain.ValidateAssignment(doc, "Practice."); err == nil || !strings.Contains(err.Error(), "on_paper must be the only") {
		t.Fatalf("mixed types: %v", err)
	}
	group := int64(7)
	doc.SubmissionTypes = []string{"on_paper"}
	doc.AssignmentGroupID = &group
	writes := 0
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writes++
		}
		http.Error(w, "not in target course", http.StatusNotFound)
	})
	path := filepath.Join(s.Root, "draft.md")
	if err := workspace.WriteDocument(path, doc, "Practice."); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Push(context.Background(), path); err == nil || !strings.Contains(err.Error(), "target course 1") || writes != 0 {
		t.Fatalf("wrong-course target: writes=%d err=%v", writes, err)
	}
}

func TestPostToSISCreateEditAndQuiz(t *testing.T) {
	on, off := true, false
	live := fixtureAssignment()
	live.PostToSIS = &off
	snapshot, err := Snapshot(live, "https://canvas.example.edu")
	if err != nil || snapshot.PostToSIS == nil || *snapshot.PostToSIS {
		t.Fatalf("snapshot: %+v %v", snapshot, err)
	}
	doc := domain.AssignmentDocument{Schema: 1, Kind: "assignment", Operation: "update", Course: "TEST", Instance: snapshot.Instance, CourseID: 1, AssignmentID: live.ID, Title: live.Name, Points: snapshot.Points, SubmissionTypes: live.SubmissionTypes, Rubric: snapshot.Rubric, Observed: &snapshot}
	if patch, err := PlanEdit(doc, live.Description); err != nil || len(patch) != 0 {
		t.Fatalf("omitted post_to_sis must change nothing: %+v %v", patch, err)
	}
	doc.PostToSIS = &on
	patch, err := PlanEdit(doc, live.Description)
	if err != nil || len(patch) != 1 || patch["post_to_sis"] != true {
		t.Fatalf("patch: %+v %v", patch, err)
	}
	changed := snapshot
	changed.PostToSIS = &on
	if sameEditFields(snapshot, changed, patch) {
		t.Fatal("concurrent SIS change ignored")
	}
	if !SameGradingBasis(snapshot, changed) {
		t.Fatal("SIS change must not invalidate scoring basis")
	}
	if editPatchMatches(live, doc, live.Description, patch) {
		t.Fatal("unchanged readback accepted")
	}
	live.PostToSIS = &on
	if !editPatchMatches(live, doc, live.Description, patch) {
		t.Fatal("requested readback refused")
	}
	if createFields(doc, live.Description)["post_to_sis"] != true {
		t.Fatal("create must send post_to_sis")
	}
	doc.PostToSIS = nil
	if _, ok := createFields(doc, live.Description)["post_to_sis"]; ok {
		t.Fatal("omission must keep Canvas default")
	}
	// A pulled New Quiz may change SIS sync alongside group/dates.
	quiz := snapshot
	quiz.NewQuiz, quiz.SubmissionTypes = true, []string{"external_tool"}
	qdoc := domain.AssignmentDocument{Schema: 1, Kind: "assignment", Operation: "update", Course: "TEST", Instance: quiz.Instance, CourseID: 1, AssignmentID: live.ID, Title: quiz.Title, Points: quiz.Points, SubmissionTypes: quiz.SubmissionTypes, Rubric: quiz.Rubric, PostToSIS: &on, Observed: &quiz}
	if p, err := PlanEdit(qdoc, live.Description); err != nil || p["post_to_sis"] != true {
		t.Fatalf("quiz patch: %+v %v", p, err)
	}
}

func TestAssignmentLevelFieldsOmitUnsetAndQuizGroupIDIsChecked(t *testing.T) {
	due, empty, group, sis := "2026-12-10T23:59:00-06:00", "", int64(7), false
	got := assignmentLevelFields(&due, nil, &empty, &group, &sis)
	if len(got) != 3 || got["due_at"] != due || got["assignment_group_id"] != group || got["post_to_sis"] != false {
		t.Fatalf("fields: %+v", got)
	}
	if len(assignmentLevelFields(nil, nil, nil, nil, nil)) != 0 {
		t.Fatal("unset values must be left to Canvas")
	}
	for id, ok := range map[string]bool{"12": true, "": true, "abc": false, "-3": false, "0": false} {
		q := QuizForge{Metadata: map[string]json.RawMessage{"canvas": json.RawMessage(`{"assignment_group_id":"` + id + `"}`)}}
		if _, err := q.settings(); (err == nil) != ok {
			t.Fatalf("assignment_group_id %q: err=%v", id, err)
		}
	}
}

// A read-aloud recording assignment takes Canvas Media Recording beside file
// uploads and, like other online creates, one attempt by default.
func TestCreateFieldsAcceptMediaRecording(t *testing.T) {
	doc := domain.AssignmentDocument{Schema: 1, Kind: "assignment", Operation: "create", Course: "TEST", Title: "Read aloud", Points: domain.MustDecimal("100"), SubmissionTypes: []string{"media_recording", "online_upload"}}
	if err := domain.ValidateAssignment(doc, "Record yourself reading."); err != nil {
		t.Fatal(err)
	}
	fields := createFields(doc, "<p>Record yourself reading.</p>")
	if fields["allowed_attempts"] != 1 || !reflect.DeepEqual(fields["submission_types"], []string{"media_recording", "online_upload"}) {
		t.Fatalf("media recording create fields: %v", fields)
	}
	doc.SubmissionTypes = []string{"media_recording", "on_paper"}
	if domain.ValidateAssignment(doc, "x") == nil {
		t.Fatal("on_paper must stay alone")
	}
}

// An assignment that takes Media Recording can be pulled and edited.
func TestMediaRecordingAssignmentIsSupported(t *testing.T) {
	a := Assignment{GradingType: "points", SubmissionTypes: []string{"media_recording", "online_upload"}}
	if reason := UnsupportedAssignment(a); reason != "" {
		t.Fatal(reason)
	}
}

func TestAssignmentOmitFromFinalGradeEdit(t *testing.T) {
	for _, quiz := range []bool{false, true} {
		off, on := false, true
		live := fixtureAssignment()
		if quiz {
			live.NewQuiz = true
			live.SubmissionTypes = []string{"external_tool"}
		}
		live.OmitFromFinalGrade = &off
		live.Published = true
		writes := 0
		s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "PUT" {
				writes++
				var payload struct {
					Assignment map[string]bool `json:"assignment"`
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Assignment) != 1 || !payload.Assignment["omit_from_final_grade"] {
					t.Errorf("unexpected Omit from final grade patch: %+v %v", payload, err)
				}
				live.OmitFromFinalGrade = &on
			}
			_ = json.NewEncoder(w).Encode(live)
		})
		path, err := s.PullItem(context.Background(), "TEST", "10")
		if err != nil {
			t.Fatal(err)
		}
		var doc domain.AssignmentDocument
		body, err := workspace.ReadDocument(path, &doc)
		if err != nil || !sameOptionalBool(doc.OmitFromFinalGrade, &off) || !sameOptionalBool(doc.Observed.OmitFromFinalGrade, &off) {
			t.Fatalf("pull lost Omit from final grade setting: %+v %v", doc, err)
		}
		doc.OmitFromFinalGrade = &on
		if err = workspace.WriteDocument(path, doc, body); err != nil {
			t.Fatal(err)
		}
		report, err := s.Push(context.Background(), path)
		if err != nil || report.Status != "succeeded" || writes != 1 {
			t.Fatalf("Omit from final grade edit: %+v writes=%d err=%v", report, writes, err)
		}
		updated, err := Snapshot(live, s.Client.Origin())
		if err != nil || !SameGradingBasis(*doc.Observed, updated) {
			t.Fatal("Omit from final grade change invalidated the grading basis")
		}
	}

}

func TestPublishQuizThroughAssignmentEdit(t *testing.T) {
	for _, mode := range []string{"apply", "refused", "skip"} {
		t.Run(mode, func(t *testing.T) {
			live := Assignment{ID: 10, CourseID: 1, Name: "Quiz", Points: "10", SubmissionTypes: []string{"external_tool"}, NewQuiz: true}
			var events []string
			s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v1/courses/1/assignments/10":
					if r.Method == "PUT" {
						events = append(events, "published")
						live.Published = true
					}
					if r.URL.Query().Get("include[]") == "assignment_visibility" {
						fmt.Fprint(w, `{"id":10,"course_id":1,"is_quiz_lti_assignment":true,"only_visible_to_overrides":true,"overrides":[{"course_section_id":2},{"group_id":60}]}`)
						return
					}
					_ = json.NewEncoder(w).Encode(live)
				case "/api/v1/groups/60/memberships":
					fmt.Fprint(w, `[{"group_id":60,"user_id":6,"workflow_state":"accepted"}]`)
				case "/api/v1/courses/1/enrollments":
					fmt.Fprint(w, `[{"user_id":5,"type":"StudentEnrollment","enrollment_state":"active","course_section_id":2},{"user_id":6,"type":"StudentEnrollment","enrollment_state":"active"},{"user_id":7,"type":"StudentEnrollment","enrollment_state":"active"}]`)
				case "/api/quiz/v1/courses/1/quizzes/10":
					fmt.Fprint(w, `{"id":10,"quiz_settings":{"has_time_limit":false}}`)
				case "/api/quiz/v1/courses/1/quizzes/10/accommodations":
					var body []savedQuizAccommodation
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 2 || body[0].UserID != 5 || body[1].UserID != 6 {
						t.Errorf("unexpected audience %v: %v", body, err)
					}
					events = append(events, "settings")
					if mode == "refused" {
						fmt.Fprint(w, `{"successful":[{"user_id":5}],"failed":[{"user_id":6}]}`)
					} else {
						fmt.Fprint(w, `{"successful":[{"user_id":5},{"user_id":6}]}`)
					}
				default:
					t.Errorf("unexpected %s", r.URL)
				}
			})
			store, err := workspace.OpenStudents(s.Root)
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range []int64{5, 6, 7} {
				if _, err = store.Upsert(s.Client.Origin(), id, "PRIVATE-NAME", "", "", ""); err != nil {
					t.Fatal(err)
				}
			}
			for i := range store.Rows {
				store.Rows[i].ReducedChoices = true
			}
			if err = store.Save(); err != nil {
				t.Fatal(err)
			}
			path, err := s.PullItem(context.Background(), "TEST", "10")
			if err != nil {
				t.Fatal(err)
			}
			var doc domain.AssignmentDocument
			body, err := workspace.ReadDocument(path, &doc)
			if err != nil {
				t.Fatal(err)
			}
			doc.Published = true
			if err = workspace.WriteDocument(path, doc, body); err != nil {
				t.Fatal(err)
			}
			report, err := s.PushWithOptions(context.Background(), path, QuizPushOptions{SkipAccommodations: mode == "skip"})
			want, eventsWant := "succeeded", "[settings published]"
			if mode == "refused" {
				want, eventsWant = "held", "[settings]"
			}
			if mode == "skip" {
				eventsWant = "[published]"
			}
			if err != nil || report.Status != want || fmt.Sprint(events) != eventsWant || mode == "skip" && !strings.Contains(report.Message, "skipped") {
				t.Fatalf("events %v report %+v err %v", events, report, err)
			}
		})
	}
}
