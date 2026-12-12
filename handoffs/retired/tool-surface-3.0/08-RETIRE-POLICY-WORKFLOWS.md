> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 08: Retire the policy workflows and rewrite their playbooks

**Depends on** 02, 04, 05, 06 and 07: every replacement must exist first. **Kind of work:** deletion, then careful playbook writing. Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md) first. Commit code and inventory checks together, then playbooks and documentation.

**Outcome.** Five tools that encoded grading policy are gone:
- `prepare_late_timing`
- `late_sweep`
- `personal_dates`
- `carry_grades`
- `retake` (assign and apply)

The playbooks now carry out those classroom jobs with general reads and writes. The teacher's rules decide; the Engine executes.

## A. Code

**First, move the helpers that surviving code still calls** out of the files below:
- `sweepAssignments` (`late_sweep.go`) goes into `retake.go`. `push_quiz`'s retake identity check calls it (`quiz_author.go`).
- `workspacePathUnderCourses` (`late_prepare.go`) goes into `results_index.go`, its other caller.

**Decision: scoring sessions stop re-surfacing accepted on-time decisions.** `sessionTimingCandidate` (`session_discovery.go`) currently also re-offers work whose earlier CE lateness decision was `none`, in case calendar or due inputs changed. That re-check belonged to the retired timing workflow.
- From 3.0 it returns `timingCandidate(sub)` only.
- The agent re-checks lateness course-wide with `gradebook_facts` when the teacher asks.
- Delete `acceptedTimingOrigin`, `acceptedTimingRecordExists` and `acceptedTimingMatches`, plus the index's `timingOrigin` tracking if nothing else reads it. Update `session_discovery`'s tests.

**Delete:**
- MCP registrations and input types for the five tools. None of them has an `exit3Outcome` entry.
- Remove the schema assertions for `personal_dates`, `retake` and `late_sweep` in `scripts/check-mcp.mjs`. Change 57 to 52. Check the tool-name lists in `internal/mcpserver/server.go` too.
- CLI `prepare-late-timing`, `late-sweep`, `personal-dates`, `carry-grades`, `retake assign|apply`: cases, arity, help and `known`.
- `internal/workflow/` files: `late_prepare.go`, `late_sweep.go`, `personal_dates.go`, `carry_grades.go`, `retake_assign.go`, `retake_apply.go`, and their tests (`late_sweep_test.go`, `personal_dates_test.go`, `carry_grades_test.go`, `retake_assign_test.go`, `retake_apply_test.go`).
- For `late_allowance_test.go` and `late_newquiz_hold_test.go`: delete the cases whose subject was deleted; move any case that tests surviving code (`late_timing.go`, posting) to that code's test file.
- Then delete what has no caller left. Expect at least:
  - `LoadLateWorkPolicy`, `CourseLateWorkPolicy`, `lateWorkFor`
  - the rest of `timetable.go`
  - `effortFloor`
  - `ensureRetakeProtected`
  - the retake-credit helpers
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

## B. Review the existing playbook edits

The 07 working tree already covers much of this in `gradebook.md` and `quizzes.md`. Slice 06 updated `authoring.md`. Compare those procedures with the following four jobs and fill gaps. Use the teacher's rules in UserInstall. Keep a single procedure for each job and link to it from other playbooks.

**For every write**, preview, show the teacher the targets, changes, flags and exact comments, then apply agreed rows with the same guards. For `set_dates`, copy the entire preview `current` into each row's `expected`. Inspect held and uncertain outcomes before continuing dependent steps.

1. **School-time lateness** (`gradebook.md`, linked from `score.md`). Scope `gradebook_facts` to the period with `view: timing`, `only: [late]`, adding missing or resubmitted work as requested. Use history when attempts matter and inspect disputed work. Choose the genuine attempt. Read `school_calendar` for affected students and dates. Check existing allowances in the dates view, shift deadlines once with `shift_days` and batch `school_time` with absences in `exclude_dates`. Use `set_submission` per assignment with `seconds_late` and `expected: {attempt, seconds_late}` from live timing. Explain automatic lateness, custom statuses and locks before apply.
2. **Personal dates** (`gradebook.md`). Read `gradebook_facts` with `view: dates` and `assignment_ids`, then `school_calendar` for the students. Percentage extensions use `school_dates` from unlock (or creation) to due. Batch `shift_days`, then `set_dates`. Preserve more generous dates unless directed. Explain shared overrides that need splitting in Canvas. Base dates use `pull(kind=assignment_dates)` and `push_document`.
3. **Carry grades** (`gradebook.md`). Read source and target together in `view: scores`. Resolve conflicting or unfinished grades with the teacher. Apply the teacher's conversion. For a standard target use `set_submission` with the target's `expected.entered_score` (`"none"` when blank). Short direct comments get preview review only.
4. **Tutorial retakes** (`authoring.md` for creation, `quizzes.md` for assignment and credit).
   - Check for an existing pair. Create “Retake: <original title>” with `push_quiz` and `metadata.canvas` containing `retake_for`, `published: false`, `only_visible_to_overrides: true`, `omit_from_final_grade: true`, `post_to_sis: false` and any required `access_code`.
   - Check pairing, settings and audience using both IDs in `gradebook_facts`, `view: scores`, `overrides: true`. Calculate windows using `school_calendar` and `shift_days`. Grant access with `set_dates` (`changes_visibility`). Set any outstanding code via a quiz draft. Publish last via the assignment draft so saved accommodations apply first.
   - Refresh scores on both assignments and calculate credit from the teacher's rules. Choose **one** grade path on the original. Ordinary assignments use `set_submission` with `expected: {entered_score, attempt}` and a comment explaining credit. New Quizzes use `pull_work` then `set_quiz_result` with attempt, `expected_version` and absolute fudge in quiz points. Preserve unrelated adjustments. If scales differ and conversion is uncertain, identify the SpeedGrader check for the teacher. Send any separate assignment comment only after confirming the quiz result.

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
- No active registration, CLI dispatch or teacher instruction invokes a removed tool. Keep pairing fields, ordinary uses of “retake”, historical records and replacement guidance.
- Each rewritten procedure names only tools that exist.
