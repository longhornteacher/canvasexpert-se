> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 06: Assignment and quiz edits

**Depends on** 03 (`pull`). **Kind of work:** careful. Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md) first. Parts A–C are one commit each. Parts D and E may share a commit.

**Outcome.**
- An agent can set every ordinary assignment and New Quiz field the classroom workflows need through `pull` + `push_document`: publish, omit from final grade, access code, item points.
- Publishing a New Quiz applies saved private accommodations first.
- `push_quiz retake_for` only records the pairing.
- The Engine no longer writes closing dates or late-policy text into assignments.

## A. Assignment fields

**`omit_from_final_grade`:**
- `pull(kind=assignment)` records the live value under `observed`. Canvas returns it, and `canvas_reads.go:72` already decodes it.
- The assignment document accepts it as an editable field: validation, plan (`edit_plan.go`), write, readback. Same pattern as `post_to_sis`.

**New Quiz assignments.** `quizEditable` (`edit_plan.go:17`) gains `omit_from_final_grade` and `published`.

**Publishing a New Quiz** through an assignment edit (`published: true` where the live value is false) runs the QuizForge route's accommodation stage first, then publishes. Share the code with `quiz_author.go`'s accommodation stage and `quiz_saved_accommodations.go`; don't copy it. The steps:
1. **Audience.** Find the actual audience:
   - with `only_visible_to_overrides`: the students in its overrides, with sections and groups expanded through enrollments and memberships;
   - otherwise: every active student.
2. **Accommodations.** Apply each audience student's saved private quiz settings, exactly as `set_quiz_accommodations` `from_saved` does.
3. **Failure.** If any student's settings fail or are uncertain, **do not publish**. The document's outcome is `held`, with the per-student result. A rerun retries the failed students, then publishes.
4. **Skip.** `push_document` gains the call input `skip_accommodations` (MCP input and CLI flag, not a document field), with exactly `push_quiz`'s meaning and description (`operations.go:72`): this call only, on the teacher's explicit request. Then publish without the stage, and say so in the outcome. A document field would persist into reruns; the call input doesn't.

Unpublishing, and publishing an ordinary assignment, are unchanged.

**Tests:**
- `omit_from_final_grade` round-trip on an ordinary assignment and on a New Quiz
- publishing a New Quiz applies two students' saved settings, then publishes
- a failed accommodation holds publication
- the skip flag publishes without the stage

## B. New Quiz settings and item points (`pull(kind=quiz)` → `new-quiz-edit` → `push_document`)

**Access code.** The quiz-level `changes` gain two fields:
- `require_student_access_code`: boolean
- `access_code`: string, written as Canvas's `student_access_code`

Rules:
- `pull` records `require_student_access_code` under `observed`, and `access_code_set: true|false`. **Never the code itself.**
- The Engine never prints a code in a preview, outcome, log or validation message. Write `"(set)"` where a value would appear.
- If Canvas's readback masks the code, the outcome says "access code sent; Canvas does not show it back" rather than claiming it matched. The required flag is confirmed normally.
- Implement in `quiz_settings_edit.go` next to `allowed_attempts`.

**Item points.**
- Each item entry in the pull gains `observed.fields.points_possible`.
- An item's `changes` may contain only `points_possible: N` (a decimal of 0 or more), **even on an entry marked `editable: false`**. Points are separate from content, so an unsupported item type can still have its points changed.
- Any other change on a non-editable entry keeps today's refusal.
- The write is `quiz_points.go`'s top-level item PATCH. After writing, read back:
  - the item
  - the quiz total
  - the assignment's points
- Report a quiz total that no longer equals the assignment's points.
- When any student has already submitted, the outcome adds: "students who already took the quiz keep their old scores until Canvas regrades; check SpeedGrader".

**Retire** `list_quiz_points`, `set_quiz_points`, CLI `quiz-points` and `internal/workflow/quiz_points.go`. Move its PATCH, readback and tests into the quiz edit path.

**Tests:**
- the access code is written and never appears in output
- masked readback wording
- a points-only change on a non-editable entry
- the content-change refusal kept on that entry
- the total-mismatch note
- the already-submitted note

## C. `push_quiz retake_for` records only the pairing

In `quiz_author.go`:
- **Delete** the retake refusals in `settings()` (`:85-100`): blank `access_code`, `published`, `module_id`, `allow_multiple_attempts`, `audience`. QuizForge's existing `access_code` setting still sets a code at creation; the quizzes playbook (slice 08) uses it when the teacher's retakes use codes, so the quiz never sits published without one.
- **Delete** the forced fields in `finishQuiz` (`:778-783`): `only_visible_to_overrides`, `omit_from_final_grade`, `post_to_sis=false`.
- **Delete** the derived title (`retakeTitle`). The author's title is used. The quizzes playbook asks for "Retake: <original title>" so the title fallback in `findRetakes` still works if the marker is lost.
- **Keep** the create-only identity checks (`:402-418`):
  - the original exists
  - the original is not itself a retake
  - no retake is already paired with it (pairing must stay one-to-one)
- **Keep** the hidden marker appended to the instructions (`:444-447`), and every reader in `retake.go`.

**QuizForge settings gain two generic fields**, for any quiz: `only_visible_to_overrides` and `omit_from_final_grade`, both booleans, applied in the settings stage.
- `published` and `post_to_sis` already exist.
- The quizzes playbook sets the four together for a private retake.

**Tests:**
- a retake with `published: false`, `only_visible_to_overrides: true`, `omit_from_final_grade: true`, `post_to_sis: false` gets exactly those values
- a retake without them gets ordinary quiz defaults, not the old forced ones
- the identity checks still hold
- the marker is written

## D. No Engine-written closing dates or late-policy text

Remove `timetable.go`'s generation:
- `buildTimetable`, `penaltyText`, `HTML`, `withoutCorrectionOffer`
- `createTimetable`, `planCreateTimetable` (which also set `doc.LockAt` from `DefaultLock`)
- `refreshTimetable`, `dropUnauthorizedCorrections`
- `PreviewTimetable`

From their callers:
- create: `author.go:216-232`
- edit: `author.go:787-795`, which `replace_text` also reaches through `body_replace.go:154`
- copy: `assignment_copy.go` → `s.Push`
- validate preview: `cmd/cse/main.go:693`

After this:
- The assignment's `lock_at` and body are exactly what the draft says.
- **Existing assignments keep their text.** A timetable block already in a published body is ordinary HTML. Edits and copies carry it unchanged, and nothing strips or regenerates it.
- **Courses page:** keep the late-cutoff control. It stores the teacher's rule, which `list_courses` already returns (`late_work` is JSON-tagged). The agent applies it when it writes closing dates.
  - Relabel the control's help text: "The agent uses this when it sets closing dates."
  - Change the Go comment on `LateWorkPolicy` to say the Engine stores these values and does not act on them.
  - The same holds for the floor and minimum controls; see slice 07.
- **Keep** `LoadLateWorkPolicy`, `CourseLateWorkPolicy` and `lateWorkFor` until slice 08: `personal_dates`, `late_sweep` and `retake` still read them. Delete whatever of `timetable.go` has no caller after this part.

**Tests:**
- a create with no `lock_at` sends none
- an edit of an unrelated field leaves an existing timetable block byte-identical
- a copy carries the body unchanged

## E. Documentation (B8)

- **`authoring.md`:** the agent writes closing dates and any late-work sentence in the draft (from the teacher's stated rules in `context/`). Retake creation: the four fields and the title convention.
- **`quizzes.md`:**
  - point changes through `pull` kind `quiz` and `push_document`, replacing the quiz-points tools
  - the access code fields
  - publication applies saved accommodations unless skipped
  - the retake section
- **`edit.md`:** where it mentions timetable behavior or quiz points.
- **`engine-docs/formats.md`:**
  - the assignment, new-quiz-edit and QuizForge settings sections
  - remove the timetable descriptions and the retake refusals (`:37`)
- **Capabilities:** the quiz points, retake creation, assignment edit and timetable entries.
  - The timetable entry says "removed in 3.0".
  - Retake creation keeps its pairing evidence but drops the retired refusals.

## Done when

- Tests, vet, diff check and the MCP check pass at **57** tools (59 − 2).
- `grep` finds no `list_quiz_points`, `set_quiz_points`, `quiz-points`, `buildTimetable` or `PreviewTimetable` outside CHANGELOG history and retired handoffs.
