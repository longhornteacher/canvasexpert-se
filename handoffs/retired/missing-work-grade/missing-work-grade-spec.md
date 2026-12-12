# Retired 2026-12-12

Version 3.0 replaced this workflow with `set_submission` and `missing: true`.

# Spec: minimum grade for missing and blank work

Status: implemented in Dev 2026-12-10, local tests only; Canvas Live check pending.
Date: 2026-12-09 (revised the same day after review).

## Problem

Canvas shows two kinds of "no grade" that teachers treat differently:

1. **Not turned in.** No submission exists. The grade for it is a policy choice, not an assessment of work.
2. **Turned in, but blank or non-effort.** A submission exists with no real content.

The teacher's new rule (`Teacher_Override.md`, 2026-12-09) is that the lowest grade is 20.

Today nothing in CE-SE posts kind 1. `pull_work` and `new_quiz_work` skip a student with no submission and report "missing work has no actual submission; no automatic zero" (`unsupportedSubmission` in `internal/workflow/pull_work.go` and `internal/workflow/new_quiz_work.go`). Every missing-work grade is entered by hand.

Kind 2 conflicts with a decided rule. `SCORING-RULES.md` says blank, placeholder or accidental work gets no honest-effort floor. A blank 20 is a change to that rule, not just a new setting.

## Principle: an option the Engine carries out, never a course setting

Decided 2026-12-09: CE-SE gives teachers an option the Engine carries out on their behalf, one student and one assignment at a time, on the teacher's go-ahead. It does not change Canvas course settings or gradebook policies (late policy, missing-submission policy, grading schemes), and it never applies a grade to a whole course on its own. A teacher who does not set a minimum sees no change.

## Decided: the 20 covers both kinds

Teacher decision, 2026-12-09: work not turned in and blank or non-effort work get the same minimum. Honest attempts still get `effort_floor`, which should be at least the minimum. The resulting grade order is: nothing or blank gets the minimum, an honest attempt gets at least the floor, and anything earned above that stays as earned.

## Setting: one per-course percent

`minimum_grade` in `context/courses.md`, per course next to `effort_floor`, edited on the WebUI Courses page. It is a **percent of the assignment's points**, like `effort_floor`: 20 means 10 of 50 points, 20 of 100. It must be at least 0 and at most 100. If it is absent, CE-SE enters no minimum, as today.

Validation: when both are set, `effort_floor` must be at least `minimum_grade`; otherwise blank work could outscore an honest attempt. This is a cheap check that prevents a dishonest ordering.

## Work not turned in

- **Pull:** for the assignment being scored, the pull records each assigned student with no submission as `not_turned_in` in the packet instead of only skipping them. Excused, not-assigned and unreadable work keep their current handling. The pull reports these students by alias so the teacher sees them before scoring.
- **Not yet missing:** a student whose own due date (Canvas's `cached_due_date`, which includes personal dates) has not passed is not recorded, because the work is not late yet. An assignment with no due date is reported and not written; the teacher decides.
- **Existing grade:** a student who already has a grade on that assignment is reported and left alone. The Engine never replaces a grade the teacher entered.
- **Canvas's own policy:** if the course has Canvas's missing-submission policy turned on, Canvas already grades this work. The Engine reads that setting (`missing_submission_deduction_enabled` on the course late policy, which `timetable.go` already fetches), reports it and writes no minimum, so the two never stack. It never changes the setting.
- **Write:** a separate results operation, `operation: not-turned-in` with a `not_turned_in` body (optional `feedback`), for the whole student. It does **not** change component-level `evidence: missing`, which means one blank part scores 0 and backs the blank written-item rules (2.7.2–2.7.5). (Built as its own operation rather than an `evidence` value on a grade row: a grade row carries an attempt, components and a rubric, none of which exist here.)
- At write time the Engine checks live Canvas still has no submission and no grade and that the due date has passed, enters the percent of points as the grade, adds the row's `feedback` as a comment if there is one (no attempt named), and reports the row as `not-turned-in`, not as an assessment. The comment wording is the agent's, guided by `score.md`; the Engine writes it as given. The blank-work "Entered as N/P (class minimum)" line follows the existing floor line in Go.
- It follows the normal "report, then write on go-ahead" rule.
- The honest-effort floor never applies to this row. There is no late timing.

A known weakness: Canvas keeps an earlier score when a student later submits (see the comment after `unsupportedSubmission` in `pull_work.go`). The minimum stays and looks like an assessment until the work is scored. The next scoring pull sees the submission and the normal assessment replaces it. Whether Canvas puts the submission in Needs Grading is a live-check item.

## Blank or non-effort work

This changes the decided floor rule in `SCORING-RULES.md` ("blank, placeholder or accidental work ... gets no floor") to: such work gets the course `minimum_grade`, not `effort_floor`.

- **Judgment stays with the agent.** The agent already decides when a submission is a genuine attempt (`honest_effort: true`). It now marks blank, placeholder or non-effort work `blank_work: true` on the grade row. The two marks exclude each other. Unmarked rows behave as today.
- **Engine arithmetic is the floor's, with a different percent.** If the computed assessment is below `minimum_grade`, the Engine enters the minimum as the Canvas grade. Rubric, assessment and comment score lines stay as earned. The comment adds a line from the playbook template; the Engine fills only the numbers. If the course has no `minimum_grade`, a `blank_work` row posts as earned and the report says no minimum is set.
- **New Quizzes:** the same raise-only fudge-point path the floor uses (projected from Canvas's live total, retry-safe, only when quiz points equal assignment points, otherwise reported for SpeedGrader). The re-score unwinding reads the Engine's own earlier line the same way. The blank written-item rules (2.7.2–2.7.5) are unchanged: blank parts still score 0. When every part is blank, the minimum applies only if the agent marked `blank_work`.
- **Multiple choice** stays deterministic: no minimum, as with the floor. Open question 1 asks whether that is what the teacher wants.
- **Late work:** as with the floor, Canvas applies its late deduction to the entered grade, so a late blank submission can end below the minimum. The playbook tells the teacher when Canvas's lowest grade for late work is below `minimum_grade`; changing it is the teacher's choice in Canvas.
- **Shared group grades** do not use it, matching the floor.

## Downstream: family reports and messages

A minimum puts a positive grade on work that was not turned in. The parent-report classification (`parent_report.go`) labels a row `not_turned_in` only when there is no positive grade. A 20% row on online work would become `unknown` ("Status unavailable"). Update:

- the classification in the parent-report pull, so a Canvas missing flag, or a grade the Engine entered as a minimum for work not turned in, still counts as not turned in;
- `parent-updates.md` and `family-contact.md` wording, which already separates a policy zero from "not turned in", to cover a minimum grade.

## Files likely touched

- `internal/domain/types.go`, `validation.go`, `effort_floor.go`: course field, `blank_work` mark, `not-turned-in` row, validation and arithmetic.
- `internal/localui/courses.go` and its template: the Courses page box.
- `internal/workflow/pull_work.go`, `internal/workflow/new_quiz_work.go`: record `not_turned_in` students.
- `internal/workflow/timetable.go` (`CanvasLatePolicy`): read the missing-submission fields.
- `internal/workflow/post.go` and the New Quiz fudge-point path: write the minimum.
- `internal/workflow/parent_report.go` (the `row.Submission` switch) and its tests.
- `docs/SCORING-RULES.md`, `engine-docs/formats.md`.
- `workspace-template/playbooks/score.md` (when to mark `blank_work`, comment templates), `gradebook.md`, `parent-updates.md`, `family-contact.md`.
- `internal/localui/capabilities.go`, `docs/engine-capabilities.md`: status and review date.

Tests: the pull records `not_turned_in` only after the student's own due date; a student with an existing grade is left alone; Canvas's missing policy on means no write; the write enters the configured percent; the floor does not apply to it; a blank row below the minimum gets the minimum and one above stays; `blank_work` with `honest_effort` is rejected; `effort_floor` below `minimum_grade` is rejected; component `missing` still requires zero; New Quiz raise and re-score; parent report still says not turned in.

## Settled in review

- **Per course or per teacher:** per course, like `effort_floor`.
- **What the 20 covers:** both kinds (teacher, 2026-12-09).
- **Course settings:** CE-SE never changes them; it reads Canvas's missing-submission setting only to avoid stacking (teacher, 2026-12-09).
- **Go-ahead:** no grade is written without the teacher's go-ahead in the conversation.
- **New state vs. reusing `missing`:** separate. Component `missing` stays zero.

## Open questions

1. Should an all-blank multiple-choice quiz also get the minimum? It is deterministic today and gets no floor.

## Verification

Local tests for the Engine changes. Then a Canvas Live check in CS8 that touches only a disposable, unpublished assignment and the Test Student, with no course setting changed:

1. The Engine enters the minimum for the Test Student with no submission. Read back the grade and Canvas's `missing` flag.
2. The Test Student then submits. Check whether the minimum stays and whether the submission shows in Needs Grading.
3. A blank submission marked `blank_work` gets the minimum, on an ordinary assignment and on a New Quiz.
4. The parent-report pull still classifies the step 1 row as not turned in.

Report local tests and live results separately, per the capabilities rules.

Status 2026-12-09: not run. A read-only GET shows CS8's missing-submission policy off and the late policy on (10 per day, 30% lowest).
