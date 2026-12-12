> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 07 — Finish explicit scoring values

Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md) first. Resume from 9c8eb62 or its descendants. C and D are committed. A, B and their documentation are substantially implemented in the working tree. Treat this as a review and completion pass.

1. Inspect `git status --short` and the diff. Include untracked `internal/domain/quiz_result.go`, `internal/workflow/entered_grade_test.go` and the relocated missing-work spec. Preserve the edits to the 08 playbooks.
2. Check the behavior below against the actual changes. Fix gaps and reuse existing tests. Stage by hunk where useful. Prefer separate A and B commits when both build. Keep coupled replacements together if separating them would temporarily lose work or break scoring. Include the remaining C/D docs in E.
3. Review the staged diff and run the checks below before moving to [08](08-RETIRE-POLICY-WORKFLOWS.md). Leave unrelated changes alone.

**Outcome.**
- A results row says exactly what Canvas should hold: the honest assessment, an optional different entered grade, and for written New Quizzes an absolute fudge value.
- The Engine no longer works out floors, minimum grades, retake credit or school-time lateness, and adds no policy sentence to student comments.
- The teacher's rules stay where the teacher keeps them, and the playbooks apply them.

## What stays exactly as it is

- The honest assessment and components, rubric posting and feedback rendering, including the `Score:` header and `header: none`.
- Blank and edited quiz-item handling.
- Complete-row skipping and comment text dedup.
- Uncertain outcomes.
- Scoring locks: automation only, B4.
- Group posting.
- `late_only` rows.

## A. Explicit values in results files

**`grade.entered_grade`** (optional string):
- **When set,** the grade write sends it instead of the computed assessment. Interpret it with slice 02's grade-value helper, so "50", "50%", "complete" and letters behave exactly as in `set_submission`. Share the helper; don't copy it.
- **What stays honest:** the rubric assessment and components still post as assessed, and the feedback still shows the honest score. The agent states any adjustment in its own feedback text (spec 6.2.4).
- **Review page:** show both values on the row ("assessed 30/100 · entered 50").
- **Validation:** exactly slice 02's grade-value rules. A value slice 02 holds (for example any grade on a `not_graded` assignment) is refused here. A value slice 02 passes through to Canvas (letters, for example) is Canvas's to judge, and a Canvas refusal is that row's held outcome.
- **Rerun and dedup:** compare against the entered value.

**`comment_only.fudge_points`** (optional decimal string only with `item_scores: true` on a New Quiz):
- **When present,** write it in the same quiz-result save as the item points. Use `set_quiz_result`'s read, merge and save code from slice 02. `"0"` clears it (sent as null).
- **Omitted** keeps the current fudge value.
- **Review fact:** when a row changes item points, omits `fudge_points`, and the current fudge is not zero, the review page shows "keeps fudge N" on that row. On a re-score the agent then sees the prior adjustment before it posts.

**`pull_work` adds per-student New Quiz result facts.** They come from the read that already captures the result version, under the student's entry:

```yaml
quiz_result:
  version: "7"
  points_possible: "20"        # the quiz's own points
  score: "17.5"                # Canvas's result score, fudge included
  fudge_points: "3"            # null when none
  earned_total: "14.5"         # item points, fudge excluded
  items: [{item_id: "abc", points: "4", points_possible: "5"}]
```

The assignment's points possible is already in the packet. If the result can't be read, set `quiz_result: unknown` with `quiz_result_reason`. That student's other facts still come through.

## B. Remove floor, minimum, not-turned-in and retake-credit logic

**Remove behavior:**
- Remove `honest_effort` and `blank_work` calculations, review/spread labels, the generated “Entered as” line, quiz floor planning and prior-floor unwinding. Stop producing `QuizScore` and `QuizFloorAdded`.
- Stop recording and posting `not_turned_in`. Keep `courseLatePolicy` for direct-write Missing previews.
- Remove the retake credit guard from posting. Keep `effortFloor` while `retake_apply.go` calls it. Retire both in 08. Keep only the legacy minimum calculation below for family reports.

**Keep the stored teacher rules.**
- `effort_floor`, `minimum_grade` and `late_work` stay in `context/courses.md`.
- The Courses page keeps its controls. `list_courses` returns the values.
- Change the help text to "The agent applies this when scoring" and change the Go comments to "stored teacher rule; the Engine does not act on it".
- The rules are the teacher's (`docs/SCORING-RULES.md`). Only who applies them changes.

**Old results files (B7).**
- The retired fields stay in the Go types so old files parse. That covers `honest_effort`, `blank_work`, `not_turned_in` (row and packet list), `quiz_score` and `quiz_floor_added`.
- A results file with an **incomplete** row that sets `honest_effort`, `blank_work` or a `not_turned_in` operation is refused at validation and at post. The refusal lists each such row, with its student ref and alias, and names the replacement:
  - "`honest_effort` / `blank_work` were removed in 3.0: put the grade the teacher's rule gives in `entered_grade` and say so in the feedback."
  - "`not_turned_in` rows were removed in 3.0: enter a missing-work grade with `set_submission` (`missing: true`, `expected: {unsubmitted: true, ungraded: true}`)."
- Rows with a **definite** outcome are ignored as today, so nothing that landed is re-sent.
- The agent carries each refused row forward as an explicit value the teacher confirms. Edit grade rows in place. For a retired missing-work operation, retain the original file, resolve the missing grade separately and remove only the replaced incomplete operation from the working copy. Preserve completed rows and their outcomes.

**Family reports (`parent_report.go`).** The `not_turned_in` classification becomes:
1. `late_policy_status == "missing"`: the teacher's explicit mark from `set_submission` `missing: true`. This applies **even with a positive grade**.
2. Otherwise Canvas's own `missing`, with no positive grade (unchanged).
3. Otherwise the legacy rule: a grade equal to the course's saved `minimum_grade` with no submission (`minimumGradeOnly`). This keeps reports honest for minimum grades entered before 3.0. Keep that function only for this caller, and note it in the comment.

Never infer "not turned in" from a score any other way.

## C and D — Already committed

- 9c8eb62 accepts stated timing. Preserve freshness, scope, lock and custom-status holds, read old provenance without requiring it, and compare automatic lateness using actual seconds.
- 09c365f returns reading measurements. Verify `engine-docs/formats.md`, `docs/reading-check-spec.md` and seed `reading-check.md` explain `reread_share`, `longest_skipped_run`, `last_matched_position` and the distinction between empty and missing transcripts. The agent judges completion.

## E. Documentation (B8)

- **Root `AGENTS.md`:** where it says to "post the honest computed assessment", add that a teacher-directed `entered_grade` may differ from it, stated in the feedback.
- **`docs/SCORING-RULES.md`:**
  - Keep every teacher rule and the posting gate.
  - Change only who applies them: the agent applies the floor and minimum as `entered_grade` with a stated reason, and enters missing-work grades with `set_submission` `missing: true` under the unsubmitted/ungraded guards.
  - Blank written items stay earned work worth 0.
- **Seed `score.md`:**
  - **Floor and minimum:** read the course's rules from `list_courses`. When the honest assessment is below the floor for an honest attempt, or the work is blank or non-effort, set `entered_grade` and state it in the feedback.
  - **Written New Quizzes:**
    - set `fudge_points` explicitly whenever item points change and the current fudge is not zero
    - learn the prior split from the previous results file's outcomes (`quiz_floor_added`) or the prior comment
    - ask the teacher when it is unknown
  - **Missing work:** `gradebook_facts` `view: turn_in` with `only: [unsubmitted]`, then `set_submission`.
  - **Lateness:** `school_calendar` math, written as `late_timing` or with `set_submission` `seconds_late`.
- **Seed `quizzes.md`:** the written-scoring section, the same fudge rules.
- **Seed `parent-updates.md` and `docs/parent-update-flow.md`:** the explicit Missing mark and the legacy minimum rule.
- **`docs/missing-work-grade-spec.md`:** move it to `handoffs/retired/missing-work-grade/` with a dated banner saying 3.0 replaced it with `set_submission` `missing`. Fix the links that pointed to it.
- **`engine-docs/formats.md`:** the results section (`entered_grade`, `fudge_points`, retired fields), the `pull_work` `quiz_result` block, and `late_timing` without school-time provenance.
- **Capabilities:**
  - the effort floor, minimum grade, not-turned-in and reading-check entries become what they are now
  - the New Quiz written-scoring entry keeps its live evidence, adding that the fudge value is now explicit (local tests until slice 10)

## Tests

- `entered_grade`: points, percent, complete/incomplete, and refused on an incompatible type. The rubric assessment is still posted honestly. Rerun dedup works.
- `fudge_points`: absolute value, cleared with 0, omitted keeps current. Plus the review fact.
- The 17.5 regression (`new_quiz_item_scores_test.go`) becomes: the agent sets `fudge_points: "3"`; the save sends 3. No Engine unwind exists.
- `pull_work` `quiz_result` facts, including the `unknown` case.
- Old results with an incomplete `honest_effort`, `blank_work` or `not_turned_in` row are refused, listing the rows. With those rows complete, the file posts the rest.
- Parent report: an explicit Missing with a positive grade counts as not turned in; the legacy minimum still counts; a positive grade without a submission stays `unknown`.
- `late_timing` without `school_time` writes; old files with `school_time` still parse; the automatic-lateness comparison uses actual seconds.
- `check_reading`: no flags; empty versus missing transcripts; `reread_share` reported.

## Done when

- Tests, vet, diff check and the MCP check pass. The count is unchanged at **57**.
- Check current production code for surviving floor calculations, generated feedback adjustments and reading verdicts. Allow legacy parsing, refusals, migration guidance and test fixtures.
