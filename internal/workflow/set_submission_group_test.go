package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestSetSubmissionGroupWritesOnceToVerifiedAudience(t *testing.T) {
	var puts []map[string]any
	failUser := 0
	audience := []map[string]string{{"id": "10"}, {"id": "11"}}
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		write := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		sub := func(id int) map[string]any {
			return map[string]any{"id": 100 + id, "user_id": id, "assignment_id": 10, "attempt": 1, "entered_score": 4, "grade": "4", "excused": false, "submission_comments": []any{}}
		}
		switch {
		case r.URL.Path == "/api/v1/courses/1/assignments/10":
			write(map[string]any{"id": 10, "course_id": 1, "name": "Group task", "points_possible": 20, "grading_type": "points", "group_category_id": 50, "grade_group_students_individually": false})
		case r.URL.Path == "/api/v1/courses/1/enrollments":
			write([]any{map[string]any{"user_id": 10, "enrollment_state": "active", "user": map[string]any{"id": 10, "name": "Student Ten"}}, map[string]any{"user_id": 11, "enrollment_state": "active", "user": map[string]any{"id": 11, "name": "Student Eleven"}}})
		case r.URL.Path == "/api/v1/courses/1/assignments/10/submissions":
			write([]any{sub(10), sub(11)})
		case r.URL.Path == "/api/v1/group_categories/50":
			write(map[string]any{"id": 50, "course_id": 1, "context_type": "Course", "name": "Clubs"})
		case r.URL.Path == "/api/v1/group_categories/50/groups":
			write([]any{map[string]any{"id": 60, "course_id": 1, "context_type": "Course", "group_category_id": 50, "name": "Blue"}})
		case r.URL.Path == "/api/v1/groups/60/memberships":
			write([]any{map[string]any{"group_id": 60, "user_id": 10, "workflow_state": "accepted"}, map[string]any{"group_id": 60, "user_id": 11, "workflow_state": "accepted"}})
		case r.URL.Path == "/api/v1/users/self":
			write(map[string]any{"id": 9})
		case strings.HasSuffix(r.URL.Path, "/group_members"):
			write(audience)
		case strings.Contains(r.URL.Path, "/submissions/"):
			var id int
			fmt.Sscanf(r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:], "%d", &id)
			result := sub(id)
			if r.Method == http.MethodPut {
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				puts = append(puts, body)
				if id == failUser {
					http.Error(w, "rejected", http.StatusBadRequest)
					return
				}
				if change, ok := body["submission"].(map[string]any); ok && change["excuse"] == true {
					result["excused"] = true
				}
				if id != 10 && body["submission"] != nil && body["submission"].(map[string]any)["posted_grade"] != nil {
					t.Errorf("write targeted member %d instead of lowest ID", id)
				}
			}
			write(result)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	in := SetSubmissionInput{Course: "TEST", AssignmentID: 10, Preview: true, Rows: []SubmissionRow{{Group: "Blue", Grade: "8", Comment: "Shared feedback"}}}
	report, err := s.SetSubmission(context.Background(), in)
	if err != nil || len(puts) != 0 || report.Rows[0].Status != "change" || len(report.Rows[0].Members) != 2 {
		t.Fatalf("preview: err=%v rows=%+v puts=%v", err, report.Rows, puts)
	}
	in.Preview = false
	report, err = s.SetSubmission(context.Background(), in)
	if err != nil || len(puts) != 1 || report.Rows[0].Status != "changed" || puts[0]["comment"].(map[string]any)["group_comment"] != true {
		t.Fatalf("apply: err=%v rows=%+v puts=%v", err, report.Rows, puts)
	}
	audience = []map[string]string{{"id": "10"}, {"id": "11"}, {"id": "12"}}
	report, err = s.SetSubmission(context.Background(), in)
	if err != nil || len(puts) != 1 || report.Rows[0].Status != "held" {
		t.Fatalf("changed audience: err=%v rows=%+v puts=%v", err, report.Rows, puts)
	}
	audience = []map[string]string{{"id": "10"}, {"id": "11"}}
	puts = nil
	in.Rows = []SubmissionRow{{Student: "10", Grade: "8", Comment: "Private ten"}}
	report, err = s.SetSubmission(context.Background(), in)
	if err != nil || len(puts) != 0 || report.Rows[0].Status != "held" {
		t.Fatalf("partial group: err=%v rows=%+v puts=%v", err, report.Rows, puts)
	}
	in.Rows = append(in.Rows, SubmissionRow{Student: "11", Grade: "8", Comment: "Private eleven"})
	report, err = s.SetSubmission(context.Background(), in)
	if err != nil || len(puts) != 2 || report.Counts["changed"] != 2 {
		t.Fatalf("complete group: err=%v rows=%+v puts=%v", err, report.Rows, puts)
	}
	for _, body := range puts {
		comment := body["comment"].(map[string]any)
		if _, ok := comment["group_comment"]; ok {
			t.Fatalf("private comment was sent as a group comment: %#v", body)
		}
	}
	if puts[0]["submission"].(map[string]any)["posted_grade"] != "8" || puts[1]["submission"] != nil {
		t.Fatalf("shared grade should be written once: %#v", puts)
	}
	puts = nil
	excused := true
	in.Rows = []SubmissionRow{{Group: "Blue", Excused: &excused}}
	report, err = s.SetSubmission(context.Background(), in)
	if err != nil || len(puts) != 2 || report.Rows[0].Status != "changed" || len(report.Rows[0].Members) != 2 {
		t.Fatalf("group excuse: err=%v rows=%+v puts=%v", err, report.Rows, puts)
	}
	puts = nil
	failUser = 10
	report, err = s.SetSubmission(context.Background(), in)
	if err != nil || len(puts) != 2 || report.Rows[0].Status != "held" || report.Rows[0].Members[0].Status != "held" || report.Rows[0].Members[1].Status != "changed" {
		t.Fatalf("partial group excuse: err=%v rows=%+v puts=%v", err, report.Rows, puts)
	}
	failUser = 0
	puts = nil
	excused = false
	in.Rows = []SubmissionRow{{Student: "10", Excused: &excused}, {Student: "11", Excused: &excused}}
	report, err = s.SetSubmission(context.Background(), in)
	if err != nil || len(puts) != 0 || report.Counts["nothing"] != 2 {
		t.Fatalf("already unexcused group members: err=%v rows=%+v puts=%v", err, report.Rows, puts)
	}
}

// groupExcuseFixture serves a two-member shared-grade group (users 10 and 11).
// excused holds each member's current excuse; events logs writes in order.
func groupExcuseFixture(t *testing.T, excused map[int]bool, failGraphQL bool, events *[]string) *Service {
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		write := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		sub := func(id int) map[string]any {
			return map[string]any{"id": 100 + id, "user_id": id, "assignment_id": 10, "attempt": 1, "entered_score": 4, "grade": "4", "excused": excused[id], "submission_comments": []any{}}
		}
		switch {
		case r.URL.Path == "/api/v1/courses/1/assignments/10":
			write(map[string]any{"id": 10, "course_id": 1, "name": "Group task", "points_possible": 20, "grading_type": "points", "group_category_id": 50, "grade_group_students_individually": false})
		case r.URL.Path == "/api/v1/courses/1/enrollments":
			write([]any{map[string]any{"user_id": 10, "enrollment_state": "active", "user": map[string]any{"id": 10, "name": "Student Ten"}}, map[string]any{"user_id": 11, "enrollment_state": "active", "user": map[string]any{"id": 11, "name": "Student Eleven"}}})
		case r.URL.Path == "/api/v1/courses/1/assignments/10/submissions":
			write([]any{sub(10), sub(11)})
		case r.URL.Path == "/api/v1/group_categories/50":
			write(map[string]any{"id": 50, "course_id": 1, "context_type": "Course", "name": "Clubs"})
		case r.URL.Path == "/api/v1/group_categories/50/groups":
			write([]any{map[string]any{"id": 60, "course_id": 1, "context_type": "Course", "group_category_id": 50, "name": "Blue"}})
		case r.URL.Path == "/api/v1/groups/60/memberships":
			write([]any{map[string]any{"group_id": 60, "user_id": 10, "workflow_state": "accepted"}, map[string]any{"group_id": 60, "user_id": 11, "workflow_state": "accepted"}})
		case r.URL.Path == "/api/v1/users/self":
			write(map[string]any{"id": 9})
		case strings.HasSuffix(r.URL.Path, "/group_members"):
			write([]map[string]string{{"id": "10"}, {"id": "11"}})
		case r.URL.Path == "/api/graphql":
			var body struct {
				Variables map[string]string `json:"variables"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			*events = append(*events, "unexcuse:"+body.Variables["id"])
			if failGraphQL {
				http.Error(w, "rejected", http.StatusBadRequest)
				return
			}
			id := 0
			fmt.Sscanf(body.Variables["id"], "%d", &id)
			excused[id-100] = false
			write(map[string]any{"data": map[string]any{"updateSubmissionGradeStatus": map[string]any{"submission": map[string]any{"_id": body.Variables["id"], "excused": false}}}})
		case strings.Contains(r.URL.Path, "/submissions/"):
			var id int
			fmt.Sscanf(r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:], "%d", &id)
			if r.Method == http.MethodPut {
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				*events = append(*events, fmt.Sprintf("put:%d", id))
				if sm, ok := body["submission"].(map[string]any); ok && sm["posted_grade"] != nil {
					*events = append(*events, "grade")
				}
				if _, ok := body["comment"]; ok {
					*events = append(*events, "comment")
				}
			}
			write(sub(id))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	return s
}

func TestSetSubmissionGroupKeepsExcusedMemberUnderSharedGrade(t *testing.T) {
	var events []string
	s := groupExcuseFixture(t, map[int]bool{10: false, 11: true}, false, &events)
	in := SetSubmissionInput{Course: "TEST", AssignmentID: 10, Rows: []SubmissionRow{{Group: "Blue", Grade: "8"}}}
	for _, preview := range []bool{true, false} {
		in.Preview = preview
		report, err := s.SetSubmission(context.Background(), in)
		row := report.Rows[0]
		if err != nil || row.Status == "held" || !containsString(row.Flags, "kept_excused") || row.Members[1].Current["kept_excused"] != true {
			t.Fatalf("preview=%v: err=%v row=%+v", preview, err, row)
		}
	}
	if fmt.Sprint(events) != "[put:10 grade]" {
		t.Fatalf("shared grade should be written once to the unexcused member only: %v", events)
	}
}

func TestSetSubmissionGroupCombinedExcuseRunsInOrderAndStops(t *testing.T) {
	no := false
	var events []string
	excused := map[int]bool{10: true, 11: true}
	s := groupExcuseFixture(t, excused, false, &events)
	in := SetSubmissionInput{Course: "TEST", AssignmentID: 10, Rows: []SubmissionRow{{Group: "Blue", Excused: &no, Grade: "8", Comment: "Redo credit"}}}
	report, err := s.SetSubmission(context.Background(), in)
	if err != nil || report.Rows[0].Status != "changed" || fmt.Sprint(events) != "[unexcuse:110 unexcuse:111 put:10 grade put:10 comment]" {
		t.Fatalf("order: err=%v row=%+v events=%v", err, report.Rows[0], events)
	}
	events = nil
	excused[10], excused[11] = true, true
	s = groupExcuseFixture(t, excused, true, &events)
	report, err = s.SetSubmission(context.Background(), in)
	row := report.Rows[0]
	if err != nil || row.Status != "held" || !strings.Contains(row.Reason, "not sent") || fmt.Sprint(events) != "[unexcuse:110 unexcuse:111]" {
		t.Fatalf("stop on failure: err=%v row=%+v events=%v", err, row, events)
	}
}

func TestSetSubmissionCollapsedRowsKeepExcusedMemberUnderSharedGrade(t *testing.T) {
	var events []string
	s := groupExcuseFixture(t, map[int]bool{10: true, 11: false}, false, &events)
	in := SetSubmissionInput{Course: "TEST", AssignmentID: 10, Rows: []SubmissionRow{{Student: "10", Grade: "8", Comment: "Ten's note"}, {Student: "11", Grade: "8", Comment: "Eleven's note"}}}
	for _, preview := range []bool{true, false} {
		in.Preview = preview
		report, err := s.SetSubmission(context.Background(), in)
		if err != nil || len(report.Rows) != 2 {
			t.Fatalf("preview=%v: %v %+v", preview, err, report)
		}
		for _, row := range report.Rows {
			if row.Status == "held" || !containsString(row.Flags, "kept_excused") && row.Current["kept_excused"] != true && row.StudentRef == report.Rows[0].StudentRef {
				t.Fatalf("preview=%v: excused member must be kept, not held: %+v", preview, row)
			}
		}
	}
	// The grade goes once, to the unexcused member; each comment stays private to its own student.
	if got := fmt.Sprint(events); strings.Contains(got, "put:10 grade") || strings.Count(got, "grade") != 1 || !strings.Contains(got, "put:11 grade") {
		t.Fatalf("the grade must be written once, to the unexcused member only: %v", events)
	}
}

func TestSetSubmissionCollapsedRowsCombinedExcuseRunsInOrderAndStops(t *testing.T) {
	no := false
	var events []string
	excused := map[int]bool{10: true, 11: true}
	s := groupExcuseFixture(t, excused, false, &events)
	in := SetSubmissionInput{Course: "TEST", AssignmentID: 10, Rows: []SubmissionRow{{Student: "10", Excused: &no, Grade: "8"}, {Student: "11", Excused: &no, Grade: "8"}}}
	report, err := s.SetSubmission(context.Background(), in)
	if err != nil || report.Rows[0].Status == "held" || fmt.Sprint(events) != "[unexcuse:110 unexcuse:111 put:10 grade]" {
		t.Fatalf("order: err=%v rows=%+v events=%v", err, report.Rows, events)
	}
	events = nil
	excused[10], excused[11] = true, true
	s = groupExcuseFixture(t, excused, true, &events)
	report, err = s.SetSubmission(context.Background(), in)
	if err != nil || report.Rows[0].Status != "held" || !strings.Contains(report.Rows[0].Reason, "not sent") || fmt.Sprint(events) != "[unexcuse:110]" {
		t.Fatalf("stop on failure: err=%v rows=%+v events=%v", err, report.Rows, events)
	}
}

func TestGroupExcusesCheckOriginalBaselineBeforeWrites(t *testing.T) {
	no := false
	stale := &SubmissionExpected{EnteredScore: "9"}
	for _, rows := range [][]SubmissionRow{
		{{Group: "Blue", Excused: &no, Expected: stale}},
		{{Group: "Blue", Excused: &no, Grade: "8", Expected: stale}},
		{{Student: "10", Excused: &no, Grade: "8"}, {Student: "11", Excused: &no, Grade: "8", Expected: stale}},
	} {
		var events []string
		s := groupExcuseFixture(t, map[int]bool{10: true, 11: true}, false, &events)
		for _, preview := range []bool{true, false} {
			report, err := s.SetSubmission(context.Background(), SetSubmissionInput{Course: "TEST", AssignmentID: 10, Rows: rows, Preview: preview})
			if err != nil || report.Rows[0].Status != "held" || !strings.Contains(report.Rows[0].Reason, "entered_score") || len(events) != 0 {
				t.Fatalf("preview=%v err=%v rows=%+v events=%v", preview, err, report.Rows, events)
			}
		}
	}
}

func TestCollapsedExcuseWithOnePrivateComment(t *testing.T) {
	no := false
	var events []string
	s := groupExcuseFixture(t, map[int]bool{10: true, 11: true}, false, &events)
	in := SetSubmissionInput{Course: "TEST", AssignmentID: 10, Rows: []SubmissionRow{{Student: "10", Excused: &no}, {Student: "11", Excused: &no, Comment: "Private"}}}
	report, err := s.SetSubmission(context.Background(), in)
	if err != nil || report.Rows[0].Status != "changed" || report.Rows[1].Status != "changed" || fmt.Sprint(events) != "[unexcuse:110 unexcuse:111 put:11 comment]" {
		t.Fatalf("err=%v rows=%+v events=%v", err, report.Rows, events)
	}
}
