package workflow

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

const retakeQuizFile = `<QUIZFORGE_JSON>
{"version":"3.0-json","title":"Tutorial: essay","instructions":"<p>Tutorial.</p>",
 "metadata":{"canvas":{"retake_for":40,"access_code":"TUTORIAL"}},
 "items":[{"id":"Q1","type":"TF","points":1,"prompt":"True?","answer":true}],
 "rationales":[{"item_id":"Q1","rationale":"Because."}]}
</QUIZFORGE_JSON>`

func TestPushQuizCreatesPairedRetake(t *testing.T) {
	for _, private := range []bool{false, true} {
		file := retakeQuizFile
		if private {
			file = strings.Replace(file, `"retake_for":40`, `"retake_for":40,"published":false,"only_visible_to_overrides":true,"omit_from_final_grade":true,"post_to_sis":false`, 1)
		}
		var created, assignmentPut map[string]any
		creates := 0
		s, _ := workflowFixture(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/assignments/40":
				_, _ = io.WriteString(w, `{"id":40,"course_id":1,"name":"Essay Test","submission_types":["online_text_entry"]}`)
			case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/assignments":
				if q := r.URL.Query(); q.Get("per_page") != "100" || len(q["include[]"]) != 0 {
					t.Errorf("retake pairing requested unnecessary assignment data: %v", q)
				}
				_, _ = io.WriteString(w, `[{"id":40,"course_id":1,"name":"Essay Test"}]`)
			case r.Method == "GET" && r.URL.Path == "/api/quiz/v1/courses/1/quizzes":
				_, _ = io.WriteString(w, `[]`)
			case r.Method == "POST" && r.URL.Path == "/api/quiz/v1/courses/1/quizzes":
				creates++
				b, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(b, &created)
				_, _ = io.WriteString(w, `{"id":"55"}`)
			case r.Method == "POST" && r.URL.Path == "/api/quiz/v1/courses/1/quizzes/55/items":
				_, _ = io.WriteString(w, `{"id":"1"}`)
			case r.Method == "GET" && r.URL.Path == "/api/quiz/v1/courses/1/quizzes/55/items":
				_, _ = io.WriteString(w, `[]`)
			case r.Method == "PUT" && r.URL.Path == "/api/v1/courses/1/assignments/55":
				b, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(b, &assignmentPut)
				_, _ = io.WriteString(w, `{"id":55,"published":false}`)
			default:
				t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				w.WriteHeader(404)
			}
		})
		report, err := s.PushQuiz(t.Context(), "TEST", writeQF(t, file))
		if err != nil || report.Status != "completed" || report.Published {
			t.Fatalf("retake push: %+v %v", report, err)
		}
		quiz := created["quiz"].(map[string]any)
		if quiz["title"] != "Tutorial: essay" {
			t.Errorf("did not keep authored title: %v", quiz["title"])
		}
		instructions, _ := quiz["instructions"].(string)
		if retakeOriginalID(instructions) != 40 || !strings.HasPrefix(instructions, "<p>Tutorial.</p>") {
			t.Errorf("instructions must keep their text and carry the marker: %q", instructions)
		}
		qs := quiz["quiz_settings"].(map[string]any)
		if qs["require_student_access_code"] != true || qs["student_access_code"] != "TUTORIAL" {
			t.Errorf("access code not required: %v", qs)
		}
		if !private {
			if assignmentPut != nil {
				t.Fatalf("unexpected forced settings: %v", assignmentPut)
			}
			continue
		}
		fields := assignmentPut["assignment"].(map[string]any)
		if fields["only_visible_to_overrides"] != true || fields["omit_from_final_grade"] != true || fields["post_to_sis"] != false {
			t.Errorf("retake not protected: %v", fields)
		}
		if _, published := fields["published"]; published {
			t.Errorf("published:false was ignored: %v", fields)
		}
	}

}

func TestFindRetakesUsesMarkerAndUnambiguousTitle(t *testing.T) {
	original := Assignment{ID: 40, Name: "Essay"}
	twin := Assignment{ID: 41, Name: "Essay"}
	marked := Assignment{ID: 70, Name: "Retake: Essay", Description: retakeMarker(40)}
	bare := Assignment{ID: 71, Name: "Retake: Essay"}
	if got := findRetakes([]Assignment{original, marked, bare}, original); len(got) != 2 {
		t.Fatalf("expected both candidates: %+v", got)
	}
	if got := findRetakes([]Assignment{original, twin, marked, bare}, original); len(got) != 1 || got[0].ID != marked.ID {
		t.Fatalf("ambiguous title must not pair: %+v", got)
	}
}
func TestRetakeSettingsUseOrdinaryQuizRules(t *testing.T) {
	for name, canvas := range map[string]string{
		"no code":   `{"retake_for":40}`,
		"published": `{"retake_for":40,"access_code":"x","published":true}`,
		"module":    `{"retake_for":40,"access_code":"x","module_id":3}`,
		"attempts":  `{"retake_for":40,"access_code":"x","allow_multiple_attempts":true,"allowed_attempts":2}`,
	} {
		body := `{"version":"3.0-json","title":"x","metadata":{"canvas":` + canvas + `},"items":[{"id":"Q1","type":"TF","points":1,"prompt":"q","answer":true}],"rationales":[{"item_id":"Q1","rationale":"r"}]}`
		if _, err := ReadQuizForge(writeQF(t, body)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
