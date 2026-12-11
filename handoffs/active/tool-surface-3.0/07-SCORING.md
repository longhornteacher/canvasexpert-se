# 07: Scoring states values; the Engine no longer applies grading policy

**Depends on** 02 (grade values, quiz-result save). **Kind of work:** careful; this slice changes what lands in gradebooks. Read [00-BRIEF](00-BRIEF.md) first. Make one commit per part.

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

**`comment_only.fudge_points`** (optional decimal string; only with `item_scores: true` on a New Quiz):
- **When present,** write it in the same quiz-result save as the item points. Use `set_quiz_result`'s read, merge and save code from slice 02. `"0"` clears it (sent as null).
- **Omitted** keeps the current fudge value.
- **Review fact:** when a row changes item points, omits `fudge_points`, and the current fudge is not zero, the review page shows "keeps fudge N" on that row. On a re-score the agent then sees the prior adjustment before it posts.

**`pull_work` adds per-student New Quiz result facts.** They come from the read that already captures the result version, under the student's entry:

```yaml
quiz_result:
  version: 7
  points_possible: "20"        # the quiz's own points
  score: "17.5"                # Canvas's result score, fudge included
  fudge_points: "3"            # null when none
  earned_total: "14.5"         # item points, fudge excluded
  items: [{item_id: "abc", points: "4", points_possible: "5"}]
```

The assignment's points possible is already in the packet. If the result can't be read, set `quiz_result: unknown` with a reason. That student's other facts still come through.

## B. Remove floor, minimum, not-turned-in and retake-credit logic

**Remove behavior:**
- **Floor and minimum marks:** applying `honest_effort` and `blank_work` (`post.go:818, 871, 900, 919`; `group_post.go:1552`; `new_quiz_item_scores.go:165-173, 214-222`), their validation (`domain/scoring.go:429-431, 487-495`) and their review/spread display (`review.go:324, 341, 389, 575-587`; `group_post.go:1655, 1676, 1718`; `results_spread.go:53-128`).
- **Quiz floor:** `planQuizFloor`, `priorFloorRaise`, the floor constants and the floor comment line (`new_quiz_item_scores.go:310-416`; `post.go:464-471`). Stop writing the `QuizScore` and `QuizFloorAdded` outcome fields.
- **Engine "Entered as" line:** the line and its inputs (`render.go`: `Entered`, `EnteredBlank`, the `Entered as … (why)` text).
- **Not-turned-in:**
  - recording at pull (`pull_work.go:458-516, 602-618`)
  - the `not_turned_in` operation and posting (`not_turned_in.go:96-145`, `missingPolicyHold`). Keep `courseLatePolicy`: slice 02's missing-grade note uses it.
  - its validation (`scoring.go:560-569`; `post.go:682-685`)
- **Retake credit:** the guard's call in posting (`post.go:819-823`). `retake_apply.go` itself goes in slice 08.
- **Floor and minimum lookups:** `gradeMinimums`, `effortFloor`, `courseMinimums`, once no caller remains. The parent report keeps the one legacy use below. `retake_apply`'s `effortFloor` call goes in 08. If `domain/effort_floor.go` then has only the parent report's `MinimumPoints` caller, move that function next to it and delete the rest.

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
- The agent carries each refused row forward as an explicit value the teacher confirms. It edits the row in place, so completed rows and their outcomes stay as the record.

**Family reports (`parent_report.go:262, 642-690`).** The `not_turned_in` classification becomes:
1. `late_policy_status == "missing"`: the teacher's explicit mark from `set_submission` `missing: true`. This applies **even with a positive grade**.
2. Otherwise Canvas's own `missing`, with no positive grade (unchanged).
3. Otherwise the legacy rule: a grade equal to the course's saved `minimum_grade` with no submission (`minimumGradeOnly`). This keeps reports honest for minimum grades entered before 3.0. Keep that function only for this caller, and note it in the comment.

Never infer "not turned in" from a score any other way.

## C. `late_timing` on results rows: keep the write, drop the Engine's school-time judgment

`grade.late_timing` and `late_only` rows stay. They are the scoped individual and group lateness writes that go with scoring.

**Remove:**
- `schoolTimeHold`, `absentDatesForUser`, and the `SchoolTime` provenance checks in `late_timing.go` and `group_post.go:842, 876, 1112, 1147`.
- The agent works out school time with `school_calendar` and states the result as `status` and `seconds_late`.
- `SchoolTime` stays in the type, ignored on read and no longer written.

**Keep:**
- the attempt, due-date and observed-baseline freshness holds
- the missing-Canvas-fields hold
- the excused / not-visible hold
- uncertain handling
- scoring locks

**Custom grading status.** It stays a hold in this path, with the reason changed to "Canvas has a custom grading status; to replace it, use `set_submission`, whose preview flags it."

**Automatic lateness.** Canvas sets lateness on its own when a status is null and `late` is true. Make `timingMatches` and the review compare against the actual `seconds_late`, never zero. The 3.0 bug fix in slice 02 applies here too.

## D. `check_reading` reports measurements, not verdicts

In `reading_check.go`:
- **Remove the verdict flags:**
  - `no_speech` (`:385-387`, including its early return, so the measurements still come back)
  - `stopped_early` (`:507-517`)
  - `wrong_passage` (`:518-520`)
  - the thresholds only those verdicts use (in `:22-26`). **Keep `readingRunWords`** (`:23`): the skipped and extra spans use it (`:460, 472`).
- **Remove the classification:** the `extra.kind` labels (reread / unrelated).
- **Each extra span reports `reread_share`** (`rereadShare`, `:560-572`) as a number.
- **Keep:**
  - coverage
  - matched, passage and transcript word counts
  - skipped and extra spans
  - durations and pace when timed
  - the isolated diffs
- **Add:**
  - `longest_skipped_run` (words)
  - `last_matched_position` (share of the passage)

  These are the facts the removed flags were computed from.
- **Transcripts.** An **empty** transcript returns measurements of zero with `transcript_words: 0`. A **missing** transcript (no recording or no transcript file) is that attempt's error, not a measurement. Keep the two distinct.

Docs:
- **`engine-docs/formats.md:269-315` and `docs/reading-check-spec.md:51`:** the new fields; no flags.
- **Seed `reading-check.md:47`:** the agent judges completion from the measurements and the teacher's rule.

## E. Documentation (B8)

- **Root `AGENTS.md`:** where it says to "post the honest computed assessment", add that a teacher-directed `entered_grade` may differ from it, stated in the feedback.
- **`docs/SCORING-RULES.md`:**
  - Keep every teacher rule (`:5-13`) and the posting gate.
  - Change only who applies them: the agent applies the floor and minimum as `entered_grade` with a stated reason, and enters missing-work grades with `set_submission` `missing: true` under the unsubmitted/ungraded guards.
  - Blank written items stay earned work worth 0.
- **Seed `score.md`:**
  - **Floor and minimum:** read the course's rules from `list_courses`. When the honest assessment is below the floor for an honest attempt, or the work is blank or non-effort, set `entered_grade` and state it in the feedback.
  - **Written New Quizzes:**
    - set `fudge_points` explicitly whenever item points change and the current fudge is not zero
    - learn the prior split from the previous results file's outcomes (`quiz_floor_added`) or the prior comment
    - ask the teacher when it is unknown
  - **Missing work:** `gradebook_facts` `view: turn_in` with `only: [unsubmitted]`, then `set_submission`.
  - **Lateness:** `school_calendar` math, written as `late_timing` or with `set_submission` `days_late`.
- **Seed `quizzes.md`:** the written-scoring section, the same fudge rules.
- **Seed `parent-updates.md:41, 52` and `docs/parent-update-flow.md:34`:** the explicit Missing mark and the legacy minimum rule.
- **`docs/missing-work-grade-spec.md`:** move it to `handoffs/retired/missing-work-grade/` with a dated banner saying 3.0 replaced it with `set_submission` `missing`. Fix the links that pointed to it.
- **`engine-docs/formats.md`:** the results section (`entered_grade`, `fudge_points`, retired fields), the `pull_work` `quiz_result` block, and `late_timing` without school-time provenance.
- **Capabilities:**
  - the effort floor, minimum grade, not-turned-in and reading-check entries become what they are now
  - the New Quiz written-scoring entry keeps its live evidence, adding that the fudge value is now explicit (local tests until slice 10)

## Tests

- `entered_grade`: points, percent, complete/incomplete, and refused on an incompatible type. The rubric assessment is still posted honestly. Rerun dedup works.
- `fudge_points`: absolute value, cleared with 0, omitted keeps current. Plus the review fact.
- The 17.5 regression (`new_quiz_item_scores_test.go:396-418`) becomes: the agent sets `fudge_points: "3"`; the save sends 3. No Engine unwind exists.
- `pull_work` `quiz_result` facts, including the `unknown` case.
- Old results with an incomplete `honest_effort`, `blank_work` or `not_turned_in` row are refused, listing the rows. With those rows complete, the file posts the rest.
- Parent report: an explicit Missing with a positive grade counts as not turned in; the legacy minimum still counts; a positive grade without a submission stays `unknown`.
- `late_timing` without `school_time` writes; old files with `school_time` still parse; the automatic-lateness comparison uses actual seconds.
- `check_reading`: no flags; empty versus missing transcripts; `reread_share` reported.

## Done when

- Tests, vet, diff check and the MCP check pass. The count is unchanged at **57**.
- `grep` finds no `planQuizFloor`, `priorFloorRaise`, `NotTurnedInOperation` use outside parsing and refusal, `Entered as`, `stopped_early` or `wrong_passage` outside CHANGELOG history, retired handoffs and the refusal messages.
