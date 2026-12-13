package workflow

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"
)

type workloadFixtureRow struct {
	AssignmentID    int64  `json:"assignment_id"`
	Outcome         string `json:"outcome"`
	CandidatesKnown bool   `json:"candidates_known"`
	Candidates      int    `json:"candidates"`
	CanvasCount     *int   `json:"canvas_count"`
	Grouped         bool   `json:"grouped"`
	SkipReason      string `json:"skip_reason"`
}
type workloadFixtureCourse struct {
	ID       int64                `json:"id"`
	Nickname string               `json:"nickname"`
	Finished bool                 `json:"finished"`
	Rows     []workloadFixtureRow `json:"rows"`
}

func TestWorkloadFixture(t *testing.T) {
	var fixture struct {
		CheckedAt string `json:"checked_at"`
		Cases     []struct {
			Name     string                  `json:"name"`
			Input    []workloadFixtureCourse `json:"input"`
			Expected struct {
				State   string `json:"state"`
				Courses []struct {
					CourseID       int64  `json:"course_id"`
					CandidateCount *int   `json:"candidate_count"`
					Flagged        int    `json:"flagged_assignments"`
					State          string `json:"state"`
				} `json:"courses"`
			} `json:"expected"`
		} `json:"cases"`
	}
	data, err := os.ReadFile("testdata/workbench-workload.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	clock, err := time.Parse(time.RFC3339, fixture.CheckedAt)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			courses := make([]WorkloadCourse, 0, len(tc.Input))
			for _, c := range tc.Input {
				rows := make([]workloadRow, 0, len(c.Rows))
				for _, r := range c.Rows {
					rows = append(rows, workloadRow{summary: PullAssignmentSummary{AssignmentID: r.AssignmentID, Outcome: r.Outcome, CandidatesKnown: r.CandidatesKnown, Candidates: r.Candidates, NeedsGradingCount: r.CanvasCount, SkipReason: r.SkipReason}, grouped: r.Grouped})
				}
				courses = append(courses, reduceWorkloadCourse(c.ID, c.Nickname, rows, c.Finished))
			}
			got := makeWorkloadSnapshot(clock, courses)
			if got.CheckedAt != fixture.CheckedAt || got.State != tc.Expected.State {
				t.Fatalf("snapshot: %+v", got)
			}
			if len(got.Courses) != len(tc.Expected.Courses) {
				t.Fatal("course count")
			}
			for i, c := range got.Courses {
				want := tc.Expected.Courses[i]
				if c.CourseID != want.CourseID || c.State != want.State || c.FlaggedAssignments != want.Flagged || !reflect.DeepEqual(c.CandidateCount, want.CandidateCount) || c.Nickname != tc.Input[i].Nickname {
					t.Errorf("course: %+v want %+v", c, want)
				}
			}
			if tc.Name == "nil" && got.Courses[0].ReasonCode != "unknown_count" {
				t.Error("unknown reason")
			}
			if tc.Name == "conflict" && got.Courses[0].ReasonCode != "conflicting_rows" {
				t.Error("conflict reason")
			}
		})
	}
}

func TestWorkloadProjectionJSONAndFailure(t *testing.T) {
	c := reduceWorkloadCourse(42, "Class", []workloadRow{{summary: PullAssignmentSummary{AssignmentID: 1, Outcome: "failed"}}}, false)
	if c.State != "unavailable" || c.CandidateCount != nil || c.ReasonCode != "incomplete_discovery" {
		t.Fatalf("failure: %+v", c)
	}
	snap := makeWorkloadSnapshot(time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC), []WorkloadCourse{c})
	b, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]json.RawMessage
	if err := json.Unmarshal(b, &value); err != nil {
		t.Fatal(err)
	}
	if len(value) != 3 || value["checked_at"] == nil || value["state"] == nil || value["courses"] == nil {
		t.Fatalf("unexpected snapshot fields: %s", b)
	}
	var courses []map[string]json.RawMessage
	if err := json.Unmarshal(value["courses"], &courses); err != nil {
		t.Fatal(err)
	}
	if len(courses) != 1 || len(courses[0]) != 6 || string(courses[0]["candidate_count"]) != "null" {
		t.Fatalf("unexpected course fields: %s", b)
	}
}
