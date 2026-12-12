> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 02: Direct writes, `set_submission` and `set_quiz_result`

**Depends on** 01. **Kind of work:** careful; these contracts are what the playbooks build on. Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md) first, especially B1–B6.

**Outcome.** Two direct-write tools, one per Canvas surface, replace `set_grade`, `set_late` (the branch's WIP commit), `set_fudge_points` and `set_item_score`. `clear_work` adopts the lock and group rules.

## `set_submission`: the ordinary submission endpoint

One `PUT /api/v1/courses/:course/assignments/:assignment/submissions/:user` per row, carrying only the fields the row asks for. CLI: `cse set-submission --input PATH|- [--preview]` (B1).

```go
type SetSubmissionInput struct {
	Course       string          `json:"course"`        // configured nickname
	AssignmentID int64           `json:"assignment_id"` // for a graded discussion, its assignment_id
	Rows         []SubmissionRow `json:"rows"`
	Preview      bool            `json:"preview,omitempty"`
}
type SubmissionRow struct {
	Student        string              `json:"student,omitempty"`         // B2; exactly one of student or group
	Group          string              `json:"group,omitempty"`           // B6: Canvas group ID or exact group name
	Grade          string              `json:"grade,omitempty"`           // see Grade values
	DaysLate       string              `json:"days_late,omitempty"`       // decimal 24-hour days; "0" or "none" = on time
	SecondsLate    *int64              `json:"seconds_late,omitempty"`    // exact alternative to days_late
	Excused        *bool               `json:"excused,omitempty"`         // true excuses, false removes the excuse
	Missing        bool                `json:"missing,omitempty"`         // sets Canvas's Missing status (late_policy_status=missing)
	Comment        string              `json:"comment,omitempty"`         // plain text to the student
	CommentAttempt *int                `json:"comment_attempt,omitempty"` // attach the comment to this attempt
	Expected       *SubmissionExpected `json:"expected,omitempty"`        // freshness check, see below
}
type SubmissionExpected struct {
	Attempt          *int   `json:"attempt,omitempty"`
	EnteredScore     string `json:"entered_score,omitempty"`      // decimal, or "none" for no grade
	DueAt            string `json:"due_at,omitempty"`             // the student's effective due date, RFC3339 or "none"
	SecondsLate      *int64 `json:"seconds_late,omitempty"`
	LatePolicyStatus string `json:"late_policy_status,omitempty"` // late | missing | extended | none | unset (Canvas null)
	Unsubmitted      bool   `json:"unsubmitted,omitempty"`        // nothing submitted
	Ungraded         bool   `json:"ungraded,omitempty"`           // no grade entered and not excused
}
```

**Input checks.** The checks below hold a row with the reason; nothing is written for it.
- A row names exactly one of `student` or `group`.
- A row asks for at least one of `grade`, lateness, `excused`, `missing` or `comment`.
- A row gives `days_late` or `seconds_late`, not both. Neither may be negative.
- `missing: true` is not combined with lateness or `excused: true`. To clear a Missing status, send `days_late: "none"`.
- `excused: true` is not combined with `grade` or lateness.
- `comment_attempt` appears only with `comment`.
- A grade is not negative.

A request that fails JSON decoding, or has no rows, fails as a whole.

**Assignment refusals.** These stop the whole command: anonymous or moderated grading, a closed grading period, a checkpointed discussion, a classic quiz.

**Row holds, by assignment type:**
- `grade` on a New Quiz: held, "a typed grade does not change a New Quiz result; use set_quiz_result". Lateness, excuse and comments on a New Quiz are ordinary submission fields and proceed.
- `grade` on a `not_graded` assignment is held.

**Grade values** (decision 6.2.6). `grade` passes to Canvas as `submission[posted_grade]`.

| Input | Canvas meaning | Preview shows |
|---|---|---|
| `9`, `9.5` | points | the exact points; the request also sends the top-level `prefer_points_over_scheme=true`, so a number on a letter-graded assignment means points |
| `85%` | percent of points possible | points possible × 0.85, exact |
| `complete`, `incomplete` | pass/fail | points possible, or 0 |
| anything else (`B+`, a GPA value) | the assignment's grading scheme | the requested value, with "Canvas computes the score from the grading scheme" |

After apply, the row's `observed` reports Canvas's `entered_grade`, `entered_score`, `score` and `points_deducted` from the PUT response. Canvas then applies its own late policy to the score. Clearing a grade is `clear_work`'s job; an empty `grade` means "not set".

**Lateness.** Keep `daysToSeconds` and `daysText` from `set_late.go`.
- Seconds above 0 send `late_policy_status=late` with `seconds_late_override`.
- 0 sends `late_policy_status=none`.
- **Current value:**
  - With `late_policy_status=late`: Canvas's `seconds_late`.
  - With a null status and `late: true`: Canvas's `seconds_late`, flagged `automatic_late`. Today's code shows this case as 0, which is wrong.
  - Otherwise 0.
- A row is `nothing` when the seconds match and the status already says the same thing.
- **On time, already true:** `0` or `none` on a submission with a null status that Canvas marks neither late nor missing is `nothing`. Writing `none` there would stop Canvas from marking the work late or missing on its own later.
- Flag `replaces_custom_status` when the submission has a `custom_grade_status_id`, because setting a late status clears it.

**Missing.** Sends `late_policy_status=missing`. A missing-work grade is the explicit row `{grade, missing: true, expected: {unsubmitted: true, ungraded: true}}`. Canvas then marks the work Missing, and family reports and `gradebook_facts` read it from Canvas. That status is the only missing-work evidence the Engine relies on from 3.0 (slice 07). It is `nothing` when the status is already `missing`.

**Canvas's own missing-submission grade.** When any row sets `missing: true`, read the course's late policy once with the existing `courseLatePolicy`. Add a call-level `notes` entry, not a hold:
- if the policy is on: "Canvas's own missing-submission grade is on in this course (N% deducted); these grades replace what Canvas would enter"
- if it can't be read: "Canvas's late policy could not be read"

This replaces `missingPolicyHold`, which slice 07 deletes. The teacher decides with the facts in front of them.

**Excuse.** To excuse, send `submission[excuse]=true` for each intended student; Canvas does not propagate an excuse to a group. To remove an excuse, use Canvas's submission-specific `updateSubmissionGradeStatus` GraphQL mutation; the null-status path also clears late and custom status, so show those effects in preview and flag a replaced custom status. Canvas's REST controller skips a JSON boolean false without a grade; its string false path can propagate grading to other group members. Canvas source: `app/graphql/mutations/update_submission_grade_status.rb:29-54` and `app/controllers/submissions_api_controller.rb:908-956` at `1c9f0bb`; live verification remains pending. A `grade` on a currently excused student flags `excused` and `unexcuses`, because Canvas clears the excuse when a grade is entered. For shared group grades, Canvas skips members who are already excused; they stay excused and carry `kept_excused` (B6). A single-student row with `excused: false` plus a grade, lateness, `missing` or a comment runs in order, like a group row: the excuse removal first, then the grade, lateness or Missing write, then the comment, and a step that is held, fails or is uncertain stops the later steps (developer decision 2026-12-11).

**Comment.** Sends `comment[text_comment]`, plus `comment[attempt]` when `comment_attempt` is given, plus `comment[group_comment]=true` on a group row (B6). Apply B5's duplicate check per row.

**Freshness.** Checks run in the order of brief B5: identity, then already done, then freshness, then write.
- `expected.attempt` is identity: it must equal the submission's attempt, even when the row would otherwise be `nothing`.
- The other `expected` fields are the baseline. They are compared only when the row still needs a write; a row whose requested changes are all already in Canvas is `nothing`, even though a successful apply changed its `entered_score` or status. Omitted fields are not compared.

The baseline comparisons:
- `entered_score`: exact decimal, `none` = null.
- `due_at`: `cached_due_date`, `none` = null.
- `seconds_late`.
- `late_policy_status`: `unset` = null.
- `unsubmitted`: no `submitted_at` and workflow state `unsubmitted`.
- `ungraded`: `entered_score` and `grade` both null, and not excused.

On a mismatch, the row is held with "changed since: <field> is now <value>". The preview runs the same comparison, so a stale row shows held before the teacher approves anything.

**Reads, once per command:**
- the assignment
- active enrollments
- `Submissions(..., detailed=true)`, which includes comments
- for a group assignment, its group set's groups and memberships

**Flags (B3):**
- `locked` (B4)
- `excused`, `unexcuses`, `kept_excused` (B6)
- `lowers_grade`: both values numeric and the new one lower
- `above_points_possible`
- `replaces_custom_status`, `automatic_late`
- `group_write` (B6)

## `set_quiz_result`: the New Quiz result

CLI: `cse set-quiz-result --input PATH|- [--preview]`.

```go
type SetQuizResultInput struct {
	Course       string          `json:"course"`
	AssignmentID int64           `json:"assignment_id"` // the New Quiz's assignment ID
	Rows         []QuizResultRow `json:"rows"`
	Preview      bool            `json:"preview,omitempty"`
}
type QuizResultRow struct {
	Student         string           `json:"student"`
	Attempt         *int             `json:"attempt,omitempty"`          // must equal the live attempt; omitted = latest
	ExpectedVersion string           `json:"expected_version,omitempty"` // from pull_work or this tool's preview
	FudgePoints     string           `json:"fudge_points,omitempty"`     // absolute, quiz points; "0" removes them; empty keeps
	Items           []QuizItemChange `json:"items,omitempty"`
}
type QuizItemChange struct {
	ItemID  string  `json:"item_id"`           // the result's item ID, as pull_work reports it
	Points  string  `json:"points"`            // absolute points the item should hold
	Comment *string `json:"comment,omitempty"` // omitted keeps the item comment; "" clears it
}
```

**Write path.** Merge `SetFudgePoints` (`fudge_points.go`) and `SetItemScores` (`item_score_manual.go`) into one path:
1. Read the result once.
2. Merge the requested item points, item comments and fudge into what was read.
3. Save once per student.

Everything else stays as read: unnamed items, unnamed comments, fudge points when `fudge_points` is empty. Fudge `0` is sent as `null`, as today. A row asks for at least one of `fudge_points` or `items`.

**Version.** Use `quizResultVersion` (`new_quiz_item_scores.go`). The preview reports each row's current `version`. On apply, follow brief B5's order. The row's `attempt` is identity. If every item's points and comment and the fudge value already match, the row is `nothing`, even though an earlier successful save changed the version. Otherwise a given `expected_version` that no longer matches holds the row: "saved in SpeedGrader since; pull again".

**Holds:**
- unknown or duplicate student
- no submission, or no quiz attempt
- attempt mismatch, version mismatch
- an item not in the student's result ("a blank answer has no row and already counts 0")
- an unreadable result, or unreadable fudge points
- negative item points
- a Canvas refusal

**Refusals:** not a New Quiz; anonymous or moderated grading; a closed grading period.

**Flags:**
- `locked`, `excused`
- `lowers_grade`: the new quiz total is lower
- `above_points_possible`: an item above its maximum, or a total above the quiz's points
- `scales_differ`: the quiz's points possible differ from the assignment's; report both totals

**Observed after apply:** the quiz total Canvas returns and the gradebook score. Keep the existing short wait for the gradebook to follow the quiz.

## `clear_work` alignment

- Locks become the `locked` flag, not a hold (B4).
- **Excused students keep the excuse.** An excused submission has no grade, so no grade write is sent for it. Its teacher comments are still deleted, and the row carries the `excused` flag.
- A shared group grade is no longer refused. `clear_work` already targets every student, so it clears each group once (B6) and lists the members. Teacher comments are deleted per submission, as today.
- **The report takes the B3 shape:**
  - `rows` replaces today's `students` key (`clear_work.go:12-32`)
  - statuses are `change`/`nothing`/`held` in preview, `changed`/`nothing`/`held`/`uncertain` on apply, in place of `clear`/`cleared`
  - update its MCP description, `engine-docs/formats.md` and the tests to match
- Everything else stays.

## Remove

- **MCP:** the `set_grade`, `set_late`, `set_fudge_points` and `set_item_score` registrations, their input structs, and their names in `externalTool`.
- **CLI:** `set-grade`, `set-late`, `fudge-points`, `item-score`: help lines in `cmd/cse/main.go`, the `known` map, the `remote.go` arities and cases.
- **Workflow:** `set_grade.go`, `set_late.go`, `fudge_points.go`, `item_score_manual.go`. They become `set_submission.go` and `set_quiz_result.go`. Move what is reusable (holds, conversions, merge logic) and its tests.
- **CHANGELOG:** the `Unreleased` lines for `set-grade` and `set-late` (never shipped). Replace them with one line each for `set_submission` and `set_quiz_result`.

## Add

- B1's input-file helper in `internal/mcpserver`, and the `--input` reader in `cmd/cse`. This slice is their first user.
- MCP registrations for `set_submission` and `set_quiz_result`, both destructive, both external. Description: what it writes, its inputs, its holds. No conduct advice (slice 09 trims the rest). Run them through `s.longCommand`, so a repeated call with the same input joins the running job.
- Add `set-submission` and `set-quiz-result` to the batch list in `exit3Outcome` (`internal/mcpserver/server.go`). A held row then reports `partial`, not `held`.

## Documentation (B8)

- **`workspace-template/playbooks/score.md`:** the direct-grade and Days Late paragraphs (currently naming `set_grade`, `set_fudge_points`, `set_late`) now name the new tools. Show the preview to the teacher, then apply.
- **`gradebook.md`, `docs/SCORING-RULES.md`:** every mention of the four old tools.
- **`engine-docs/formats.md`:** a short "Direct-write inputs" section with the two JSON shapes.
- **Decision 6.2.7:**
  - In seed `review.md` and root `AGENTS.md` (the "Student-facing content … goes through the agentic review" paragraph), say that short comments on direct writes (`set_submission`, `set_quiz_result`) skip the reviewers. The teacher sees the exact text in the preview.
  - Scoring feedback through `post_results` keeps the review.
- **Capabilities:** one entry each for `set_submission` and `set_quiz_result`, replacing the set-grade, set-late, fudge-points and item-score entries. `set_quiz_result` may cite the live-checked `set_fudge_points` write path (CS8, 2026-12-06) for its fudge write only.

## Tests

One focused fake-Canvas test per rule:
- **`set_submission`:**
  - preview writes nothing
  - a numeric grade sends only `posted_grade` and `prefer_points_over_scheme`
  - `85%` and `complete` are computed in the preview, and a letter grade passes through
  - fractional `days_late` and `none`
  - `missing: true` with a grade and the unsubmitted/ungraded guards sends both; `missing` plus `days_late` is held
  - automatic lateness shows its real seconds with `automatic_late`
  - `excused` plus grade is held
  - `excused: false` sends the excuse removal
  - a grade on an excused student flags `unexcuses` and writes
  - `locked` flags but does not hold
  - a duplicate student holds both rows and writes nothing
  - a group row writes once with `group_comment` and lists the members
  - partial-member student rows are held, and all members with identical values collapse into one write; their differing comments go to each student individually, without `group_comment`
  - a group row on a per-student assignment is held
  - each `expected` mismatch holds, including `unsubmitted` and `ungraded`
  - a rerun writes nothing, and the comment is not repeated
  - **retry order:** rerunning the same input, with its original `expected.entered_score`, after a successful apply is `nothing`, not held. The same input, after Canvas got a different grade since the preview, is held.
  - a different `expected.attempt` holds even when the requested grade is already present
  - a timeout is `uncertain`
  - a New Quiz holds `grade` but sends a comment
- **`set_quiz_result`:**
  - items and fudge go in one save
  - fudge `0` sends null
  - unnamed items and comments are preserved
  - a missing item, a version mismatch and an attempt mismatch are each held
  - a rerun after a successful save, with the old `expected_version`, is `nothing`
  - `scales_differ`
  - `locked` flags but does not hold
- **`clear_work`:** a lock flags but does not hold; a group grade clears once per group.
- **B1:** the same input gives the same file path and arguments; preview and apply give different ones.

## Done when

- Tests, vet, diff check and the MCP check pass. The tool count is 71 − 4 + 2 = **69**.
- No file mentions `set_grade`, `set_late`, `set_fudge_points`, `set_item_score`, `fudge-points` or `item-score`, except CHANGELOG history and retired handoffs.
