package localui

import (
	"net/http"
	"strings"
	"testing"

	"canvasexpertse/internal/workspace"
)

func TestCoolToolsMenuAndNamePicker(t *testing.T) {
	nav := hubNavFor("Home", "")
	if !strings.Contains(nav, `class="hub-menu"`) || !strings.Contains(nav, `href="/tools/names"`) {
		t.Fatalf("Cool tools menu missing: %s", nav)
	}
	if strings.Contains(hubNavFor("Cool tools", "Name picker"), `class="hub-subnav"`) {
		t.Fatal("a dropdown primary should not also render a sub-nav")
	}

	h, _, _ := absencesHub(t)
	w := hubGet(h, "/tools/names?course=11")
	if w.Code != http.StatusOK {
		t.Fatalf("/tools/names = %d", w.Code)
	}
	body := w.Body.String()
	for _, want := range []string{"data-picker-chip", `src="/_cse/name-picker.js"`, `href="/tools/names?course=11" aria-current="page"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("name picker missing %q", want)
		}
	}
	teams := hubGet(h, "/tools/teams?course=11")
	if teams.Code != http.StatusOK || !strings.Contains(teams.Body.String(), `src="/_cse/team-builder.js"`) || !strings.Contains(teams.Body.String(), `href="/tools/teams?course=11" aria-current="page"`) {
		t.Fatalf("/tools/teams = %d", teams.Code)
	}
	if !strings.Contains(nav, `href="/tools/teams"`) {
		t.Fatal("Team builder missing from the Cool tools menu")
	}
	if w := hubGet(h, "/tools/names?course=999"); w.Code != http.StatusNotFound {
		t.Fatalf("unknown course = %d, want 404", w.Code)
	}
}

func TestPickerNamesDisambiguatesSharedFirstNames(t *testing.T) {
	got := pickerNames([]workspace.Student{{Name: "Ana Lopez"}, {Name: "Ana Smith"}, {Name: "Bo Real", FirstName: "Bobby"}})
	want := []string{"Ana L.", "Ana S.", "Bobby"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("pickerNames = %v, want %v", got, want)
		}
	}
}
