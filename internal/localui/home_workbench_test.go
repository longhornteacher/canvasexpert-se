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
	for _, want := range []string{"Needs support", "Quick tools", "All active courses", "Choose courses", "Pokémon ↔ Real Name"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, removed := range []string{"Copy prompt", "No open reviews right now"} {
		if strings.Contains(body, removed) {
			t.Errorf("removed Home UI remains: %q", removed)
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

func TestHomeNeedsSupportCardPrioritizesFailingMissingAndMonitored(t *testing.T) {
	h, root := studentsHub(t)
	config, _, err := h.readConfig()
	if err != nil {
		t.Fatal(err)
	}
	config.Courses = []domain.Course{{ID: 11, Nickname: "CS8", Current: true}}
	if err := workspace.WriteDocument(filepath.Join(root, "context", "courses.md"), config, ""); err != nil {
		t.Fatal(err)
	}
	store, err := workspace.OpenStudents(root)
	if err != nil {
		t.Fatal(err)
	}
	sFail, _ := store.Upsert(config.Instance, 101, "Ada Failing", "Ada", "", "")
	sMon, _ := store.Upsert(config.Instance, 102, "Ben Monitored", "Ben", "", "")
	sOk, _ := store.Upsert(config.Instance, 103, "Cara DoingFine", "Cara", "", "")
	store.Rows[1].Monitored = true
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	if err := workspace.SaveRosters(root, []workspace.CourseRoster{{Instance: config.Instance, CourseID: 11, Members: map[string][]string{sFail.Ref: nil, sMon.Ref: nil, sOk.Ref: nil}}}); err != nil {
		t.Fatal(err)
	}
	calendar := "---\nschema: 1\ntimezone: America/Chicago\nstart_date: \"2026-08-19\"\nend_date: \"2027-05-27\"\ngrading_periods:\n  - name: Term 1\n    start_date: \"2026-08-19\"\n    end_date: \"2026-10-08\"\n  - name: Term 2\n    start_date: \"2026-10-13\"\n    end_date: \"2026-12-18\"\n---\n"
	if err := os.WriteFile(filepath.Join(root, "context", "school-calendar.md"), []byte(calendar), 0o644); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(root, "courses", "CS8", "parent-updates", "20261212-run1")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	report := fmt.Sprintf(`{"schema":3,"kind":"parent_report","run_id":"20261212-run1","courses":["CS8"],"as_of":"2026-12-12T15:00:00Z","students":[{"student_ref":%q,"alias":%q,"courses":[{"course":"CS8","course_score":"62","work_due":[{"assignment_id":1,"title":"Lab 1","due_at":"2026-11-10T23:59:00Z","percent":"55","submission":"not_turned_in"},{"assignment_id":2,"title":"Lab 2","due_at":"2026-12-01T23:59:00Z","percent":"60","submission":"not_turned_in"},{"assignment_id":3,"title":"Old Term 1 Lab","due_at":"2026-09-15T23:59:00Z","percent":"40","submission":"not_turned_in"}]}]},{"student_ref":%q,"alias":%q,"courses":[{"course":"CS8","course_score":"95","work_due":[{"assignment_id":1,"title":"Lab 1","due_at":"2026-11-10T23:59:00Z","percent":"95","submission":"turned_in"}]}]}]}`, sFail.Ref, sFail.Alias, sOk.Ref, sOk.Alias)
	if err := os.WriteFile(filepath.Join(runDir, "report.json"), []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	body := hubGet(h, "/").Body.String()
	failIdx := strings.Index(body, "Ada Failing")
	monIdx := strings.Index(body, "Ben Monitored")
	if failIdx < 0 || monIdx < 0 || failIdx > monIdx {
		idx := strings.Index(body, "Needs support")
		t.Fatalf("expected failing student before monitored student: fail=%d mon=%d snippet=%q", failIdx, monIdx, body[max(0, idx):min(len(body), idx+600)])
	}
	if strings.Contains(body, "Cara DoingFine") {
		t.Fatal("student with 95% and no missing work should not be flagged in Needs support")
	}
	for _, want := range []string{"2 failing", "2 missing", "Monitored", "Term 2 · from saved reports (2026-12-12)"} {
		if !strings.Contains(body, want) {
			t.Errorf("Needs support card missing %q", want)
		}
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

func TestHomeIncludesWorkloadStatus(t *testing.T) {
	h := newTestHub()
	h.root = makeWorkspace(t)
	body := hubGet(h, "/").Body.String()
	for _, want := range []string{`data-workload-status`, `data-workload-refresh`, `/_cse/workload.js`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
}
