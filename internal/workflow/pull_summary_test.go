package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"canvasexpertse/internal/workspace"
)

func TestPullSummaryCountsObservedStatesAndSeparatesFetch(t *testing.T) {
	live := fixtureSubmission(5)
	live.Late = true
	missing := fixtureSubmission(6)
	missing.SubmittedAt = nil
	excused := fixtureSubmission(7)
	excused.Excused = true
	inactive := fixtureSubmission(8)
	unsupported := fixtureSubmission(9)
	visible := false
	unsupported.AssignmentVisible = &visible
	var origin string
	s, server := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/files/scan":
			_, _ = w.Write([]byte{0, 1, 2})
		case r.URL.Path == "/files/gone":
			http.NotFound(w, r)
		case strings.HasSuffix(r.URL.Path, "/enrollments"):
			var enrollments []Enrollment
			for id := int64(5); id <= 9; id++ {
				state := "active"
				if id == 8 {
					state = "inactive"
				}
				enrollments = append(enrollments, Enrollment{UserID: id, Type: "StudentEnrollment", State: state, User: CanvasUser{ID: id, Name: "Synthetic Example"}})
			}
			_ = json.NewEncoder(w).Encode(enrollments)
		case strings.HasSuffix(r.URL.Path, "/submissions"):
			// A whole-class pull reads history and attachments in this list;
			// no student is fetched on their own. A saved PDF of any content
			// is an original to inspect; only the file Canvas no longer serves
			// counts as unavailable.
			if !strings.Contains(r.URL.RawQuery, "submission_history") {
				t.Errorf("whole-class pull listed submissions without their history: %s", r.URL.RawQuery)
			}
			live.Attachments = []Attachment{{ID: 500, Filename: "response.pdf", URL: origin + "/files/scan", ContentType: "application/pdf"}, {ID: 501, Filename: "missing.pdf", URL: origin + "/files/gone", ContentType: "application/pdf"}}
			_ = json.NewEncoder(w).Encode([]Submission{live, missing, excused, inactive, unsupported})
		case strings.Contains(r.URL.Path, "/submissions/"):
			t.Errorf("whole-class pull fetched a student on their own: %s", r.URL.Path)
			http.NotFound(w, r)
		default:
			_ = json.NewEncoder(w).Encode(fixtureAssignment())
		}
	})
	origin = server.URL
	report, e := s.PullWork(context.Background(), "TEST", "10")
	if e != nil || len(report.Assignments) != 1 {
		t.Fatalf("pull: %#v %v", report, e)
	}
	summary := report.Assignments[0]
	if summary.Course != "TEST" || summary.AssignmentID != 10 || summary.Students != 1 || summary.Late != 1 || summary.Missing != 1 || summary.Excused != 1 || summary.Inactive != 1 || summary.Unsupported != 1 || summary.UnavailableAttachments != 1 || len(summary.Packets) != 1 {
		t.Fatalf("incorrect summary: %#v", summary)
	}
	if report.DiscoveryRequests != 3 || report.FetchRequests != 3 || report.Requests != report.DiscoveryRequests+report.FetchRequests || report.DiscoveryElapsed <= 0 || report.FetchElapsed <= 0 {
		t.Fatalf("incorrect phase metrics: %#v", report)
	}
	// No actionable work needs no rubric refetch or downloads.
	live.Excused = true
	report, e = s.PullWork(context.Background(), "TEST", "10")
	if e != nil || report.FetchRequests != 0 || report.DiscoveryRequests != 3 || report.Students != 0 {
		t.Fatalf("unnecessary fetch for skipped work: %#v %v", report, e)
	}
}

func TestPullNamedStudentsSkipsTheRestOfTheClass(t *testing.T) {
	s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/enrollments"):
			_ = json.NewEncoder(w).Encode([]Enrollment{
				{UserID: 5, Type: "StudentEnrollment", State: "active", User: CanvasUser{ID: 5, Name: "Synthetic Five"}},
				{UserID: 6, Type: "StudentEnrollment", State: "active", User: CanvasUser{ID: 6, Name: "Synthetic Six"}},
			})
		case strings.HasSuffix(r.URL.Path, "/submissions"):
			_ = json.NewEncoder(w).Encode([]Submission{fixtureSubmission(5), fixtureSubmission(6)})
		case strings.Contains(r.URL.Path, "/submissions/"):
			t.Errorf("named-student pull fetched a student on their own: %s", r.URL.Path)
			http.NotFound(w, r)
		default:
			_ = json.NewEncoder(w).Encode(fixtureAssignment())
		}
	})
	report, e := s.PullWorkWithOptions(context.Background(), "TEST", "10", PullWorkOptions{Students: []string{"6"}})
	if e != nil || report.Students != 1 || len(report.Packets) != 1 {
		t.Fatalf("named pull: %#v %v", report, e)
	}
	store, e := workspace.OpenStudents(s.Root)
	if e != nil {
		t.Fatal(e)
	}
	six, e := store.Upsert(s.Client.Origin(), 6, "Synthetic Six", "", "", "")
	if e != nil || six.Alias == "" {
		t.Fatalf("student 6 alias: %+v %v", six, e)
	}
	report, e = s.PullWorkWithOptions(context.Background(), "TEST", "10", PullWorkOptions{Students: []string{six.Alias}})
	if e != nil || report.Students != 1 {
		t.Fatalf("pull by alias: %#v %v", report, e)
	}
	if _, e = s.PullWorkWithOptions(context.Background(), "TEST", "10", PullWorkOptions{Students: []string{"Nobody"}}); e == nil || !strings.Contains(e.Error(), "not a student") {
		t.Fatalf("unknown student accepted: %v", e)
	}
	if _, e = s.PullWorkWithOptions(context.Background(), "TEST", "10", PullWorkOptions{Session: true, Students: []string{"6"}}); e == nil {
		t.Fatal("students with session was accepted")
	}
}
