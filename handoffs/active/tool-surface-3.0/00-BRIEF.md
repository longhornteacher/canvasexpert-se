# Engine tool surface 3.0: execution brief

Prepared 2026-12-11 against `dev` at `f99df5b` plus the uncommitted `set_late` work. The developer has made every product decision below, and so have I where the developer delegated a call to me. Do not reopen them. The planning documents behind them are retired in `handoffs/retired/tool-surface-3.0-planning/`. They are history, not instructions: if they disagree with these handoffs, these handoffs win.

## Goal

**Simplicity, elegance and no pointless blockers.** The teacher and the agent decide policy: who qualifies, how much, which date, what to say. The Engine reaches Canvas, keeps identities private, does exact arithmetic, protects student and unsent work, and carries out exactly what was asked. A tool count or a token count is not a goal.

What the Engine does with an explicit teacher-directed write:
- **Holds** a row only for a mechanical hazard:
  - unknown or duplicate student
  - no submission (not assigned)
  - target not found
  - conflicting fields in one row
  - a freshness check that no longer matches
  - a write that would also change students the request did not name
  - a Canvas refusal
- **Refuses** a whole assignment only where the Engine cannot act correctly:
  - anonymous or moderated grading (identities are hidden)
  - a closed grading period (Canvas refuses teachers)
  - checkpointed discussions (separate sub-assignments)
  - classic quizzes
- **Flags** everything else in the preview and executes it on the teacher's go-ahead:
  - a scoring lock
  - an excused student
  - a lowered grade
  - an earlier date
  - a custom status being replaced

## Release shape

- **One breaking release, `3.0.0`, built on the branch `tool-surface-3.0`.** `dev` stays shippable for fixes while the branch is open. No deprecated alias tools or CLI commands. Old names simply disappear in the release that replaces them.
- **Branch setup (before slice 01):**
  1. `git fetch`, then switch to `dev` and pull if behind. These handoffs are committed on `dev` already; if they are not, commit `handoffs/` alone on `dev` first, separately from the `set_late` code.
  2. `git switch -c tool-surface-3.0`. The uncommitted `set_late` work comes along.
  3. Run the full tests, then commit that work alone as `WIP: set_late (folded into set_submission in slice 02)`.
- **Start of every slice, on any PC:** `git fetch`, then compare `tool-surface-3.0` with `origin/tool-surface-3.0`. If the local branch is behind, say so and pull before starting.
- **Commits.** Each slice is one or more commits on the branch, with the session's attribution line.
- **Pushing.** As [handoffs/README.md](../../README.md) says, a handoff authorizes no push and no subagents. The developer works on several PCs, so at the end of each slice ask whether to push the branch, unless the developer's kickoff message already said to.
- **Never** merge into `dev` and never release: the developer does both after slice 10.

## Slices

Run them in order, one at a time. Each slice's tool count assumes every earlier slice is done. They share `cmd/cse/remote.go`, `internal/mcpserver/server.go`, `internal/localui/capabilities.go` and `CHANGELOG.md`.

| # | Slice | Kind of work |
|---|---|---|
| 01 | [Remove team teaching and STAD](01-REMOVE-TEAM-AND-STAD.md) | Wide, mostly deletion; careful about upgrade handling |
| 02 | [Direct writes: `set_submission`, `set_quiz_result`](02-DIRECT-WRITES.md) | Careful; core contracts |
| 03 | [Mechanical merges](03-MECHANICAL-MERGES.md) | Mechanical |
| 04 | [Readers: `school_calendar`, `gradebook_facts`](04-READERS.md) | Careful |
| 05 | [`set_dates`](05-SET-DATES.md) | Careful, small |
| 06 | [Assignment and quiz edits](06-ASSIGNMENT-AND-QUIZ-EDITS.md) | Careful |
| 07 | [Scoring without Engine policy](07-SCORING.md) | Careful; touches teachers' in-progress files |
| 08 | [Retire the policy workflows](08-RETIRE-POLICY-WORKFLOWS.md) | Mostly deletion plus playbook rewrites |
| 09 | [Descriptions, docs and release check](09-DESCRIPTIONS-DOCS-RELEASE.md) | Mechanical sweep |
| 10 | [Live checks](10-LIVE-CHECKS.md) | Developer-run, after 09 |

## Final MCP inventory (52)

| Area | Tools |
|---|---|
| Workspace, reference, private UI (10) | `list_workspace_files`, `read_workspace_file`, `write_workspace_file`, `write_asset`, `read_workspace_asset`, `read_audio`, `engine_reference`, `engine_info`, `start_local_ui`, `local_ui_status` |
| Canvas discovery and copy (5) | `list_courses`, `list_modules`, `canvas_get`, `list_external_resources`, `copy_module` |
| Authoring and delivery (11) | `pull`, `validate`, `list_page_revisions`, `list_rubrics`, `copy_assignment`, `replace_text`, `push_document`, `push_quiz`, `upload_file`, `set_file_access`, `save_draft_pdf` |
| Groups and differentiation (8) | `list_group_sets`, `list_groups`, `list_tags`, `set_tags`, `assign_to`, `audience_report`, `prepare_audience`, `set_quiz_accommodations` |
| Scoring, gradebook, timing (10) | `pull_work`, `init_results`, `post_results`, `gradebook_facts`, `school_calendar`, `set_submission`, `set_quiz_result`, `set_dates`, `clear_work`, `check_reading` |
| Family and Inbox (8) | `pull_parent_report`, `prepare_family_contact`, `print_student_reports`, `inbox_list`, `inbox_read`, `inbox_reply`, `inbox_send`, `inbox_set_state` |

**Removed (31):**
- `write_draft`, `start_parent_review`, `review_status`
- the eight pulls: `pull_assignment`, `pull_quiz`, `pull_page`, `pull_discussion`, `pull_assignment_dates`, `pull_rubric`, `pull_group_set`, `pull_group_memberships`
- `validate_document`, `validate_quiz`
- `list_quiz_points`, `set_quiz_points`, `assign_modules_by_tag`
- `prepare_late_timing`, `late_sweep`, `personal_dates`, `retake`, `carry_grades`
- `set_fudge_points`, `set_grade`, `set_late`, `set_item_score`
- `work_habits` and the five `stad_*` tools

**Added (7):** `pull`, `validate`, `gradebook_facts`, `school_calendar`, `set_submission`, `set_quiz_result`, `set_dates`.

## Shared decisions

These apply in every slice; slice files refer to them by number.

**B1. Batch input reaches the Engine through a content-hashed file.**
- MCP tools pass inputs to the Engine as CLI arguments (`s.command` / `s.longCommand` in `internal/mcpserver`). A class-sized batch with comments can pass the Windows command-line limit.
- So the batch tools (`set_submission`, `set_quiz_result`, `set_dates`, `gradebook_facts`, `school_calendar`):
  1. Marshal the decoded input struct back to JSON (canonical: Go struct order, no indentation).
  2. Write it to `<UserInstall>/.cse/inputs/<sha256 of that JSON>.json` if it is not already there.
  3. Pass `--input <that path>` to the CLI command.
- **Why the hash:** `longCommand` deduplicates by argument list. When a client times out and calls again with the same input, it gets the job already running, not a second write. A random file name would defeat that. Never put a timestamp or random value into these arguments.
- **Cleanup:** on each write, delete files in `.cse/inputs/` older than 7 days.
- **CLI:** each batch command takes its whole input as one JSON document, exactly the MCP input object: `cse <command> --input PATH|- [--preview]`. `-` reads stdin. `--preview` overrides the document's `preview` to true. The JSON shape is documented once, in `engine-docs/formats.md`.
- The input file is private Engine data (`.cse/`), never model context.

**B2. Student targets.**
- A `student` value is a `student_ref`, a saved alias, or a Canvas user ID, matched against the course's active enrollments, as `set_late.go` does today. Extract that matching into one shared helper; don't copy it again.
- Report rows carry `student_ref` and `alias`. Real names never appear, including when the teacher's alias display is off.

**B3. Direct-write report shape** (`set_submission`, `set_quiz_result`, `set_dates`, `clear_work`):
- One JSON object: `course`, `assignment_id` (or `assignments` for `set_dates`), `preview`, `counts`, `rows`, `notes`.
- Each row:
  - `student_ref`, `alias` (and `group` for a group write)
  - `status`
  - `reason` (on held or uncertain rows)
  - `current`, `requested`, `observed` (after apply): objects with only the fields that row touches. `set_dates` adds `resulting` (slice 05).
  - `flags`: a list of words from the fixed set below
- `status` values:
  - preview: `change`, `nothing`, `held`
  - apply: `changed`, `nothing`, `held`, `uncertain`
- The CLI exits 3 when any row is `held` or `uncertain`, as today.
- **Fixed flag words:** `locked`, `excused`, `unexcuses`, `lowers_grade`, `above_points_possible`, `replaces_custom_status`, `automatic_late`, `earlier_than_current`, `after_lock`, `changes_visibility`, `scales_differ`, `group_write`. Add a word only by changing this brief.

**B4. Scoring locks gate automation only.**
- WebUI `Classroom → Scoring locks` suppresses automated discovery (`pull_work --session`) and batch `post_results`, as today.
- Every explicit grade write (`set_submission`, `set_quiz_result`, `clear_work`) shows the lock as the `locked` flag and proceeds on apply. `set_dates` doesn't check scoring locks; they are about scores, not dates.
- The same goes for an excused student: the flag is `excused`, plus `unexcuses` when the write would clear the excuse.

**B5. Never re-send what may have landed.**
- One write per row, except the per-member writes required for group excuses and related group grading in B6. Never retry a write automatically; report each member's outcome and keep processing independent members.
- A timeout or connection loss after sending is `uncertain`, with "check before repeating"; never `held`.
- A rerun compares against live Canvas, so an applied row reads `nothing`. That comparison is the receipt for direct writes; they write no run files.
- **Order of checks for every row,** in every direct write (`set_submission`, `set_quiz_result`, `set_dates`, `clear_work`). A successful apply changes the very baseline the row was guarded with (the entered score, the quiz result version, the override's dates), so "already done" must be checked before "stale":
  1. **Identity.** The student (or group) resolves and has a submission, and any attempt the row names matches the live attempt (`expected.attempt`, `set_quiz_result`'s `attempt`). A mismatch holds the row.
  2. **Already done.** If every change the row asks for is already in Canvas, the row is `nothing`, whatever its `expected` baseline says. For comments, use the rule below.
  3. **Freshness.** Only when a write is still needed, compare the `expected` baseline: `set_submission`'s `expected` fields except `attempt`, `set_quiz_result`'s `expected_version`, and `set_dates`' `expected`. A mismatch holds the row with "changed since: <field> is now <value>".
  4. **Write.**
- A comment counts as present when an identical text from the same Canvas user already exists on that submission. Get the user once from `/api/v1/users/self`. This keeps a retried comment from reaching the student twice.

**B6. Shared group grades.** These are assignments with a group set and not `grade_group_students_individually`.
- Canvas applies a grade or lateness written to one member to the group, but an excuse applies only to the named member. A shared grade skips other members who are already excused. Source evidence: Canvas `abstract_assignment.rb` at `1c9f0bb`, lines 2356–2396 and 2509–2513; live verification remains pending.
- So a row may name the group (`group`: Canvas group ID or exact group name in the assignment's group set).
- A group row:
  - writes a shared grade or lateness once, to the member with the lowest Canvas user ID that has a submission. An already excused member stays excused (as Canvas does): preview and result flag that member `kept_excused`. To grade them too, the teacher first removes the excuse (developer decision 2026-12-11);
  - applies an excuse or excuse removal to each member separately; report each outcome, including partial or uncertain results, and do not repeat accepted writes;
  - a row that combines an excuse change with a grade, lateness, Missing or a comment runs in order: per-member excuse writes first, then the shared grade or lateness, then the comment. A step that fails or is uncertain stops the later steps for that row; report each member's outcome and what was not sent (developer decision 2026-12-11);
  - sends its comment with `comment[group_comment]=true`, so every member sees it;
  - re-reads every member; preview and result list them all, with flag `group_write`.
- Student rows on such an assignment:
  - **Grade, excuse or lateness:** held unless every member of that group is named with identical values for those fields, in which case they follow the group-row rules above.
  - **Comments stay private.** A student row's comment goes to that student alone, as an individual comment (no `group_comment`), whether or not its grade collapsed into a group write. The comments in collapsed rows may differ. Only a row that names the group broadcasts a comment.
- A group row on an individually graded or non-group assignment is held: "this assignment is graded per student; name the students".

**B7. Files teachers already have** (details in slices 01 and 07):
- `context/courses.md` keeps loading and saving with `effort_floor`, `minimum_grade`, `owner`, `late_work` and the teacher's prose intact.
  - The Engine stops acting on those fields, with one exception: a course with a legacy `owner` stays out of automatic scoring discovery (slice 01).
  - The Courses page keeps storing floor, minimum and late cutoff as the teacher's rules. `list_courses` returns them, and the playbooks apply them (slices 06, 07).
- Results files in progress that use retired fields are refused with a message naming the replacement. They are never posted from an old shape.
- Saved teammate Canvas keys are deleted.
- Nothing in UserSync or a teacher's `context/` is deleted or renamed.

**B8. Documentation moves with the code.** A slice that changes a tool updates, in the same slice:
- every seed playbook and `workspace-template/AGENTS.md` / `TEACHER.md` line that names it
- `engine-docs/formats.md` and its examples
- `docs/mcp-adapter.md`
- the capability entry in both `internal/localui/capabilities.go` and `docs/engine-capabilities.md`
- an `Unreleased` line in `CHANGELOG.md`

Capability text keeps evidence honest:
- New or changed behavior is "local tests only (fake Canvas), Dev 2026-MM-DD" until slice 10's live checks.
- Earlier Canvas Live evidence stays attached only to the exact route and scope it observed. A merged tool that reuses an observed write path may say so ("same write as the live-checked `set_fudge_points`, 2026-12-06").

## Validation (every slice)

```bash
go test -count=1 ./...
go vet ./...
git diff --check
```

- If `TestRulesBrowseDoesNotHoldHubMutex` is the only failure in a full run, rerun `go test -count=1 ./internal/localui/`. It is timing-sensitive under load, not a regression.
- Report failures and the final pass/fail line, not full logs.
- After any slice that adds, removes or renames an MCP tool:
  1. Update `scripts/check-mcp.mjs` (its asserted tool count and per-tool assertions).
  2. Build: `go build -o dist/cse.exe ./cmd/cse`. CI builds it with `./scripts/package.ps1`.
  3. Run `node scripts/check-mcp.mjs dist/cse.exe`. It makes its own temporary UserInstall and writes nothing to Canvas.

`check-mcp.mjs` already fails at the branch point: it asserts 71 tools, and the source registers 76. Slice 01 corrects the count. From then on, every slice keeps it passing. The count reaches 52 in slice 08, and slice 09 replaces the count with the exact list of names.

**Tests stay proportionate.**
- One focused test per new rule, using the existing fake-Canvas fixtures.
- Delete tests together with the code they test.
- No coverage quotas, no test matrices.
- Local tests are never presented as Canvas Live proof.

## What these handoffs do not authorize

- Canvas Live writes, except the developer-run checks in slice 10.
- Real classes: CS8 has real students. Live checks use the Test Student, a teacher-owned test course, or, where the Test Student can't exercise the behavior, a real student the developer names for that check (slice 10's rules). Always with the developer present.
- Merging into `dev`, releasing, packaging, or changing any UserInstall or UserSync folder.
- Product decisions. If the code contradicts a contract here, or a slice needs a choice these files don't make:
  - **Consequential:** stop and report the conflict, with file:line evidence. That covers who is written to, what students see, grades, dates, credentials, or deleting teacher files.
  - **Local:** helper names, file splits and test layout are yours; match the surrounding code.
