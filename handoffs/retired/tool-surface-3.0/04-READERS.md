> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 04: Readers, `school_calendar` and `gradebook_facts`

**Depends on** 01. **Kind of work:** careful. These two reads replace the read halves of five policy workflows, so slice 08 can retire those workflows. Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md) first.

**Outcome.** The agent can get, cheaply and without student work:
- calendar math and saved timing facts, from the local calendar;
- every gradebook fact a lateness, dates, carry or retake decision needs, from Canvas.

`work_habits` retires into `gradebook_facts`.

Both tools take their input through B1: `cse school-calendar --input PATH|-` and `cse gradebook-facts --input PATH|-`. `school_calendar` is registered with `addReadTool` and makes no Canvas call. `gradebook_facts` writes files under `courses/` for large results, so it is registered like `pull_parent_report`: an action tool, not destructive, external (open world). It runs through `longCommand`.

## `school_calendar`: local facts and calendar math

```go
type SchoolCalendarInput struct {
	Course   string         `json:"course,omitempty"`   // required with students or roster
	Students []string       `json:"students,omitempty"` // refs or aliases (B2, resolved locally)
	Roster   bool           `json:"roster,omitempty"`   // every student on the course's saved roster
	From     string         `json:"from,omitempty"`     // YYYY-MM-DD, required with students or roster
	Through  string         `json:"through,omitempty"`  // YYYY-MM-DD, inclusive
	Math     []CalendarCalc `json:"math,omitempty"`
}
type CalendarCalc struct {
	ID           string   `json:"id"`                      // the caller's label, echoed back
	Op           string   `json:"op"`                      // school_time | school_dates | shift_days
	Start        string   `json:"start"`                   // RFC3339 for school_time and shift_days; YYYY-MM-DD for school_dates
	End          string   `json:"end,omitempty"`           // school_time: RFC3339; school_dates: YYYY-MM-DD
	Days         *int     `json:"days,omitempty"`          // shift_days only; may be 0 or negative
	ExcludeDates []string `json:"exclude_dates,omitempty"` // YYYY-MM-DD treated as non-school days (e.g. a student's absences)
}
```

**Always returned:**
- `timezone`
- calendar `start_date`, `end_date`
- `grading_periods` (name, start, end) and `current_period`
- `closures`: date ranges, from `context/school-calendar.md` via `workspace.ReadSchoolCalendar`

**Students** (when `students` or `roster` is given), one entry each:
- `student_ref`, `alias`
- `absences`: dates in [from, through], from `.cse/absences.csv` via `AbsenceStore.Dates`
- `extra_time_days`, `extra_time_percent`: the saved deadline settings from `.cse/students.csv`, null when unset

The roster comes from the saved course roster (`workspace.ReadRosters`). Report its `roster_as_of`, or `roster: unavailable` when none is saved. Student identity storage alone does not mean course membership.

**Never returned:**
- New Quiz accommodations (extra minutes, fewer choices). They stay inside the Engine, behind `set_quiz_accommodations` `from_saved` and quiz publication.
- Real names, at any time.

**Math.** Each calculation returns `{id, ...result}`, or `{id, error}` without failing the call.
- **`school_time`:** `CountSchoolTime(start, end)` on the calendar with `ExcludeDates` added as non-school days (`WithAbsences`). Returns `status`, `seconds_late`, `skipped_dates`.
- **`school_dates`:** the school days from `start` through `end` inclusive, minus exclusions (`SchoolDaysBetween`). Returns `dates` and `count`.
- **`shift_days`:** returns `result` as RFC3339 in the calendar's timezone, keeping the wall-clock time of `start`. The local date of `start` is the base.
  - `days > 0`: the Nth school day after the base.
  - `days = 0`: the base itself if it is a school day, otherwise the next school day. That is how "a deadline on an absence moves to the next day back" is expressed.
  - `days < 0`: the Nth school day before the base.

  Extend `SchoolCalendar.AddSchoolDays`, which today refuses `n < 1`, so existing callers keep their behavior. A result outside the calendar's range is an error for that calculation.

**Tests:** zero, positive and negative shifts across a weekend and a closure, with exclusions; a DST week keeping wall time; `school_time` with exclusions; roster unavailable; a student with no saved settings; no quiz accommodation field in any output.

## `gradebook_facts`: compact Canvas facts

```go
type GradebookFactsInput struct {
	Course        string   `json:"course"`
	Period        string   `json:"period,omitempty"`         // a grading period name from the school calendar
	From          string   `json:"from,omitempty"`           // YYYY-MM-DD local, inclusive
	Through       string   `json:"through,omitempty"`        // YYYY-MM-DD local, inclusive
	AssignmentIDs []int64  `json:"assignment_ids,omitempty"` // explicit; may include unpublished or undated work
	Students      []string `json:"students,omitempty"`       // refs or aliases; default all active students
	View          string   `json:"view"`                     // scores | timing | dates | turn_in
	Only          []string `json:"only,omitempty"`           // row filters, see below
	GradedSince   string   `json:"graded_since,omitempty"`   // RFC3339 or YYYY-MM-DD; keeps rows graded at or after it
	History       bool     `json:"history,omitempty"`        // timing view: every attempt's number and submitted_at
	Overrides     bool     `json:"overrides,omitempty"`      // add each assignment's overrides
}
```

**Scope.** Exactly one of `period`, `from`/`through`, or `assignment_ids`.
- A period or range selects published assignments whose base due date, or any override due date, falls in the inclusive local range.
- Explicit IDs are taken as given.

**Reads.** Reuse what exists:
- the bulk paginated course submissions read and its per-assignment fallback (`courseSubmissions`, `parentSubmissionResolver` in `parent_report.go:401, 410`). Call them; don't move them, since family reports use them too.
- `StudentEnrollments` for active students and enrollment `created_at`
- `Assignments` once
- overrides per assignment only when the `dates` view or `overrides` needs them
- history only when `history` is set

No submission bodies, attachments or comments are read.

**Identity.** Rows carry `student_ref`; a `students` table maps each ref to its alias. Real names never appear (B2). Override titles are dropped, because Canvas often puts student names in them.

**Columnar output.** A shared column list is about 2.4× smaller than repeating keys. That was measured on a synthetic 30×30 course (148 KB against 353 KB).

```json
{
  "course": "CS8", "view": "timing", "as_of": "2026-12-11T15:04:05Z", "timezone": "America/Chicago",
  "scope": {"period": "Q2"}, "filters": {"only": ["late"]},
  "students": {"columns": ["student_ref", "alias"], "rows": [["s-7f3a", "Pikachu"]]},
  "assignments": {"columns": ["id", "title", "..."], "rows": [[3700001, "Essay 2", "..."]]},
  "rows": {"columns": ["assignment_id", "student_ref", "..."], "rows": [[3700001, "s-7f3a", "..."]]},
  "coverage": {"assignments": 12, "students": 28, "rows": 6, "rows_filtered_out": 330, "gaps": []}
}
```

- A Canvas `null` is JSON `null`.
- A field Canvas did not return is the string `"unknown"`. The `*Known` / `*Present` flags on `Submission` say which.
- `coverage.gaps` names anything incomplete, for example:
  - "effective lock dates unknown for 3 rows"
  - "2 assignments read per-assignment after the bulk read failed"
  - "roster changed during read"

**Assignment columns (every view):**
- `id`, `title`, `points_possible`, `grading_type`, `assignment_group_id`
- `published`, `new_quiz`
- `group_category_id`, `grade_group_students_individually`
- `only_visible_to_overrides`, `omit_from_final_grade`
- `post_manually` (Canvas's `post_manually` field, `"unknown"` if absent)
- `created_at`, base `unlock_at`, `due_at`, `lock_at`
- `anonymous`, `moderated`, `in_closed_grading_period`
- `retake_of`: the original's ID from the pairing marker (`retakeOriginalID` in `retake.go`), or null

**Row columns by view.** Every view starts with `assignment_id`, `student_ref`.

| View | Columns |
|---|---|
| `scores` | `entered_score`, `entered_grade`, `score`, `points_deducted`, `excused`, `missing`, `late_policy_status`, `workflow_state`, `attempt`, `submitted_at`, `graded_at`, `posted_at`, `custom_status` (boolean) |
| `timing` | `due_at` (effective: `cached_due_date`), `attempt`, `submitted_at`, `late`, `late_policy_status`, `seconds_late`, `missing`, `excused`, `custom_status`; with `history`, `attempts` as `[[attempt, submitted_at], ...]` |
| `dates` | effective `unlock_at`, `due_at`, `lock_at`; `source` (`student`, `section`, `group`, `base`); `override_id`; `override_students` (how many students share that override; 1 means the student's own); `visible`; `canvas_due_at` when Canvas's `cached_due_date` disagrees with the computed due date |
| `turn_in` | `due_at`, `submitted_at`, `submission_types` (from the assignment), `late`, `missing`, `excused`, `late_policy_status`, `graded` (boolean), `before_enrollment` (due before the student's enrollment began) |

**Effective dates** (`dates` view). This logic lives in one helper that slice 05 reuses. Canvas gives a student the **most lenient** date among every override that covers them: their own ad hoc override, their sections' and their group's. Field by field:
- `due_at`: the latest
- `unlock_at`: the earliest
- `lock_at`: the latest

An override field set to null (no date) counts as most lenient. A field that no covering override sets comes from the base. Base dates apply alone only when no override covers the student.

- **Report:** `source` and `override_id` for the override that supplied the due date (`base` when none did), and `canvas_due_at` whenever Canvas's `cached_due_date` disagrees with the computed due date. If this model of Canvas is wrong somewhere, that disagreement shows it rather than hiding it.
- **Verification:** slice 10 check 4 observes the rule live. Until then it is the documented "latest due date wins" behavior, extended field by field.

**Filters** (`only`, matched with OR):
- `late`: `late` true, or status `late`
- `missing`: `missing` true, or status `missing`
- `unsubmitted`: no `submitted_at`
- `ungraded`: no entered score, and not excused
- `excused`
- `resubmitted`: attempt above 1

`graded_since` combines with `only` by AND. `students` narrows rows. `coverage.rows_filtered_out` counts what the filters dropped.

**Size.**
- When the serialized result is at most **48 KB**, return it inline.
- Otherwise write one JSON file per assignment (same shape, that assignment's rows) and a `manifest.json` under `courses/<course>/gradebook-facts/<UTC run id>/`. The inline result then carries `coverage`, the `students` and `assignments` tables, and the manifest: file path and row count per assignment.
- Each file stays under `read_workspace_file`'s 1 MiB limit.

## Retire `work_habits`

- Remove the MCP tool, CLI `work-habits`, the workflow and its packet type, and their tests.
- Carry these into `gradebook_facts`: enrollment clipping (`before_enrollment`) and the offline-versus-unknown distinction (`submission_types` plus `submitted_at`). The bulk read stays where it is (above).
- `minimumGradeOnly` callers go in slice 07. Don't port `work_habits`' use of it.
- Family reports keep their own reader (`pull_parent_report`). Don't merge them.

## Documentation (B8)

- **`docs/mcp-adapter.md`, `engine-docs/formats.md`:** the two input shapes, the output shape and the column lists.
- **Capabilities:** one entry each, local tests only. Remove the work-habits entry.
- **Seed playbooks** that named `work_habits`: point to `gradebook_facts` with `view: turn_in`.

The lateness, dates, carry and retake procedures are rewritten in slice 08, not here.

## Tests

- One synthetic 30-student × 30-assignment fixture:
  - assert the `timing` result for a period, with no filter, goes to files
  - assert `only: ["late"]` comes back inline
  - assert no real name, comment or override title appears anywhere
- Effective dates:
  - own override alone
  - own override plus a section override with a later due date (the section's due date wins)
  - the earliest unlock
  - a null lock as most lenient
  - a field no covering override sets (comes from the base)
- `"unknown"` versus `null`.
- Each filter once.
- Explicit IDs include an unpublished, undated assignment.
- `before_enrollment`.

## Done when

- Tests, vet, diff check and the MCP check pass: 57 + 2 − 1 = **58** tools.
- No file names `work_habits` or `work-habits` outside CHANGELOG history and retired handoffs.
