package localui

import (
	"bytes"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/platform"
	"canvasexpertse/internal/workspace"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHomeWorkbenchNoCourses(t *testing.T) {
	h := newTestHub()
	h.root = makeWorkspace(t)
	body := hubGet(h, "/").Body.String()
	for _, want := range []string{"Hand off to your TA", "Quick tools", "All active courses", "Choose courses", "Copy prompt"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestHomeWorkbenchCoursesUseIDsAndExcludeLegacyFromAggregate(t *testing.T) {
	h, root := studentsHub(t)
	config, _, err := h.readConfig()
	if err != nil {
		t.Fatal(err)
	}
	config.Courses = []domain.Course{{ID: 11, Nickname: "Same", Current: true}, {ID: 22, Nickname: "Other", Current: true}, {ID: 33, Nickname: "Legacy", Current: true, Owner: "former"}}
	if err := workspace.WriteDocument(filepath.Join(root, "context", "courses.md"), config, ""); err != nil {
		t.Fatal(err)
	}
	h.loadCredentialFn = func() (platform.Credential, error) {
		return platform.Credential{Origin: "https://school.example", Token: "test"}, nil
	}
	body := hubGet(h, "/").Body.String()
	for _, want := range []string{`data-course-id="11"`, `data-course-id="22"`, `href="https://school.example/courses/11"`, `href="/students?course=11"`, `data-prompt-scope="one of my courses"`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(body, `data-prompt-scope="Same (course ID 11), Other (course ID 22), Legacy`) {
		t.Error("legacy owner included in aggregate")
	}
}

func TestHomeNameKeyAggregateExcludesLegacyOwner(t *testing.T) {
	h, root := studentsHub(t)
	config, _, err := h.readConfig()
	if err != nil {
		t.Fatal(err)
	}
	config.Courses = []domain.Course{{ID: 11, Nickname: "Active", Current: true}, {ID: 22, Nickname: "Legacy", Current: true, Owner: "former"}}
	if err := workspace.WriteDocument(filepath.Join(root, "context", "courses.md"), config, ""); err != nil {
		t.Fatal(err)
	}
	scoped := hubGet(h, "/students/roster?course=all&scope=active").Body.String()
	if !strings.Contains(scoped, "Active") || strings.Contains(scoped, "Legacy") {
		t.Fatal("aggregate included legacy course or omitted active course")
	}
	all := hubGet(h, "/students/roster?course=all").Body.String()
	if !strings.Contains(all, "Legacy") {
		t.Fatal("existing all-courses route changed")
	}
}

func TestHomeWorkbenchCourseCountsAndDefault(t *testing.T) {
	for _, n := range []int{1, 3, 6} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			h, root := studentsHub(t)
			config, _, err := h.readConfig()
			if err != nil {
				t.Fatal(err)
			}
			for i := 1; i <= n; i++ {
				config.Courses = append(config.Courses, domain.Course{ID: int64(i), Nickname: fmt.Sprintf("Course %d %s", i, strings.Repeat("long", 30)), Current: true})
			}
			path := filepath.Join(root, "context", "courses.md")
			if err := workspace.WriteDocument(path, config, ""); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			body := hubGet(h, "/").Body.String()
			if strings.Count(body, `data-course-name="Course `) != n {
				t.Fatal("course cards missing")
			}
			if n == 1 && !strings.Contains(body, `data-course-id="1"`) {
				t.Fatal("single course missing")
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("Home changed saved courses")
			}
		})
	}
}

func TestHomeAggregateDoesNotFanOutGeneralCommands(t *testing.T) {
	h, root := studentsHub(t)
	config, _, err := h.readConfig()
	if err != nil {
		t.Fatal(err)
	}
	config.Courses = []domain.Course{{ID: 11, Nickname: "First", Current: true}, {ID: 22, Nickname: "Second", Current: true}}
	if err := workspace.WriteDocument(filepath.Join(root, "context", "courses.md"), config, ""); err != nil {
		t.Fatal(err)
	}
	page := hubGet(h, "/").Body.String()
	if !strings.Contains(page, `data-prompt-scope="one of my courses"`) || !strings.Contains(page, "TA will ask which course") {
		t.Fatal("general commands must ask for a course instead of targeting every course")
	}
}

func TestHomeHidesCanvasLinkForMismatchedCredential(t *testing.T) {
	h, root := studentsHub(t)
	config, _, err := h.readConfig()
	if err != nil {
		t.Fatal(err)
	}
	config.Courses = []domain.Course{{ID: 11, Nickname: "Class", Current: true}}
	if err := workspace.WriteDocument(filepath.Join(root, "context", "courses.md"), config, ""); err != nil {
		t.Fatal(err)
	}
	h.loadCredentialFn = func() (platform.Credential, error) {
		return platform.Credential{Origin: "https://other.example", Token: "test"}, nil
	}
	body := hubGet(h, "/").Body.String()
	if strings.Contains(body, `href="https://other.example/courses/11"`) || !strings.Contains(body, "Canvas unavailable: check Canvas and course settings") {
		t.Fatal("mismatched Canvas origin must not produce a course link")
	}
}

func TestHomeCommandRowsHaveEditablePreviews(t *testing.T) {
	h := newTestHub()
	h.root = makeWorkspace(t)
	p := filepath.Join(h.root, "context", "commands.md")
	content := "---\nschema: 1\ncommands:\n  - name: First\n    prompt: 'Make <cards> for {course} and {course}.'\n  - name: Second\n    prompt: 'No course'\n  - name: Third\n    prompt: 'Third'\n  - name: Fourth\n    prompt: 'Fourth'\n---\n"
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	body := hubGet(h, "/").Body.String()
	for _, want := range []string{"All tasks", "View prompt", "<textarea", "Reset", "Paste this into your connected AI chat. You can change it first.", "Make &lt;cards&gt; for one of my courses and one of my courses."} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestHomeIncludesWorkloadStatusAndStockScoringIdentity(t *testing.T) {
	h := newTestHub()
	h.root = makeWorkspace(t)
	body := hubGet(h, "/").Body.String()
	for _, want := range []string{`data-workload-status`, `data-workload-refresh`, `data-workload-task`, `data-stock-scoring="true"`, `/_cse/workload.js`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestHomeDoesNotTreatCustomizedScoringAsStock(t *testing.T) {
	h := newTestHub()
	h.root = makeWorkspace(t)
	p := filepath.Join(h.root, "context", "commands.md")
	content := "---\nschema: 1\ncommands:\n  - name: Scoring session\n    about: Custom description\n    prompt: 'Start a scoring session for {course}.'\n---\n"
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	body := hubGet(h, "/").Body.String()
	if !strings.Contains(body, `data-stock-scoring="false"`) || strings.Contains(body, `data-stock-scoring="true"`) {
		t.Fatal("custom scoring command treated as stock")
	}
}
