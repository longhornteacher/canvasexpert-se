package workflow

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
)

const (
	readAloudQuizIntro   = "<p>Read the passage first.</p>\n"
	readAloudQuizPassage = "\n<p>At dawn, the river was <em>still rising</em>.</p>\n<p>Mira tied a blue ribbon to the bridge rail.</p>"
)

// readAloudQuiz is a QuizForge draft whose STIMULUS "river" carries the
// read-aloud marker. receipt "" omits the metadata; prompt is the
// stimulus prompt and questionPrompt the linked question.
func readAloudQuiz(receipt, prompt, questionPrompt string) string {
	meta := `"published": true`
	if receipt != "" {
		meta += fmt.Sprintf(`, "read_aloud_receipt": %q`, receipt)
	}
	return fmt.Sprintf(`<QUIZFORGE_JSON>
{
  "version": "3.0-json", "title": "River Check",
  "metadata": {"canvas": {%s}},
  "items": [
    {"id": "river", "type": "STIMULUS", "title": "The rising river", "layout": "below", "prompt": %q},
    {"id": "Q1", "type": "MC", "stimulus_id": "river", "points": 1, "prompt": %q,
     "choices": [{"id":"A","text":"The river","correct":true},{"id":"B","text":"The bridge","correct":false}]},
    {"type": "STIMULUS_END"},
    {"id": "Q2", "type": "TF", "points": 1, "prompt": "<p>Mira used a ribbon.</p>", "answer": true}
  ],
  "rationales": [
    {"item_id": "Q1", "choices": [{"id":"A","rationale":"The passage says the river was rising."},{"id":"B","rationale":"The bridge did not move."}]},
    {"item_id": "Q2", "rationale": "She tied a ribbon to the rail."}
  ]
}
</QUIZFORGE_JSON>`, meta, prompt, questionPrompt)
}

// unlinkedReadAloudQuiz closes the stimulus before its question and drops the
// question's link, leaving the passage unreferenced.
func unlinkedReadAloudQuiz(draft string) string {
	draft = strings.Replace(draft, "    {\"type\": \"STIMULUS_END\"},\n", "", 1)
	return strings.Replace(draft, `{"id": "Q1", "type": "MC", "stimulus_id": "river", `, `{"type": "STIMULUS_END"}, {"id": "Q1", "type": "MC", `, 1)
}

func readAloudQuizMarked() string {
	return readAloudQuizIntro + domain.ReadAloudMarker + readAloudQuizPassage
}

func TestQuizReadAloudValidationAndOfflineReview(t *testing.T) {
	marked := readAloudQuizMarked()
	plain := readAloudQuizIntro + readAloudQuizPassage
	ask := "<p>What was rising?</p>"
	for _, tc := range []struct {
		name, draft string
	}{
		{"marker without receipt", readAloudQuiz("", marked, ask)},
		{"receipt without marker", readAloudQuiz(readAloudTestReceipt, plain, ask)},
		{"two markers", readAloudQuiz(readAloudTestReceipt, marked+"\n"+domain.ReadAloudMarker+"\n<p>More.</p>", ask)},
		{"marker in a question prompt", readAloudQuiz(readAloudTestReceipt, plain, domain.ReadAloudMarker+"\n"+ask)},
		{"marker in instructions", strings.Replace(readAloudQuiz(readAloudTestReceipt, plain, ask), `"title": "River Check",`, fmt.Sprintf(`"title": "River Check", "instructions": %q,`, domain.ReadAloudMarker+"\n<p>Go.</p>"), 1)},
		{"marker not on its own line", readAloudQuiz(readAloudTestReceipt, "<p>Read.</p>"+domain.ReadAloudMarker+readAloudQuizPassage, ask)},
		{"stimulus not referenced", unlinkedReadAloudQuiz(readAloudQuiz(readAloudTestReceipt, marked, ask))},
		{"receipt outside courses", readAloudQuiz("drafts/river.json", marked, ask)},
		{"receipt climbing out", readAloudQuiz("courses/../secrets.json", marked, ask)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, err := ReadQuizForge(writeQF(t, tc.draft))
			if err == nil {
				_, err = q.settings()
			}
			if err == nil || !strings.Contains(err.Error(), "read_aloud_receipt") {
				t.Fatalf("expected a read-aloud validation error, got %v", err)
			}
		})
	}

	root := t.TempDir()
	writeReadAloudTestReceipt(t, root, readAloudTestUpload("https://canvas.example.edu"))
	path := writeQF(t, readAloudQuiz(readAloudTestReceipt, marked, ask))
	if q, err := ReadQuizForge(path); err != nil {
		t.Fatalf("valid read-aloud draft rejected: %v", err)
	} else if _, err = q.settings(); err != nil {
		t.Fatalf("valid read-aloud settings rejected: %v", err)
	}
	// No Client is set, so any Canvas call would panic: the review is offline.
	review, err := BuildReview(root, path)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range review.Cards[0].Facts {
		if f.Label == "Read-aloud recording" {
			found = strings.Contains(f.Value, "river.MP3") && strings.Contains(f.Value, "Canvas file 9") && strings.Contains(f.Value, "passage river")
		}
	}
	if !found {
		t.Fatalf("head card does not identify the recording and its passage: %+v", review.Cards[0].Facts)
	}
	frame := review.Cards[1].Frames[0].HTML
	if want := readAloudQuizIntro + "<p>Listen to this passage</p>\n<p>[MP3 player for river.MP3]</p>" + readAloudQuizPassage; !strings.Contains(frame, want) || strings.Contains(frame, domain.ReadAloudMarker) {
		t.Fatalf("review did not show the label and placeholder in place above the passage: %q", frame)
	}
}

// readAloudQuizFake is a fake Canvas plus New Quiz build session for a quiz
// with one read-aloud stimulus.
type readAloudQuizFake struct {
	s             *Service
	origin        string
	path          string
	receipt       CourseUploadReceipt
	requests      []string
	builderDown   bool
	fileLocked    bool
	quizCreates   int
	stimuli       []string
	itemBodies    []string
	entries       []*fakeEntry
	published     bool
	sidecarAtPOST quizSidecar
}

func (f *readAloudQuizFake) writes() []string {
	var out []string
	for _, r := range f.requests {
		if !strings.HasPrefix(r, "GET ") {
			out = append(out, r)
		}
	}
	return out
}

func newReadAloudQuizFake(t *testing.T) *readAloudQuizFake {
	t.Helper()
	f := &readAloudQuizFake{}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		f.requests = append(f.requests, r.Method+" "+r.URL.Path)
		build := r.Host == "quiz.instructure.com"
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/files/9":
			file := f.receipt.File
			file.Locked = &f.fileLocked
			_ = json.NewEncoder(w).Encode(file)
		case r.Method == "GET" && r.URL.Path == "/api/v1/courses/1/folders/4":
			_ = json.NewEncoder(w).Encode(courseAssetFolder{ID: 4, ContextID: 1, ContextType: "Course"})
		case r.Method == "GET" && r.URL.Path == "/api/quiz/v1/courses/1/quizzes":
			if f.quizCreates > 0 {
				io.WriteString(w, `[{"id":"55","title":"River Check"}]`)
				return
			}
			io.WriteString(w, `[]`)
		case r.Method == "POST" && r.URL.Path == "/api/quiz/v1/courses/1/quizzes":
			f.quizCreates++
			f.sidecarAtPOST = readSidecar(f.path)
			io.WriteString(w, `{"id":"55"}`)
		case r.Method == "GET" && r.URL.Path == "/api/quiz/v1/courses/1/quizzes/55/items":
			_ = json.NewEncoder(w).Encode(f.entries)
		case r.Method == "POST" && r.URL.Path == "/api/quiz/v1/courses/1/quizzes/55/items":
			var p map[string]map[string]any
			_ = json.NewDecoder(r.Body).Decode(&p)
			body := p["item"]["entry"].(map[string]any)["item_body"].(string)
			f.itemBodies = append(f.itemBodies, body)
			e := &fakeEntry{ID: fmt.Sprintf("i%d", len(f.entries)+1), EntryType: "Item", Position: int(p["item"]["position"].(float64)), body: body}
			f.entries = append(f.entries, e)
			_ = json.NewEncoder(w).Encode(e)
		case strings.HasSuffix(r.URL.Path, "/external_tools/sessionless_launch"):
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, `<script>window.ENV={"ACCOUNT_ID":7,"NEW_QUIZZES":{"signature":"sig","params":{"backend_url":"https://backend.instructure.com"}}};</script>`)
		case r.URL.Path == "/api/v1/jwts":
			io.WriteString(w, `{"token":"workflow-jwt"}`)
		case r.URL.Path == "/api/native/launch":
			io.WriteString(w, `{"access_token":"native-jwt","entry_path":{"resourceId":555}}`)
		case r.URL.Path == "/api/assignments/555":
			if f.builderDown {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			io.WriteString(w, `{"host":"https://quiz.instructure.com","token":"build-token","quiz_api_quiz_id":901}`)
		case build && r.Method == "POST" && r.URL.Path == "/api/quizzes/901/stimuli":
			var p map[string]map[string]any
			_ = json.NewDecoder(r.Body).Decode(&p)
			body := p["stimulus"]["body"].(string)
			f.stimuli = append(f.stimuli, body)
			f.entries = append(f.entries, &fakeEntry{body: body})
			io.WriteString(w, `{"id":"st1"}`)
		case build && r.Method == "POST" && r.URL.Path == "/api/quizzes/901/quiz_entries":
			var p map[string]map[string]any
			_ = json.NewDecoder(r.Body).Decode(&p)
			e := f.entries[len(f.entries)-1]
			e.ID, e.EntryType, e.Position = "e1", "Stimulus", int(p["quiz_entry"]["position"].(float64))
			_ = json.NewEncoder(w).Encode(e)
		case build && r.Method == "PATCH" && strings.HasPrefix(r.URL.Path, "/api/quizzes/901/quiz_entries/"):
			var p map[string]map[string]any
			_ = json.NewDecoder(r.Body).Decode(&p)
			id := strings.TrimPrefix(r.URL.Path, "/api/quizzes/901/quiz_entries/")
			for _, e := range f.entries {
				if e.ID == id {
					e.Stimulus = p["quiz_entry"]["stimulus_quiz_entry_id"].(string)
					_ = json.NewEncoder(w).Encode(e)
					return
				}
			}
			t.Errorf("attached an unknown entry %s", id)
		case r.Method == "PUT" && r.URL.Path == "/api/v1/courses/1/assignments/55":
			f.published = true
			io.WriteString(w, `{"id":55,"published":true}`)
		default:
			t.Errorf("unexpected %s %s host=%s", r.Method, r.URL.Path, r.Host)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	dest, _ := url.Parse(server.URL)
	previous := http.DefaultTransport
	http.DefaultTransport = anyHostTransport{destination: dest, base: server.Client().Transport}
	client, err := canvas.New(server.URL, "FIXTURE-ONLY-TOKEN")
	http.DefaultTransport = previous
	if err != nil {
		t.Fatal(err)
	}
	f.origin = server.URL
	f.s = &Service{Root: t.TempDir(), Client: client, Config: domain.CourseConfig{Schema: 1, Instance: server.URL, Aliases: true, Courses: []domain.Course{{Nickname: "TEST", ID: 1, Current: true}}}}
	f.receipt = readAloudTestUpload(server.URL)
	f.path = writeQF(t, readAloudQuiz(readAloudTestReceipt, readAloudQuizMarked(), "<p>What was rising?</p>"))
	return f
}

func TestQuizReadAloudRejectsUnusableReceiptBeforeAnyWrite(t *testing.T) {
	for _, tc := range []struct {
		name   string
		edit   func(*CourseUploadReceipt)
		absent bool
		locked bool
	}{
		{name: "missing receipt", absent: true},
		{name: "wrong course", edit: func(r *CourseUploadReceipt) { r.CourseID = 2 }},
		{name: "not an MP3", edit: func(r *CourseUploadReceipt) { r.File.ContentType = "audio/wav" }},
		{name: "not course-accessible in Canvas", locked: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReadAloudQuizFake(t)
			f.fileLocked = tc.locked
			if !tc.absent {
				receipt := f.receipt
				if tc.edit != nil {
					tc.edit(&receipt)
				}
				writeReadAloudTestReceipt(t, f.s.Root, receipt)
			}
			report, err := f.s.PushQuiz(t.Context(), "TEST", f.path)
			if err == nil || !strings.Contains(err.Error(), readAloudTestReceipt) || report.AssignmentID != 0 {
				t.Fatalf("unusable receipt not rejected: %+v %v", report, err)
			}
			if w := f.writes(); len(w) > 0 || f.quizCreates > 0 {
				t.Fatalf("writes before the recording was verified: %v", w)
			}
			for _, r := range f.requests {
				if !strings.Contains(r, "/files/") && !strings.Contains(r, "/folders/") {
					t.Errorf("request beyond the file check: %s", r)
				}
			}
			if _, err := os.Stat(sidecarPath(f.path)); err == nil {
				t.Errorf("sidecar written for a rejected recording")
			}
		})
	}
}

func TestQuizReadAloudPutsPlayerAbovePassageInStimulus(t *testing.T) {
	f := newReadAloudQuizFake(t)
	writeReadAloudTestReceipt(t, f.s.Root, f.receipt)
	report, err := f.s.PushQuiz(t.Context(), "TEST", f.path)
	if err != nil || report.Status != "completed" || f.quizCreates != 1 || !f.published {
		t.Fatalf("read-aloud quiz did not complete: %+v %v requests %v", report, err, f.requests)
	}
	if pin := f.sidecarAtPOST.ReadAloud; pin == nil || pin.FileID != 9 || pin.StimulusID != "river" {
		t.Fatalf("recording not pinned in the sidecar before the quiz POST: %+v", f.sidecarAtPOST)
	}
	player := `<p id="read-aloud-label">Listen to this passage</p>` + "\n" + `<audio controls="" aria-label="Listen to this passage" src="` + f.origin + `/courses/1/files/9/download?download_frd=1"></audio>`
	if want := readAloudQuizIntro + player + readAloudQuizPassage; len(f.stimuli) != 1 || f.stimuli[0] != want {
		t.Fatalf("stimulus body wrong:\n got %q\nwant %q", f.stimuli, want)
	}
	if strings.Contains(f.stimuli[0], "signature") || strings.Contains(f.stimuli[0], `C:\`) || strings.Contains(f.stimuli[0], domain.ReadAloudMarker) {
		t.Errorf("stimulus leaks a signed URL, local path or the marker: %q", f.stimuli[0])
	}
	if len(f.itemBodies) != 2 {
		t.Fatalf("expected two questions, got %d", len(f.itemBodies))
	}
	for _, b := range f.itemBodies {
		if strings.Contains(b, "<audio") || strings.Contains(b, "river was") {
			t.Errorf("question carries the player or passage: %q", b)
		}
	}
	if pin := readSidecar(f.path).ReadAloud; pin == nil || pin.FileID != 9 || pin.StimulusID != "river" {
		t.Errorf("final sidecar lost the pin: %+v", pin)
	}
}

// A builder outage stops the push before any question is added; edits to the
// recording hold the started quiz without writes; the original draft resumes
// the same quiz once the builder opens.
func TestQuizReadAloudBuilderOutageHoldsChangesAndResumes(t *testing.T) {
	f := newReadAloudQuizFake(t)
	writeReadAloudTestReceipt(t, f.s.Root, f.receipt)
	original, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	f.builderDown = true
	report, err := f.s.PushQuiz(t.Context(), "TEST", f.path)
	if err == nil || report.Status != "partial" || report.AssignmentID != 55 || f.quizCreates != 1 {
		t.Fatalf("builder outage should stop with a partial report: %+v %v", report, err)
	}
	if len(f.itemBodies) != 0 || len(f.stimuli) != 0 || f.published {
		t.Fatalf("outage wrote questions, a passage copy or published: items %d stimuli %d published %v", len(f.itemBodies), len(f.stimuli), f.published)
	}

	hold := func(name string) {
		t.Helper()
		before := len(f.requests)
		report, err := f.s.PushQuiz(t.Context(), "TEST", f.path)
		if err != nil || report.Status != "held" || report.AssignmentID != 55 || report.Message == "" {
			t.Fatalf("%s: expected held, got %+v %v", name, report, err)
		}
		if extra := f.requests[before:]; len(extra) > 0 {
			t.Fatalf("%s: held push contacted Canvas: %v", name, extra)
		}
		if pin := readSidecar(f.path).ReadAloud; pin == nil || pin.FileID != 9 {
			t.Fatalf("%s: pin lost: %+v", name, pin)
		}
	}
	changed := f.receipt
	changed.File.ID = 11
	writeReadAloudTestReceipt(t, f.s.Root, changed)
	hold("changed receipt")
	writeReadAloudTestReceipt(t, f.s.Root, f.receipt)
	if err := os.WriteFile(f.path, []byte(readAloudQuiz("", readAloudQuizIntro+readAloudQuizPassage, "<p>What was rising?</p>")), 0o644); err != nil {
		t.Fatal(err)
	}
	hold("receipt and marker removed")

	if err := os.WriteFile(f.path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	f.builderDown = false
	report, err = f.s.PushQuiz(t.Context(), "TEST", f.path)
	if err != nil || report.Status != "completed" || report.AssignmentID != 55 || f.quizCreates != 1 || !f.published {
		t.Fatalf("restored draft did not resume the same quiz: %+v %v", report, err)
	}
	if len(f.stimuli) != 1 || !strings.Contains(f.stimuli[0], "/courses/1/files/9/download") || !strings.Contains(f.stimuli[0], readAloudQuizPassage) || len(f.itemBodies) != 2 {
		t.Fatalf("resume did not build the read-aloud stimulus and questions: stimuli %q items %d", f.stimuli, len(f.itemBodies))
	}
}
