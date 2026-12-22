package workflow

import (
	"encoding/json"
	"strings"
	"testing"

	"canvasexpertse/internal/domain"
)

func TestHalfBack(t *testing.T) {
	for _, c := range []struct {
		possible, earned, want string
		changed                bool
	}{
		{"100", "78", "89", true}, {"100", "77", "89", true}, {"15", "9", "12", true}, {"15", "10", "13", true},
		{"100", "99", "100", true}, {"100", "100", "100", false}, {"100", "105", "105", false},
	} {
		got, changed := domain.HalfBack(domain.MustDecimal(c.possible), domain.MustDecimal(c.earned))
		if got.String() != c.want || changed != c.changed {
			t.Errorf("%s/%s: got %s changed=%v, want %s %v", c.earned, c.possible, got, changed, c.want, c.changed)
		}
	}
}

func TestSuggestHoldsHalfBackToCap(t *testing.T) {
	for _, c := range []struct {
		cap                    int
		possible, earned, want string
		changed                bool
	}{
		{0, "100", "50", "75", true}, {70, "100", "50", "70", true}, {70, "100", "30", "65", true},
		{70, "100", "69", "70", true}, {70, "100", "70", "70", false}, {70, "100", "80", "80", false}, {70, "15", "8", "10.5", true},
	} {
		got, changed := domain.CorrectionsPolicy{CapPercent: c.cap}.Suggest(domain.MustDecimal(c.possible), domain.MustDecimal(c.earned))
		if got.String() != c.want || changed != c.changed {
			t.Errorf("cap %d, %s/%s: got %s changed=%v", c.cap, c.earned, c.possible, got, changed)
		}
	}
}

func sub(t *testing.T, raw string) Submission {
	t.Helper()
	var s Submission
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func testMatchers(t *testing.T) correctionMatchers {
	t.Helper()
	c, err := compileCorrectionTemplate("Corrections {date}: {from} -> {to} (earned {earned})")
	if err != nil {
		t.Fatal(err)
	}
	call, err := compileCorrectionTemplate("Teacher updated {date}: {from} -> {to}")
	if err != nil {
		t.Fatal(err)
	}
	return correctionMatchers{comment: c, call: call}
}

const teacher = 9

// submission_history keeps one version per attempt, so the feed supplies the
// earlier scores.
func TestScoreChangesStartAtEarnedScore(t *testing.T) {
	version := func(score string) Submission { return sub(t, `{"entered_score":`+score+`}`) }
	for _, c := range []struct {
		name    string
		feed    []Submission
		current string
		want    string
	}{
		{"hand edit", []Submission{version("null"), version("78.0"), version("78"), version("92")}, "92", "78 92"},
		{"feed behind the submission", []Submission{version("78")}, "92", "78 92"},
		{"placeholder zero", []Submission{version("0"), version("78")}, "78", "78"},
		{"earned zero", []Submission{version("0")}, "0", "0"},
		{"score cleared", []Submission{version("78")}, "null", ""},
	} {
		var got []string
		for _, v := range scoreChanges(version(c.current), c.feed) {
			got = append(got, ratText(scoreOf(v)))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: got %v, want %s", c.name, got, c.want)
		}
	}
}

func TestDoneDetectionAndTemplate(t *testing.T) {
	m := testMatchers(t)
	s := sub(t, `{"submission_comments":[
	 {"author_id":3,"comment":"Corrections 1/2: 1 -> 2 (earned 1)"},
	 {"author_id":9,"comment":"Nice work"}]}`)
	if commentDone(teacherComments(s, teacher), m) {
		t.Fatal("student-authored or unrelated comment must not count")
	}
	s = sub(t, `{"submission_comments":[{"author_id":9,"comment":"Corrections 12/13: 78 -> 89 (earned 78)"}]}`)
	if !commentDone(teacherComments(s, teacher), m) {
		t.Fatal("matching teacher comment should be Done")
	}
	if got := RenderCorrectionTemplate("a {date} {to} {x}", map[string]string{"date": "D", "to": "89"}); got != "a D 89 {x}" {
		t.Fatalf("render: %q", got)
	}
}

var trayAssignment = Assignment{ID: 5, Name: "Daily", Points: json.Number("100")}

func trayHist(s Submission, a Assignment, teacherID int64, m correctionMatchers) (TrayRow, bool) {
	return trayRow(s, s.History, a, teacherID, m)
}

func TestTrayExplainedAndUnexplained(t *testing.T) {
	m := testMatchers(t)
	hist := func(comments string) Submission {
		return sub(t, `{"user_id":1,"assignment_id":5,"attempt":1,"entered_score":92,"graded_at":"2026-12-05T10:00:00Z","submission_history":[
		 {"entered_score":78,"graded_at":"2026-12-01T10:00:00Z"},
		 {"entered_score":92,"graded_at":"2026-12-05T10:00:00Z"}],
		 "submission_comments":[`+comments+`]}`)
	}
	row, ok := trayHist(hist(``), trayAssignment, teacher, m)
	if !ok || row.From != "78" || row.To != "92" || row.Earned != "78" || row.HalfBack != "89" || !row.DiffersFromHalfBack {
		t.Fatalf("unexplained: %+v ok=%v", row, ok)
	}
	// Comment written with the score.
	if _, ok := trayHist(hist(`{"author_id":9,"created_at":"2026-12-05T10:02:00Z","comment":"x"}`), trayAssignment, teacher, m); ok {
		t.Fatal("near comment should explain")
	}
	// Comment far from graded_at and not a template: still unexplained.
	if _, ok := trayHist(hist(`{"author_id":9,"created_at":"2026-12-06T10:00:00Z","comment":"x"}`), trayAssignment, teacher, m); !ok {
		t.Fatal("distant unrelated comment should not explain")
	}
	// A student comment never explains.
	if _, ok := trayHist(hist(`{"author_id":3,"created_at":"2026-12-05T10:01:00Z","comment":"x"}`), trayAssignment, teacher, m); !ok {
		t.Fatal("student comment should not explain")
	}
	// "My call" posted days later mentioning the same score drops out.
	if _, ok := trayHist(hist(`{"author_id":9,"created_at":"2026-12-07T10:00:00Z","comment":"Teacher updated 12/7: 78 -> 92"}`), trayAssignment, teacher, m); ok {
		t.Fatal("my-call comment should explain")
	}
	// ...but not when it names a different score.
	if _, ok := trayHist(hist(`{"author_id":9,"created_at":"2026-12-07T10:00:00Z","comment":"Teacher updated 12/7: 78 -> 85"}`), trayAssignment, teacher, m); !ok {
		t.Fatal("comment naming another score should not explain")
	}
	// Half-back score is not flagged as differing; unchanged score is no row.
	half := sub(t, `{"entered_score":89,"submission_history":[{"entered_score":78,"graded_at":"2026-12-01T10:00:00Z"},{"entered_score":89,"graded_at":"2026-12-05T10:00:00Z"}]}`)
	if r, ok := trayHist(half, trayAssignment, teacher, m); !ok || r.DiffersFromHalfBack {
		t.Fatalf("half-back hand edit: %+v", r)
	}
	same := sub(t, `{"entered_score":78,"submission_history":[{"entered_score":78,"graded_at":"2026-12-01T10:00:00Z"},{"entered_score":78,"graded_at":"2026-12-05T10:00:00Z"}]}`)
	if _, ok := trayHist(same, trayAssignment, teacher, m); ok {
		t.Fatal("unchanged score is not a change")
	}
}

func TestCorrectionMatcherAnchoredAndLiteral(t *testing.T) {
	m, _ := compileCorrectionTemplate("Score (updated) {to}.")
	if m.match("Score (updated) 89.") == nil || m.match("Score updated 89.") != nil || m.match("x Score (updated) 89. y") != nil {
		t.Fatal("template should match literally and whole-comment")
	}
	if _, err := compileCorrectionTemplate(" "); err == nil {
		t.Fatal("empty template should error")
	}
}
