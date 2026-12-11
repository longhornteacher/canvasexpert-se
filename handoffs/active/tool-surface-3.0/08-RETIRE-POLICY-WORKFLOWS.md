# 08: Retire the policy workflows and rewrite their playbooks

**Depends on** 02, 04, 05, 06 and 07: every replacement must exist first. **Kind of work:** deletion, then careful playbook writing. Read [00-BRIEF](00-BRIEF.md) first. Make two commits: code, then playbooks.

**Outcome.** Five tools that encoded grading policy are gone:
- `prepare_late_timing`
- `late_sweep`
- `personal_dates`
- `carry_grades`
- `retake` (assign and apply)

The playbooks now carry out those classroom jobs with general reads and writes. The teacher's rules decide; the Engine executes.

## A. Code

**First, move the helpers that surviving code still calls** out of the files below:
- `sweepAssignments` (`late_sweep.go:61`) goes into `retake.go`. `push_quiz`'s retake identity check calls it (`quiz_author.go:410`).
- `workspacePathUnderCourses` (`late_prepare.go:142`) goes into `results_index.go`, its other caller.

**Decision: scoring sessions stop re-surfacing accepted on-time decisions.** `sessionTimingCandidate` (`session_discovery.go:30-39`) currently also re-offers work whose earlier CE lateness decision was `none`, in case calendar or due inputs changed. That re-check belonged to the retired timing workflow.
- From 3.0 it returns `timingCandidate(sub)` only.
- The agent re-checks lateness course-wide with `gradebook_facts` when the teacher asks.
- Delete `acceptedTimingOrigin`, `acceptedTimingRecordExists` and `acceptedTimingMatches`, plus the index's `timingOrigin` tracking if nothing else reads it. Update `session_discovery`'s tests.

**Delete:**
- MCP registrations and input types for the five tools. None of them has an `exit3Outcome` entry.
- The `scripts/check-mcp.mjs` assertions on the `personal_dates`, `retake` and `late_sweep` schemas (`:72-77`).
- CLI `prepare-late-timing`, `late-sweep`, `personal-dates`, `carry-grades`, `retake assign|apply`: cases, arity, help and `known`.
- `internal/workflow/` files: `late_prepare.go`, `late_sweep.go`, `personal_dates.go`, `carry_grades.go`, `retake_assign.go`, `retake_apply.go`, and their tests (`late_sweep_test.go`, `personal_dates_test.go`, `carry_grades_test.go`, `retake_assign_test.go`, `retake_apply_test.go`, `retake_hold_test.go`).
- For `late_allowance_test.go` and `late_newquiz_hold_test.go`: delete the cases whose subject was deleted; move any case that tests surviving code (`late_timing.go`, posting) to that code's test file.
- Then delete what has no caller left. Expect at least:
  - `LoadLateWorkPolicy`, `CourseLateWorkPolicy`, `lateWorkFor`
  - the rest of `timetable.go`
  - `effortFloor`
  - `ensureRetakeProtected`
  - the retake-credit helpers
  - `domain/effort_floor.go` except what the parent report keeps (slice 07)
- Run `go vet` and a dead-code check (`staticcheck -checks U1000 ./...` if available, else grep each removed name).

**Keep:**
- `retake.go`: the pairing marker, `findRetakes`, `retakeOriginalID`. `push_quiz` and `gradebook_facts` use them.
- The calendar math in `school_calendar.go` and the absence and extra-time stores.
- `late_timing.go`'s write path (slice 07).
- The override writer used by `set_dates` and `push_document`.
- `domain.Course.LateWork` and `LateWorkPolicy`, as stored teacher rules (B7).

**Old run files.** These workflows wrote run and outcome files under `courses/<course>/…`.
- Leave them on disk; nothing reads them now.
- An interrupted old run is finished with the new tools. Their previews compare against live Canvas, so a write that already landed shows as `nothing` (B5).

## B. Playbooks

Rewrite each procedure as the steps below. Keep each to what the agent decides and which tool does it. Name the teacher's rule files rather than restating rules.

**1. Course-wide lateness in school time** (seed `gradebook.md`; `score.md` points to it):
1. `gradebook_facts` with `view: timing`, `only: [late]` (add `missing` or `resubmitted` as the teacher asks), and `history: true` when attempts matter.
2. `school_calendar` with the affected `students` and the period: absences, closures, saved extra time.
3. The agent chooses the counted attempt. A timestamp alone doesn't prove an upload was genuine; pull the work only for disputed attempts.
4. Batch `school_calendar` `math`:
   - `shift_days` first when an extension or absence moves the deadline;
   - then `school_time` from the student's deadline to the counted submission, with that student's absences in `exclude_dates`.
   - Never add extra time to a deadline that already includes it. A personal override in the `dates` view usually means it does.
5. `set_submission` `preview: true`, one call per assignment, every row with `expected: {attempt, seconds_late}` from step 1. Then apply.
6. Report the flags (`automatic_late`, `replaces_custom_status`, `locked`) in the check-in.

**2. Personal due and lock dates** (seed `gradebook.md`). Five calls for day-based extensions:
1. `gradebook_facts` with `view: dates`, `assignment_ids`.
2. `school_calendar` with `students`.
3. `school_calendar` `math` `shift_days`, batched.
4. `set_dates` `preview: true`.
5. Apply, with each row's `expected` copied from its preview `current`.

Rules:
- Percentage extensions add one `school_dates` count of the interval from unlock (or the assignment's `created_at`) to due.
- Keep a more generous date already set by hand unless the teacher says otherwise; `earlier_than_current` shows it.
- Shared overrides come back held. Tell the teacher to split them in Canvas.
- Base dates for everyone still go through `pull(kind=assignment_dates)` + `push_document`.

**3. Carrying grades into another column** (seed `gradebook.md`):
1. `gradebook_facts` with `view: scores` on the sources and the target.
2. The agent applies the teacher's conversion. Sources that conflict, or aren't fully graded, go to the teacher per student.
3. `set_submission` preview on the target, every row with `expected: {entered_score}` of the target's current value, then apply. The comment is the agent's, and reviewed only in the preview (spec 6.2.7).

**4. Tutorial retakes** (seed `quizzes.md`, with the creation part in `authoring.md`). About twelve calls:
1. **Create** with `push_quiz` and `retake_for`. Set `published: false`, `only_visible_to_overrides: true`, `omit_from_final_grade: true` and `post_to_sis: false`, and the QuizForge `access_code` when the teacher's retakes use a code. Title it "Retake: <original title>".
2. **Assign:**
   1. `gradebook_facts` with `assignment_ids: [original, retake]`, `view: scores`, `overrides: true`: the pairing, settings, grades and current audience.
   2. `school_calendar` for the chosen students, then `shift_days` for their windows.
   3. `set_dates` preview, then apply with `expected` from the preview. Creating each student's override is what makes the retake visible to them (`changes_visibility`).
   4. If the code wasn't set at creation and the teacher uses one, set it now through `pull(kind=quiz)` + `push_document`, **before** publishing.
   5. Publish last, with `pull(kind=assignment)` + `push_document` `published: true`. That applies saved quiz accommodations first.
3. **Apply the result:**
   1. `gradebook_facts` `view: scores` on both.
   2. The agent applies the teacher's retake rule from `docs/SCORING-RULES.md` and the teacher's context, for example capped credit.
   3. `set_submission` on the original with `expected: {entered_score, attempt}` and a comment that states the credit.
   4. If the original is a New Quiz: `pull_work` for its result facts, then `set_quiz_result` (fudge in quiz points), with any assignment comment sent separately.
   5. If the point scales differ (`scales_differ`) and the conversion isn't certain, tell the teacher what to change in SpeedGrader.

**Also update:**
- `workspace-template/AGENTS.md` and `TEACHER.md` lines that name the retired tools.
- `context/grading.md` seed text that describes Engine-applied timetables or cutoffs. It becomes the teacher's rules, which the agent applies. Existing installs keep their own copy (B7).
- `edit.md`, `group-work.md`, `parent-updates.md`, `review.md`, `setup.md`: wherever they name a retired tool.
- `docs/SCORING-RULES.md`: the retake rule is applied by the agent (slice 07 already moved floor and minimum).
- `docs/ARCHITECTURE.md`, `docs/playbook-ownership-and-updates.md`: where they name these workflows.

## C. Documentation (B8)

- **`docs/mcp-adapter.md`:** remove the five rows.
- **`engine-docs/formats.md`:** remove the run-file formats of the retired workflows and the `retake` section; keep the pairing marker's description.
- **Capabilities:** the five entries become one line each saying what replaced them. Live evidence for the old tools stays in CHANGELOG history and is not carried over to the replacements.
- **CHANGELOG:** one `Unreleased` line listing the five removals and their replacements.

## Done when

- Tests, vet, diff check and the MCP check pass at **52** tools.
- `grep` finds none of the five tool names, or their CLI spellings, outside CHANGELOG history, retired handoffs and the capability "replaced by" lines.
- Each rewritten procedure names only tools that exist.
