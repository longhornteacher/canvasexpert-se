package workflow

import (
	"reflect"
	"time"
)

// WorkloadSnapshot contains aggregate discovery facts, without student or assignment details.
type WorkloadSnapshot struct {
	CheckedAt string           `json:"checked_at"`
	State     string           `json:"state"`
	Courses   []WorkloadCourse `json:"courses"`
}
type WorkloadCourse struct {
	CourseID           int64  `json:"course_id"`
	Nickname           string `json:"nickname"`
	State              string `json:"state"`
	CandidateCount     *int   `json:"candidate_count"`
	FlaggedAssignments int    `json:"flagged_assignments"`
	ReasonCode         string `json:"reason_code,omitempty"`
}
type workloadRow struct {
	summary PullAssignmentSummary
	grouped bool
}
type workloadFact struct {
	outcome string
	known   bool
	count   int
	canvas  *int
	grouped bool
	skip    string
	closed  bool
}

func reduceWorkloadCourse(id int64, nickname string, rows []workloadRow, finished bool) WorkloadCourse {
	out := WorkloadCourse{CourseID: id, Nickname: nickname, State: "complete"}
	total := 0
	known := true
	usable := finished && len(rows) == 0
	facts := map[int64]workloadFact{}
	flagged := map[int64]bool{}
	for _, row := range rows {
		s := row.summary
		fact := workloadFact{s.Outcome, s.CandidatesKnown, s.Candidates, s.NeedsGradingCount, row.grouped, s.SkipReason, s.ClosedGradingPeriod}
		if old, ok := facts[s.AssignmentID]; ok {
			if !reflect.DeepEqual(old, fact) {
				if !flagged[s.AssignmentID] {
					out.FlaggedAssignments++
					flagged[s.AssignmentID] = true
				}
				out.State = "partial"
				out.ReasonCode = "conflicting_rows"
				known = false
			}
			continue
		}
		facts[s.AssignmentID] = fact
		if s.ClosedGradingPeriod || (s.Outcome == "skipped" && (s.SkipReason == NoUnlockedScoringWork || s.SkipReason == "Canvas reports no work needing grading" || s.SkipReason == "closed grading period, not pulled")) {
			usable = true
			continue
		}
		if s.Outcome != "listed" {
			out.State = "partial"
			if out.ReasonCode == "" {
				out.ReasonCode = "incomplete_discovery"
			}
			known = false
			continue
		}
		usable = true
		if s.CandidatesKnown {
			if s.Candidates > 0 {
				out.FlaggedAssignments++
				flagged[s.AssignmentID] = true
				if row.grouped {
					known = false
				} else {
					total += s.Candidates
				}
			}
			continue
		}
		if s.NeedsGradingCount == nil {
			out.FlaggedAssignments++
			flagged[s.AssignmentID] = true
			out.State = "partial"
			if out.ReasonCode == "" {
				out.ReasonCode = "unknown_count"
			}
			known = false
			continue
		}
		if *s.NeedsGradingCount > 0 {
			out.FlaggedAssignments++
			flagged[s.AssignmentID] = true
			known = false
		}
	}
	if !finished {
		out.State = "partial"
		if out.ReasonCode == "" {
			out.ReasonCode = "incomplete_discovery"
		}
		known = false
	}
	if !usable {
		out.State = "unavailable"
		out.ReasonCode = "incomplete_discovery"
		known = false
	}
	if known {
		out.CandidateCount = &total
	}
	return out
}
func makeWorkloadSnapshot(now time.Time, courses []WorkloadCourse) WorkloadSnapshot {
	if courses == nil {
		courses = []WorkloadCourse{}
	}
	out := WorkloadSnapshot{CheckedAt: now.UTC().Format(time.RFC3339), State: "complete", Courses: courses}
	usable := 0
	for _, c := range courses {
		if c.State != "unavailable" {
			usable++
		}
		if c.State != "complete" {
			out.State = "partial"
		}
	}
	if usable == 0 {
		out.State = "unavailable"
	}
	return out
}
