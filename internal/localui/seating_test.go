package localui

import (
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"canvasexpertse/internal/workspace"
)

func TestSeatingChartPageAndSave(t *testing.T) {
	if !strings.Contains(hubNavFor("Home", ""), `href="/tools/seating"`) {
		t.Fatal("Seating chart missing from the Cool tools menu")
	}
	h, root, byID := absencesHub(t)
	ana, bo := workspace.ContactKey(byID[1]), workspace.ContactKey(byID[2])
	w := hubGet(h, "/tools/seating?course=11")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `src="/_cse/seating.js"`) {
		t.Fatalf("/tools/seating = %d", w.Code)
	}
	m := regexp.MustCompile(`data-chart="([^"]*)"`).FindStringSubmatch(w.Body.String())
	if m == nil {
		t.Fatal("page has no seating state")
	}
	var state seatingState
	if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Students) != 2 || state.Chart != nil || state.Version == "" {
		t.Fatalf("state = %+v", state)
	}

	save := func(version string, seats map[string]string, origin string) *http.Response {
		in := seatingSave{Version: version,
			Room:  workspace.SeatingRoom{ID: "r1", Name: "Room 214", Items: []workspace.SeatingItem{{ID: "t1", Type: "pair", X: 100, Y: 100}}},
			Chart: workspace.SeatingClass{Room: "r1", Seats: seats, Rules: []workspace.SeatingRule{{Type: "apart", A: ana, B: bo}}}}
		b, _ := json.Marshal(in)
		return hubPost(h, "/tools/seating/save?course=11", url.Values{"request_secret": {h.secret}, "data": {string(b)}}, origin).Result()
	}
	if res := save("", map[string]string{"t1:0": ana, "t1:1": bo}, "http://evil.example"); res.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign origin = %d", res.StatusCode)
	}
	if res := save("", map[string]string{"t1:0": "https://school.example/999"}, h.origin); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("student from another class = %d", res.StatusCode)
	}
	res := save(state.Version, map[string]string{"t1:0": ana, "t1:1": bo}, h.origin)
	var out map[string]string
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != http.StatusOK || out["version"] == "" {
		t.Fatalf("save = %d %v", res.StatusCode, out)
	}
	if res := save("", map[string]string{"t1:0": bo}, h.origin); res.StatusCode != http.StatusConflict {
		t.Fatalf("stale save = %d, want 409", res.StatusCode)
	}
	store, err := workspace.OpenSeating(root)
	if err != nil {
		t.Fatal(err)
	}
	chart := store.Classes[workspace.SeatingClassKey("https://school.example", 11)]
	if chart.Seats["t1:0"] != ana || len(chart.Rules) != 1 || store.VersionFor(workspace.SeatingClassKey("https://school.example", 11)) != out["version"] {
		t.Fatalf("saved chart = %+v", chart)
	}
	if body := hubGet(h, "/tools/seating?course=11").Body.String(); !strings.Contains(body, "Room 214") {
		t.Fatal("saved room not offered back")
	}
}
