> **Retired 2026-12-11.** Planning history for Engine tool surface 3.0 (Passes 1-6), kept as evidence. The execution handoffs in [handoffs/retired/tool-surface-3.0/](../../retired/tool-surface-3.0/00-BRIEF.md) supersede it; where they differ, they win. Code links point at `dev` as of `f99df5b` and break as 3.0 removes code.

# Specification: Engine & MCP Tool Surface Minimization

- **Date:** 2026-12-11 (Pass 4: finalized concepts with the developer. Pass 6: open questions from the Pass 5 review answered with the developer; see §6)
- **Status:** Planning spec (no code changes authorized by this document alone)
- **Prior review:** [HANDOFF_MCP_Tool_Surface_Review_2026-12-11.md](HANDOFF_MCP_Tool_Surface_Review_2026-12-11.md) (Passes 1–3: Sol 6.2, Opus 5.5, Astra 6.2); [Pass 5 technical review](REVIEW_Engine_Tool_Surface_Pass_5_2026-12-11.md) (contracts, traces, cleanup map, build sequence)
- **Baseline:** Working tree has **76 unique MCP tools** (committed `dev` `f99df5b` has 75 + uncommitted `set_late`). The plan comes to **52 tools**, with zero Engine policy and *broader* raw Canvas read/write capability. The goal is simplicity, elegance and no pointless blockers, not a tool or token count (§6.1).

---

## 1. North Star & Design Doctrine (Locked)

> **The teacher/agent conversation dictates policies, rights, rules, and needs. The Engine and MCP tools are simple, maximally capable execution of those decisions.**

The Engine does **not** decide what is "right" or "proper." It exists solely to interact with Canvas and local private data in the name of **efficiency**, **privacy**, and **mechanical correctness**. Every capability Canvas safely exposes should be readable/writable through clean, composable primitives when the agent asks.

### The Three-Bucket Boundary

| Bucket | Owner | What belongs here |
| --- | --- | --- |
| **1. Hard invariants** | Engine | **Privacy:** keeping `.cse/` (real names, contacts, PATs, private quiz accommodations) out of model context; resolving `student_ref`/aliases; rendering real-name printouts/emails only locally.<br>**Canvas mechanics & efficiency:** bulk reads that avoid N+1 loops; exact Canvas ID/attempt/override resolution; concurrent-edit/freshness checks; Canvas API quirks (e.g., New Quiz internal item-score endpoint, accommodation-before-publish ordering, partial-create resume receipts); deterministic exact arithmetic/alignment *without* policy verdicts. |
| **2. Facts surfaced, never refused** | Engine reports → Agent/Teacher decides | On **explicit teacher-directed writes**, Engine never refuses for policy reasons. Preview clearly flags facts such as `[LOCKED]`, `[EXCUSED]`, grade decreases (`85 -> 70`), moving dates earlier, or previously copied modules — and executes what the teacher confirmed. Holds apply only to mechanical hazards (unknown/duplicate student, no submission/assignment mismatch, missing Canvas target, Canvas API refusal). |
| **3. Policy, judgment & prose** | Conversation + Playbooks + Plain-language context | Who qualifies for retakes/extensions/floors, rounding/cap formulas, "never lower," `effort_floor` / `minimum_grade` auto-entry, late-policy wording (`timetable.go`), canned grade comments, threshold verdicts (`wrong_passage` / `stopped_early`), and conduct rules ("show the teacher first") inside MCP tool descriptions. |

---

## 2. Locked Decisions (Do Not Re-Litigate)

All items below were explicitly settled with the developer in Pass 4:

1. **Retire Team-Taught Courses completely.** Unused complexity with no demand. Remove teammate keys, `owner` routing, `(CE)` consent checks, hidden-grades-for-teammate rules, `team-log.jsonl`, `context/team.md` / `context/team/<label>.md` Engine hooks, family Reply-To teammate routing, and the WebUI Team page.
2. **Keep `copy_module` as a clean own-courses tool.** Strip teammate key routing, `(CE)` refusals, and the hard "never re-copy" lock (warn in preview or execute when asked). Both `copy_module` and `copy_assignment` stay for their respective granularities (whole module vs. single assignment), treating Collab the same as any other configured course.
3. **Retire STAD completely.** Remove all 5 `stad_*` tools (`stad_teams`, `stad_standings`, `stad_publish`, `stad_push_teams`, `stad_print_teams`) and STAD-only code/seed playbook. Fold `work_habits` turn-in facts into the new compact `gradebook_facts` read.
4. **Scoring locks:** Keep WebUI `Classroom -> Scoring locks` **only** for suppressing *automated* discovery (`pull_work --session` / batch `post_results`). Never let scoring locks or `excused` block explicit teacher-directed writes; surface them clearly in preview instead.
5. **Direct gradebook writes → 2 tools by Canvas surface** (plus `clear_work` kept separate):
   - **`set_submission`**: ordinary Canvas submission endpoint — `grade`, `days_late`, `excused` (set/clear), optional `comment`, optional freshness guard (e.g., only if still unsubmitted/ungraded).
   - **`set_quiz_result`**: New Quiz SpeedGrader internal endpoint — `fudge_points` and/or `item_scores` (points + item comment).
   - Fold uncommitted working-tree `set_late` directly into this overhaul rather than shipping it standalone first.
6. **Add 2 pure-read primitives & retire 5 policy workflows:**
   - Add **`school_calendar`** (local): school-day counts/offsets + pseudonymized saved absences (`.cse/absences.csv`) and deadline extra-time settings (`.cse/students.csv`). *Privacy boundary confirmed:* pseudonymized absences and deadline extra-time are fine for the agent (already returned by `late_sweep`/`personal_dates` today); **New Quiz accommodations** (extra minutes / fewer choices) stay strictly opaque inside the Engine via `set_quiz_accommodations(from_saved: true)` and `push_quiz`.
   - Add **`gradebook_facts`** (Canvas): compact, pseudonymized facts-only read across a course/period or explicit assignment IDs — scores, entered grades, `posted_at`, `excused`, effective due/lock dates, existing overrides, attempt timestamps, `seconds_late`, and weekly/range turn-in status (absorbing `work_habits`). No submission bodies/attachments, no Engine decisions.
   - **Retire:** `prepare_late_timing`, `late_sweep`, `personal_dates`, `carry_grades`, and **`retake` (both `assign` and `apply`)**.
   - **Shared-override edge case:** Keep current fallback ("split a student off a shared multi-student override in Canvas") rather than building override-splitting machinery.
7. **Strip embedded policy from `post_results`, authoring, and `check_reading`:**
   - **`post_results`**: Remove `effort_floor`, `minimum_grade`, `"Retake credit:"` comment-parsing guard, `"Fudge points added..."` comment-parsing unwind, and `operation: not-turned-in`. Results rows supply explicit `entered_grade` or `fudge_points` when desired; agent writes any explanation in the comment; `pull_work` exposes `current_fudge_points` and `earned_total` on New Quizzes. Engine keeps exact rubric/component math, attempt/freshness checks, and New Quiz `item_scores` writes.
   - **Authoring (`timetable.go`)**: Remove Engine-computed closing dates and student-facing late-policy prose during assignment push; agent/teacher authors actual dates and any wording in the draft.
   - **`check_reading`**: Keep both `read_audio` and `check_reading`, but make `check_reading` return **pure raw alignment facts only** (coverage %, matched words, skipped/extra stretches with timestamps, reading pace, isolated word-diff count). Remove hardcoded threshold verdicts (`wrong_passage`, `stopped_early`, `no_speech`).
8. **Mechanical merges (no behavior loss):**
   - `validate_document` + `validate_quiz` → **`validate`**
   - `write_draft` + `write_workspace_file` → **`write_workspace_file`** (dispatch by path; preserve SHA-256 guards, git-owned protection, and UserInstall vs. UserSync routing)
   - `start_local_ui` + `start_parent_review` → **`start_local_ui`**; `local_ui_status` + `review_status` → **`local_ui_status`**
   - 8 `pull_*` tools (`assignment`, `quiz`, `page`, `discussion`, `assignment_dates`, `rubric`, `group_set`, `group_memberships`) → **1 `pull(course, kind, target, group_id?)`** (leaving `pull_work` and `pull_parent_report` separate)
   - Fold `list_quiz_points` + `set_quiz_points` into `pull(kind="quiz")` and `new-quiz-edit` via `push_document`
   - Retire `assign_modules_by_tag` (use `assign_to`)
   - Keep `list_*` tools separate (compact outputs beat raw `canvas_get`).
9. **Description diet:** Strip all conduct/policy advice ("show the teacher first", "never infer a level", repeated go-ahead clauses) from MCP tool descriptions. Descriptions state only: **what the tool does, its inputs, and mechanical holds.** Conduct lives in `AGENTS.md` and playbooks.
10. **Clean breaking release:** No deprecated alias tools. Update playbooks, `formats.md`, `capabilities.go`, and `docs/engine-capabilities.md` in lockstep with the Engine changes.
11. **Primitive completeness requirement:** Audit remaining write primitives (`push_document`, `set_submission`, `set_quiz_result`) so any safe, ordinary Canvas field needed to orchestrate workflows without bespoke tools (e.g., `published`, `only_visible_to_overrides`, `omit_from_final_grade`, `post_to_sis`, `assignment_group_id`, override edits/deletes, posting/hiding grades on an assignment, `excused`, quiz points) is cleanly writable when requested. *(Pass 6 replaces this with a concrete list: §6.3.)*

---

## 3. Target MCP Tool Surface (76 → 52 Tools)

The count is the result of the plan, not a goal (§6.1).

| Area | Before | After | Target Tools | Changes |
| --- | ---: | ---: | --- | --- |
| **Workspace, reference & local UI** | 11 | 10 | `list_workspace_files`, `read_workspace_file`, `write_workspace_file`, `write_asset`, `read_workspace_asset`, `read_audio`, `engine_reference`, `engine_info`, `start_local_ui`, `local_ui_status` | Merged `write_draft` → `write_workspace_file`; absorbed `start_parent_review` & `review_status` from Family. |
| **Canvas discovery & copy** | 5 | 5 | `list_courses`, `list_modules`, `canvas_get`, `list_external_resources`, `copy_module` | Stripped team-teaching from `list_courses` and `copy_module`; dropped hard "never re-copy" lock on `copy_module`. |
| **Authoring & file delivery** | 19 | 11 | `pull`, `validate`, `list_page_revisions`, `list_rubrics`, `copy_assignment`, `replace_text`, `push_document`, `push_quiz`, `upload_file`, `set_file_access`, `save_draft_pdf` | Merged 6 `pull_*` (+2 from Groups) → `pull`; merged `validate_*` → `validate`; folded `list/set_quiz_points` into quiz pull/edit; removed `timetable.go` policy generation. |
| **Groups & differentiation** | 11 | 8 | `list_group_sets`, `list_groups`, `list_tags`, `set_tags`, `assign_to`, `audience_report`, `prepare_audience`, `set_quiz_accommodations` | Folded `pull_group_set` & `pull_group_memberships` → `pull`; retired `assign_modules_by_tag`. |
| **Scoring, gradebook & timing** | 14 | 10 | `pull_work`, `init_results`, `post_results`, `gradebook_facts`, `school_calendar`, `set_submission`, `set_quiz_result`, `set_dates`, `clear_work`, `check_reading` | Retired `prepare_late_timing`, `late_sweep`, `personal_dates`, `carry_grades`, `retake`; merged 4 direct writes → `set_submission` + `set_quiz_result`; added `school_calendar` + `gradebook_facts`; added `set_dates` (Pass 6); stripped policy from `post_results` & `check_reading`. |
| **Turn-in facts & STAD** | 6 | 0 | *(none)* | Retired all 5 `stad_*` tools; folded `work_habits` into `gradebook_facts`. |
| **Family contact & Inbox** | 10 | 8 | `pull_parent_report`, `prepare_family_contact`, `print_student_reports`, `inbox_list`, `inbox_read`, `inbox_reply`, `inbox_send`, `inbox_set_state` | Folded `start_parent_review`/`review_status` into `start_local_ui`/`local_ui_status`; removed teammate Reply-To from family contact. |
| **Total** | **76** | **52** | | **−24 tools** |

---

## 4. Key Contracts to Design in Detail

### `school_calendar` (local pure read)
- **Purpose:** Expose calendar math and pseudonymized local timing facts without Engine policy decisions.
- **Capabilities needed:**
  - Read active calendar/grading periods and timezone (`context/school-calendar.md`).
  - Compute school time / school days between two instants or add/subtract `N` school days from a date (using existing `AddSchoolDays` / `SchoolDaysBetween`).
  - For named `student_ref`s/aliases (or a whole course roster) over a date window, return pseudonymized saved absences (`.cse/absences.csv`) and saved deadline extra-time settings (`.cse/students.csv` — days or percent, never real names or quiz accommodations).

### `gradebook_facts` (Canvas pure read)
- **Purpose:** One economical bulk Canvas read replacing the read halves of `late_sweep`, `personal_dates`, `carry_grades`, `retake`, and `work_habits`.
- **Scope options:** Either a course + date range / grading period, or a course + explicit `assignment_ids[]`, plus optional `students[]` filter and optional view/detail toggles (e.g., include attempt timestamps / overrides / weekly turn-in rollup).
- **Returned facts (pseudonymized by `student_ref` + `alias`, never submission bodies/attachments):**
  - Assignment metadata: ID, title, points possible, assignment group, published, grading type, base `unlock_at`/`due_at`/`lock_at`, overrides, manual/auto posting policy.
  - Per-student submission facts: `entered_score`, `score`, `points_deducted`, `excused`, `missing`, `late`, `late_policy_status`, `seconds_late`, `workflow_state`, `posted_at`, effective `due_at`/`lock_at`, current `attempt`, attempt timestamps (when requested for lateness), enrollment-clipping status (for work-habits style rollups).

### `set_submission` (ordinary Canvas submission write)
- **Target:** Named students on one assignment or graded discussion (`PUT /api/v1/courses/:course_id/assignments/:assignment_id/submissions/:user_id`).
- **Per-student fields (all optional; at least one required):** `grade` (exact entered score before late deduction), `days_late` (decimal 24-hour days, or `0`/`none` to mark on time), `excused` (`true`/`false`), `comment` (plain text, optional `attempt` scope).
- **Optional mechanical freshness check:** e.g., `only_if_unsubmitted` / `only_if_ungraded` or `expected_grade` so missing-work entry and reviewed grade transfers stay safe without bespoke Engine workflows.
- **Preview & holds:** Preview returns current vs. new values plus informational flags (`[LOCKED]`, `[EXCUSED]`, `lowers grade`, `above points possible`). Holds **only** on mechanical failures (unknown/duplicate student, negative grade/days, no submission, freshness mismatch, Canvas refusal). One write per student, never blind-retried.

### `set_quiz_result` (New Quiz SpeedGrader write)
- **Target:** Named students on one New Quiz (existing internal SpeedGrader endpoint).
- **Per-student fields:** `fudge_points` (exact absolute value; `0` clears) and/or `item_scores[]` (`item_id`, `points`, optional `comment`). Unspecified items and fudge points preserved as Canvas has them.
- **Preview & holds:** Preview flags `[LOCKED]`/`[EXCUSED]` without refusing; holds only on mechanical failures (unknown student, no attempt, missing item row, unreadable result, Canvas refusal).

### `pull` (unified baseline pull)
- **Signature:** `pull(course, kind, target, group_id?)`
- **`kind` enum:** `assignment`, `assignment_dates`, `quiz`, `page`, `discussion`, `rubric`, `group_set`, `group_memberships`.
- Mirrors `push_document` cleanly. `pull_work` and `pull_parent_report` remain separate because their shapes and run-folder outputs differ fundamentally.

---

## 5. Analysis Tasks for Opus (Pass 5)

*Done: see the [Pass 5 technical review](REVIEW_Engine_Tool_Surface_Pass_5_2026-12-11.md), as amended by §6.*

Before any code is written, Opus should analyze this spec against the codebase and return a concrete implementation plan covering five areas:

1. **Primitive completeness audit (`push_document`, `set_submission`, `set_quiz_result`, `pull`):**
   - Inspect `internal/workflow/` to verify which safe Canvas fields are already supported vs. missing.
   - Specifically check:
     - Assignment updates via `push_document`: `published`, `only_visible_to_overrides`, `omit_from_final_grade`, `post_to_sis`, `assignment_group_id`, `points_possible`, posting policy (manual/automatic) or posting/hiding grades for an assignment.
     - Assignment overrides via `pull(kind="assignment_dates")` + `push_document`: creating, updating, and deleting single-student overrides cleanly (confirming shared-override fallback stays simple).
     - New Quiz edits via `pull(kind="quiz")` + `push_document`: explicit item point changes (to retire `list_quiz_points`/`set_quiz_points`) and quiz settings (`require_student_access_code`, `access_code`, attempts, time limit).
   - Flag any field that requires an undocumented/GraphQL call or carries a real Canvas footgun, so we only expose clean, reliable capabilities.

2. **End-to-end workflow trace on the 51-tool surface:**
   Trace these five ordinary classroom workflows step-by-step (exact tool calls, inputs, outputs, call count, and edge cases):
   - Course-wide late-work correction in school time (replacing `late_sweep` + `prepare_late_timing`).
   - Giving absent and extra-time students personal due/lock dates (replacing `personal_dates`).
   - Carrying scores from 5 per-book quizzes into 1 bridge column with comments (replacing `carry_grades`).
   - Assigning and later applying a tutorial retake (replacing `retake assign` + `retake apply`).
   - Scoring a New Quiz with an honest-effort floor and later re-scoring one student (verifying `pull_work` exposes `current_fudge_points` + `earned_total` so `post_results` needs zero comment parsing).

3. **Concrete MCP schemas & CLI symmetry:**
   - Draft the exact Go input structs and output summaries for `school_calendar`, `gradebook_facts`, `set_submission`, `set_quiz_result`, `pull`, `validate`, `write_workspace_file`, `start_local_ui`, and `local_ui_status`.
   - Confirm whether CLI subcommands (`cmd/cse/`) should mirror the new shapes 1-to-1 and retire the old CLI commands at the same time (recommended, since MCP invokes the CLI).
   - Check `gradebook_facts` payload size on a ~30-student, ~30-assignment course so output stays compact (file-backed run artifact vs. inline text, pagination/filters).

4. **Deletion & cleanup map (Team Teaching + STAD + Policy workflows):**
   - Enumerate every package/file, CLI command, WebUI route/template (e.g., Team page, `courses.md` `owner` / `effort_floor` / `minimum_grade` WebUI fields), seed playbook, `engine-docs/formats.md` section, and test affected by:
     - Retiring Team Teaching (including cleaning up `copy_module` and family Reply-To).
     - Retiring STAD (all 5 tools + `docs/stad/` + seed `stad.md`).
     - Retiring the 5 policy workflows + `timetable.go` prose + `post_results` policy + `check_reading` threshold flags.
   - Note what happens to existing `context/courses.md` fields (`effort_floor`, `minimum_grade`, `owner`, `late_work`) when a teacher already has them on disk: Engine should ignore unknown/legacy YAML fields gracefully (never crash on an existing `courses.md`), while playbooks can still read plain prose or existing notes.

5. **Staged implementation sequence:**
   - Propose an ordered, commit-by-commit build plan where `go test -count=1 ./...` stays green after each stage, starting with how to resolve uncommitted `set_late` cleanly.
   - Identify every doc/playbook/capability update required (`workspace-template/playbooks/*`, `workspace-template/AGENTS.md`, `engine-docs/formats.md`, `docs/ARCHITECTURE.md`, `docs/SCORING-RULES.md`, `docs/engine-capabilities.md`, `internal/localui/capabilities.go`, `docs/mcp-adapter.md`).

---

## 6. Pass 6: Decisions and Amendments (2026-12-11)

Pass 6 settled the questions left open by the [Pass 5 technical review](REVIEW_Engine_Tool_Surface_Pass_5_2026-12-11.md), with the developer. Build from this spec and that review together. Where they differ, this section wins.

### 6.1 Goal

The goal is **simplicity, elegance and no pointless blockers**. Fewer tools and fewer schema tokens may follow, but neither is a target. Keep, add or merge a tool according to whether it makes the teacher's request simpler to carry out. The count in §3 describes the plan; it is not a requirement.

### 6.2 Decisions

1. **`set_dates`: a new direct write for personal dates.** One call takes exact rows across one or more assignments: `student`, `assignment_id`, and any of `due_at`, `lock_at`, `unlock_at` (explicit null clears a date, omitted keeps it), or `remove: true`. Preview, then apply, like `set_submission`. It creates a single-student override, or updates or removes an exact observed single-student override. Results come per row, with receipts, reusing the `assignment_dates` writer. A student on a shared multi-student override is held with "change this one in Canvas", and other rows proceed. The preview flags a date earlier than the current one. `pull(kind=assignment_dates)` + `push_document` stays for base dates, sections and visibility.
2. **Retake creation is only a marker.** `push_quiz retake_for` records the pairing marker with the original; reads keep the unique-title fallback. Unpublished, `only_visible_to_overrides`, `omit_from_final_grade` and `post_to_sis` become ordinary fields the agent sets on the QuizForge push. The retake-only refusals (missing access code, publication, module, multiple attempts) go. Publishing any quiz through `push_document` first applies saved private accommodations for its actual audience, sharing the QuizForge route's code. If that stage fails, the quiz stays unpublished. `gradebook_facts` reports the marker where present.
3. **Grade visibility comes later.** Posting policy, and releasing or hiding existing grades, become a separate step after this release, with their own Canvas Live check. This release adds no visibility write.
4. **Adjustments are stated in the comment.** `post_results` parses no comments. When the agent enters fudge points, or an entered grade that differs from the assessment, it states each adjustment plainly in the student comment (for example "+14.5 to reach the class floor"). On a re-score it reads earlier adjustments from the comments `pull_work` already includes, so a re-score works from any PC. It asks the teacher only when nothing explains an existing adjustment. This replaces the review's local adjustment record. Comments written by earlier versions ("Fudge points added to boost the score…") read the same way.
5. **Whole-group writes.** For a shared group grade, `set_submission` and `clear_work` accept a row that names the group. The Engine writes once, Canvas applies the write to every member, and the preview and readback list every member. A request naming some members but not all is held, since Canvas would change the others too. Naming every member counts as naming the group. The rule covers every field Canvas applies to the whole group, lateness included.
6. **Canvas grade values.** `set_submission` `grade` accepts what Canvas accepts for the assignment: points, percent, a letter grade, or complete/incomplete. When the input fixes the recorded value (points, percent, complete/incomplete), the preview shows it. For a letter grade, the preview names the grading scheme and the apply result reports the score Canvas recorded. Numeric input uses `prefer_points_over_scheme`. `not_graded` assignments are refused.
7. **Short direct-write comments skip the reviewers.** The preview shows the full text of comments on direct writes (carry notes, retake invitations, missing-work notes, adjustment lines, item comments on `set_quiz_result`), and the teacher's go-ahead covers them. Scoring feedback through `post_results` keeps the `review.md` flow. Update root `AGENTS.md` and seed `review.md` to match.
8. **One release, built on a branch.** The overhaul ships as one breaking release. Build it on a feature branch so `dev` can still ship fixes and the work can move between PCs. Move the uncommitted `set_late` work there. The review's implementation steps become commits on that branch. Step 8 is the release check.

### 6.3 Amendments

- **Holds (§1, bucket 2) add one mechanical hazard:** a write that would also change students the request did not name. When one student appears in conflicting duplicate rows, both rows are held before either is written.
- **Preview flags add** a grade that un-excuses the student, a late status that replaces a custom grading status, and lateness Canvas set on its own. That last one shows its actual seconds, not zero.
- **Freshness guards stay optional in the tool, and the playbooks require them** wherever the old workflow checked: `only_if_unsubmitted` and `only_if_ungraded` for missing-work grades, `expected.entered_score` for carried grades and retake credit, and `expected.attempt` for lateness corrections.
- **`gradebook_facts` filters.** Optional row filters on observed facts (for example late, missing, unsubmitted, ungraded, or graded since a date), so a course-wide fix reads only the rows it needs. Small results come inline. Large ones use the review's per-assignment files, with counts and coverage inline.
- **Locked decision 11 becomes a concrete list:**
  - `omit_from_final_grade` and `published` on New Quiz assignments
  - quiz settings `require_student_access_code` and the access code, kept out of previews and logs
  - quiz item points by item ID
  - the retake fields in 6.2.2, on the QuizForge push
  - personal overrides through `set_dates`
  - excused status through `set_submission`

  Grade visibility is 6.2.3.
- **Existing files at upgrade.**
  - `context/courses.md` keeps loading and saving with `effort_floor`, `minimum_grade`, `owner`, `late_work` and the teacher's prose intact, and the Engine stops acting on those fields. Today's reader rejects unknown fields and the Courses page writes these back, so the Go fields cannot simply be deleted.
  - Results files in progress with `honest_effort`, `blank_work` or `not-turned-in` rows: carry each row forward as an explicit value for the teacher to confirm and keep the original. Never re-send a write that already landed.
  - Courses a teammate owned keep their current automatic-scoring selection.
  - Saved teammate Canvas keys are deleted from the OS credential store at upgrade, and the teacher is told once.

### 6.4 Effect on the review's traces

- **Course-wide lateness (trace 1):** with a `late` filter, the timing read returns only the rows worth looking at.
- **Personal dates (trace 2):** `gradebook_facts`, then `school_calendar` facts, then `school_calendar` math, then `set_dates` preview and apply. **Five calls for any number of assignments**, or six when a percentage extension first needs interval lengths.
- **Retake (trace 4):**
  - `gradebook_facts`
  - quiz `pull` and read
  - `school_calendar` facts and shift math
  - `set_dates` preview and apply, which also sets who can see the retake
  - assignment `pull`, read, edit and push with `published: true`
  - `set_submission` invitations

  **About 12 calls.**
- **Floor re-score (trace 5):** the call count is unchanged. The earlier split comes from the pulled comments, not a local record.

Add to the review's documentation list: `set_dates` in `formats.md`, `docs/engine-capabilities.md` and `capabilities.go`; seed `gradebook.md` and `score.md` for `set_dates`, required guards and the adjustment-comment rule; seed `quizzes.md` and `authoring.md` for the retake fields; seed `group-work.md` for whole-group writes; root `AGENTS.md` and seed `review.md` for 6.2.7.
