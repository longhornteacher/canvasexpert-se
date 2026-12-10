# Spec: minimum grade for missing and blank work

Status: proposed; scope decided 2026-12-09. Not implemented.
Date: 2026-12-09 (revised the same day after review).

## Problem

Canvas shows two kinds of "no grade" that teachers treat differently:

1. **Not turned in.** No submission exists. The grade for it is a policy choice, not an assessment of work.
2. **Turned in, but blank or non-effort.** A submission exists with no real content.

The teacher's new rule (`Teacher_Override.md`, 2026-12-09) is that the lowest grade is 20.

Today nothing in CE-SE posts kind 1. `pull_work` and `new_quiz_work` skip a student with no submission and report "missing work has no actual submission; no automatic zero" (`unsupportedSubmission` in `internal/workflow/pull_work.go` and `internal/workflow/new_quiz_work.go`). Every missing-work grade is entered by hand.

Kind 2 conflicts with a decided rule. `SCORING-RULES.md` says blank, placeholder or accidental work gets no honest-effort floor. A blank 20 is a change to that rule, not just a new setting.

## Decided: the 20 covers both kinds

Teacher decision, 2026-12-09: work not turned in and blank or non-effort work get the same minimum. Honest attempts still get `effort_floor`, which should be at least the minimum. The resulting grade order is: nothing or blank gets the minimum, an honest attempt gets at least the floor, and anything earned above that stays as earned.

Kind 1 (not turned in) is handled by Canvas's own policy (preferred) or the Engine fallback, below. Kind 2 (blank) always needs the Engine, because a submission exists and Canvas's missing policy does not touch it. See "Blank or non-effort work".

## Setting: one per-course percent

`minimum_grade` in `context/courses.md`, per course next to `effort_floor`, edited on the WebUI Courses page. It is a **percent of the assignment's points**, like `effort_floor`: 20 means 10 of 50 points, 20 of 100. It must be at least 0 and at most 100. If it is absent, CE-SE enters no minimum, as today.

Validation: when both are set, `effort_floor` must be at least `minimum_grade`; otherwise blank work could outscore an honest attempt. This is a cheap check that prevents a dishonest ordering.

The same value drives both kinds. With the preferred path, the Engine compares it with Canvas's missing-submission setting and reports any mismatch.

## Preferred path: Canvas's own missing-submission policy

Canvas has a course setting for this: Gradebook settings, Late Policies, "Automatically apply grade for missing submissions". The course late policy stores it as `missing_submission_deduction_enabled` and `missing_submission_deduction`, a percent deducted. A deduction of 80 gives a missing submission 20%.

Why prefer it:

- Canvas applies it to every missing submission without anyone opening a scoring session. The Engine path only reaches a student when the teacher scores that assignment.
- Canvas keeps its own missing flag, so the grade reads as a policy grade in Canvas rather than as an assessment.
- It needs no new evidence state, results operation or write path.

What CE-SE would do:

- **Engine (facts only):** report the course's missing-submission setting next to the late policy it already reads (the read-only CS8 check, `engine-capabilities.md`, grading timetable row). It reports whether the setting is on and the resulting percent.
- **Playbook:** in `gradebook.md`, explain the setting in plain terms and tell the agent to compare it with the teacher's stated minimum. If they differ, tell the teacher where to change it in Canvas, or change it on the teacher's go-ahead, if the live check shows the Engine can write it safely (below).
- **Scoring:** students with no submission keep being skipped. The skip message points to the course setting instead of "no automatic zero".

### Live check before relying on it

Unverified; check on a disposable assignment in CS8:

1. Which submission types the policy covers (online, `on_paper`, `none`, external tool / New Quizzes).
2. Whether turning it on applies to work that is already missing, or only to work that becomes missing afterward.
3. What happens when a student later submits: whether the 20% stays until the work is scored, and whether the submission shows in Needs Grading.
4. How it interacts with a personal due date ("Personal dates" overrides) and with the late-work lock at the cutoff.
5. Whether writing the setting through the API changes anything else on the course late policy (late deduction, floor).

Record the results in `engine-capabilities.md` and `capabilities.go` as Canvas Live evidence.

Status 2026-12-09: not run. A read-only GET of the CS8 late policy shows the missing-submission policy off (`missing_submission_deduction_enabled: false`, deduction 100) and the late policy on (10 per day, 30% lowest). The setting is course-wide, and CS8 has real students with work Canvas already marks missing (at least 32 submissions on the first page alone), so turning it on could grade real work at once. The teacher chose to skip the check. Run it in a course with no real students (only the Test Student). The `cse-probe` tool has no late-policy write yet.

## Fallback path: Engine posts the grade

Build this only if the live check shows a gap that matters to the teacher, for example the policy skips a submission type the teacher uses, or it cannot reach work that is already missing.

- **Setting:** the course's `minimum_grade` (above).
- **Evidence:** the pull records students with no submission as `not_turned_in` in the packet, instead of only skipping them. Excused, not-assigned and unreadable work keep their current handling.
- **Write:** a separate grade-row form, `evidence: not-turned-in`, for the whole student. It does **not** change component-level `evidence: missing`, which means one blank part scores 0 and backs the blank written-item rules (2.7.2–2.7.5).
- At write time the Engine checks live Canvas still has no submission, enters the percent of points as the grade, adds the comment from the playbook template if one exists (the Engine fills only the number), and reports the row as `not-turned-in`, not as an assessment.
- It follows the normal "report, then write on go-ahead" rule.
- The honest-effort floor never applies to this row. There is no late timing.

A known weakness of this path: Canvas keeps an earlier score when a student submits (see the comment after `unsupportedSubmission` in `pull_work.go`). The policy grade stays and looks like an assessment until the work is scored. Canvas's own policy may handle this better; the live check decides.

## Blank or non-effort work

This changes the decided floor rule in `SCORING-RULES.md` ("blank, placeholder or accidental work ... gets no floor") to: such work gets the course `minimum_grade`, not `effort_floor`.

- **Judgment stays with the agent.** The agent already decides when a submission is a genuine attempt (`honest_effort: true`). It now marks blank, placeholder or non-effort work `blank_work: true` on the grade row. The two marks exclude each other. Unmarked rows behave as today.
- **Engine arithmetic is the floor's, with a different percent.** If the computed assessment is below `minimum_grade`, the Engine enters the minimum as the Canvas grade. Rubric, assessment and comment score lines stay as earned. The comment adds a line from the playbook template; the Engine fills only the numbers. If the course has no `minimum_grade`, a `blank_work` row posts as earned and the report says no minimum is set.
- **New Quizzes:** the same raise-only fudge-point path the floor uses (projected from Canvas's live total, retry-safe, only when quiz points equal assignment points, otherwise reported for SpeedGrader). The re-score unwinding reads the Engine's own earlier line the same way. The blank written-item rules (2.7.2–2.7.5) are unchanged: blank parts still score 0. When every part is blank, the minimum applies only if the agent marked `blank_work`.
- **Multiple choice** stays deterministic: no minimum, as with the floor. Open question 2 asks whether that is what the teacher wants.
- **Late work:** as with the floor, Canvas applies its late deduction to the entered grade, so a late blank submission can end below the minimum. Canvas's own late policy has a lowest-grade setting for late work. The playbook should mention it when it is below `minimum_grade`.
- **Shared group grades** do not use it, matching the floor.

Files: `internal/domain` (course field, row mark, validation, the floor arithmetic in `effort_floor.go`), `internal/workflow/post.go` and the New Quiz fudge-point path, `docs/SCORING-RULES.md`, `engine-docs/formats.md`, `workspace-template/playbooks/score.md` (when to mark `blank_work`, comment template). Tests: blank row below the minimum gets the minimum; above it stays; `blank_work` with `honest_effort` is rejected; `effort_floor` below `minimum_grade` is rejected; New Quiz raise and re-score.

## Downstream: family reports and messages

Either path puts a positive grade on work that was not turned in. The parent-report classification (`parent_report.go`) labels a row `not_turned_in` only when there is no positive grade. A 20% row on online work would become `unknown` ("Status unavailable"). STAD improvement points also read `not_turned_in` rows with no grade. Update:

- the classification in the parent-report pull, so a Canvas missing flag, or the Engine's own policy-grade record, still counts as not turned in;
- `parent-updates.md` and `family-contact.md` wording, which already separates a policy zero from "not turned in", to cover a policy minimum.

## Files likely touched

Preferred path:

- `internal/workflow/timetable.go` (`CanvasLatePolicy`, read from `/api/v1/courses/:id/late_policy`): report the missing-submission fields.
- `internal/workflow/pull_work.go`, `internal/workflow/new_quiz_work.go`: skip message.
- `internal/workflow/parent_report.go` (the `row.Submission` switch) and its tests; check `stad_improvement.go`, which counts `not_turned_in` rows with no grade.
- `workspace-template/playbooks/gradebook.md`, `parent-updates.md`, `family-contact.md`.
- `internal/localui/capabilities.go`, `docs/engine-capabilities.md`: status, review date, live evidence.

Fallback path, in addition: `internal/domain/types.go` and `validation.go` (course field), `internal/localui/courses.go` (Courses page), the pulls (packet state), results validation and posting, `workspace-template/playbooks/score.md` (comment template). Tests: the pull records the state; the write posts the configured percent; the floor does not apply; an out-of-range value is rejected; component `missing` still requires zero.

## Settled in review

- **Per course or per teacher:** per course, like `effort_floor`; Canvas's policy is per course too.
- **Go-ahead:** no grade or course setting is written without the teacher's go-ahead in the conversation.
- **New state vs. reusing `missing`:** separate. Component `missing` stays zero.
- **Canvas missing flag:** left alone; with the preferred path Canvas manages it.

- **What the 20 covers:** both kinds (teacher, 2026-12-09).

## Open questions

1. After the live check: is Canvas's policy enough for work not turned in, or is the fallback needed?
2. Should an all-blank multiple-choice quiz also get the minimum? It is deterministic today and gets no floor.

## Verification

Local tests for the Engine changes. The live check above for Canvas's policy, and for the fallback if built: one not-turned-in student on a disposable assignment, then a late submission. Report local tests and live results separately, per the capabilities rules.
