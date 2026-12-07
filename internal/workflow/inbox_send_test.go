package workflow

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"canvasexpertse/internal/workspace"
)

// inboxSendFixture maps students 301 and 302 (302 is not enrolled in the
// course) and counts conversation creations.
func inboxSendFixture(t *testing.T, posts *[]map[string]any) (*Service, string, string, string) {
	t.Helper()
	s, _ := inboxFixtureService(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v1/courses/7/enrollments":
			_, _ = w.Write([]byte(`[{"user_id":301,"type":"StudentEnrollment"}]`))
		case r.URL.Path == "/api/v1/conversations" && r.Method == http.MethodPost:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			*posts = append(*posts, body)
			_, _ = w.Write([]byte(`[{"id":9007199254740995}]`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
		}
	})
	store, err := workspace.OpenStudents(s.Root)
	if err != nil {
		t.Fatal(err)
	}
	origin := s.Client.Origin()
	enrolled, err := store.Upsert(origin, 301, "Ada Lovelace", "Ada", "", "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.Upsert(origin, 302, "Grace Hopper", "Grace", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Save(); err != nil {
		t.Fatal(err)
	}
	return s, enrolled.Ref, enrolled.Alias, other.Ref
}

func TestInboxSendCreatesPrivateConversationForEnrolledStudent(t *testing.T) {
	var posts []map[string]any
	s, ref, alias, _ := inboxSendFixture(t, &posts)
	for _, name := range []string{ref, strings.ToLower(alias)} {
		posts = nil
		result, err := s.InboxSend(context.Background(), InboxSendOptions{Course: "ELA7", Students: []string{name, ref}, Subject: " Missing work ", Body: "Please see me Friday."})
		if err != nil || result.Status != "completed" || result.Recipients != 1 || len(result.Conversations) != 1 {
			t.Fatalf("send via %q failed: %+v err=%v", name, result, err)
		}
		if len(posts) != 1 {
			t.Fatalf("expected one Canvas write, got %d", len(posts))
		}
		p := posts[0]
		recipients, _ := p["recipients"].([]any)
		if len(recipients) != 1 || recipients[0] != "301" || p["subject"] != "Missing work" || p["body"] != "Please see me Friday." ||
			p["context_code"] != "course_7" || p["group_conversation"] != false || p["force_new"] != true {
			t.Fatalf("unexpected Canvas payload: %#v", p)
		}
		if _, ok := p["attachment_ids"]; ok {
			t.Fatalf("attachments must not be sent: %#v", p)
		}
	}
}

func TestInboxSendRefusesUnknownOrUnenrolledStudentsWithoutWriting(t *testing.T) {
	var posts []map[string]any
	s, ref, _, notEnrolled := inboxSendFixture(t, &posts)
	for _, names := range [][]string{{ref, "nobody"}, {ref, notEnrolled}} {
		if _, err := s.InboxSend(context.Background(), InboxSendOptions{Course: "ELA7", Students: names, Subject: "Hi", Body: "Hello"}); err == nil || !strings.Contains(err.Error(), "nothing was sent") {
			t.Fatalf("%v should hold the whole send: %v", names, err)
		}
	}
	if len(posts) != 0 {
		t.Fatalf("a held send wrote to Canvas: %v", posts)
	}
}

func TestInboxSendValidatesInputs(t *testing.T) {
	var posts []map[string]any
	s, ref, _, _ := inboxSendFixture(t, &posts)
	cases := []InboxSendOptions{
		{Course: "ELA7", Students: []string{ref}, Subject: " ", Body: "x"},
		{Course: "ELA7", Students: []string{ref}, Subject: "x", Body: " "},
		{Course: "ELA7", Subject: "x", Body: "x"},
		{Course: "NOPE", Students: []string{ref}, Subject: "x", Body: "x"},
		{Course: "ELA7", Students: []string{ref}, Subject: strings.Repeat("a", 256), Body: "x"},
	}
	for i, c := range cases {
		if _, err := s.InboxSend(context.Background(), c); err == nil {
			t.Fatalf("case %d was accepted", i)
		}
	}
	if len(posts) != 0 {
		t.Fatalf("invalid input wrote to Canvas: %v", posts)
	}
}
