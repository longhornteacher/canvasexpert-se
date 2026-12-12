> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 03: Mechanical merges

**Depends on** 01. **Kind of work:** mechanical. Behavior is kept; only names and entry points change. Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md) first.

**Outcome.** One `pull`, one `validate`, one text writer, and one pair of private-page tools. The module-to-tag shortcut is gone. Fourteen tools go. Two new ones arrive (`pull`, `validate`), and three existing ones (`write_workspace_file`, `start_local_ui`, `local_ui_status`) absorb the rest.

## `pull`: one entry for the eight baseline pulls

```go
type PullInput struct {
	Course  string `json:"course"`
	Kind    string `json:"kind"`               // assignment | assignment_dates | quiz | page | discussion | rubric | group_set | group_memberships
	Target  string `json:"target"`             // see table
	GroupID int64  `json:"group_id,omitempty"` // page and discussion only: a group's own page or discussion
}
```

| kind | `target` | Old tool → old CLI | Runner |
|---|---|---|---|
| `assignment` | exact title, ID or link (as `pull_assignment.query`) | `pull_assignment` → `pull-item` | command |
| `assignment_dates` | assignment ID | `pull_assignment_dates` → `pull-assignment-dates` | command |
| `quiz` | the New Quiz's assignment ID | `pull_quiz` → `pull-quiz` | command |
| `page` | page URL slug, ID or link (as `pull_page.query`) | `pull_page` → `pull-page` | command |
| `discussion` | topic ID | `pull_discussion` → `pull-discussion` | **longCommand** (2 h timeout kept) |
| `rubric` | rubric ID | `pull_rubric` → `pull-rubric` | command |
| `group_set` | group set ID | `pull_group_set` → `pull-group-set` | **longCommand** |
| `group_memberships` | group set ID (was `group_category_id`; same Canvas ID) | `pull_group_memberships` → `pull-group-memberships` | **longCommand** |

**Checks:**
- For every ID kind, `target` must parse as an integer above 0 before anything runs. That gives the same errors the old adapters gave, and adds the checks `pull_discussion` and `pull_group_set` lacked.
- `group_id` must be 0 or positive. Any `group_id` on a kind other than `page` or `discussion` is an input error.

**CLI:** `cse pull KIND COURSE TARGET [--group ID]`. It replaces `pull-item`, `pull-assignment-dates`, `pull-quiz`, `pull-page`, `pull-discussion`, `pull-rubric`, `pull-group-set` and `pull-group-memberships`.
- Dispatch inside `remote.go` to the existing case bodies; move them into one function per kind if that's cleaner.
- Keep each kind's output and exit codes. `assignment_dates` still exits 3 when incomplete.
- Wrap the `assignment` kind's error with `workflowError`. Today `pull-item` exits 4 on a workflow error, while the other pulls exit through `workflowError`.

**Timeout.** `server.go`'s command timeout gives `pull-work` and `pull-discussion` 2 h. Key it on `pull` + kind `discussion` now.

## `validate`: one offline validator

```go
type ValidateInput struct {
	Path string `json:"path"`           // under courses/
	Show string `json:"show,omitempty"` // results files only: a student_ref or alias whose rendered feedback to preview
}
```

- **Route it through the CLI**, like every other tool, so the stale-adapter check applies. CLI: `cse validate PATH [--show REF]`.
- **Decide by content, not extension.** QuizForge when either holds:
  - the file contains `<QUIZFORGE_JSON>` (an envelope); or
  - its first non-space character is `{` and it decodes as QuizForge. Use `workflow.ReadQuizForge`, as `validate_quiz` does through `operations.go:validateQuiz`.

  Everything else is an Engine document or one of the three named context files, exactly as `main.go` handles them today.
- **Output:** QuizForge output keeps today's lines (`Valid QuizForge quiz: <path>`, `Title:`, `Items:`, `Warning:`). Engine documents keep theirs, including the timetable preview until slice 06 removes it, and `--show`.
- Retire `validate_quiz`'s in-process path from `operations.go`.

## `write_workspace_file` absorbs `write_draft`

**Inputs unchanged:** `path`, `content`, `expected_sha256`. Dispatch by the path's top folder:
- **`courses/`:** today's `write_draft` rules. Course confinement, the extension allowlist (`.md .yaml .yml .json .txt .vtt`) and always UserInstall.
- **Everything else:** today's `write_workspace_file` rules, unchanged:
  - `context/`, `playbooks/` and root `.md`/`.txt` through the teacher-setup authority
  - git-owned files refused, with the `Teacher_Override.md` guidance
  - `shipped/` refused

Remove the "use write_draft" refusal message.

**Fix in passing.** A bare-name write such as `score.md` resolves to `playbooks/score.md` through `readablePath`'s fallback. `IsGitOwnedPath` is checked on the name before resolution, so a git install's playbook can be overwritten.
- Check git ownership on the **resolved** relative path.
- Add one test: in a git install, writing `score.md` is refused when it resolves to `playbooks/score.md`.

**Tests.** `write_draft` is registered in `server.go:707`, not in `registerWorkspaceTools`. So `workspace_files_test.go`'s count of 4 stays 4. Remove the `write_draft` registration and its tests where they are.

## `start_local_ui` and `local_ui_status` absorb the family review page

```go
type LocalUIInput struct {
	Page   string `json:"page"`             // hub | setup | students | family_review
	Folder string `json:"folder,omitempty"` // family_review only: the run folder under courses/ that prepare_family_contact or pull_parent_report made
}
type LocalUIStatusInput struct {
	SessionID string `json:"session_id"`
}
```

**Starting a page:**
- `family_review` requires `folder`. The other pages refuse it.
- `family_review` does what `start_parent_review` does today:
  - folder validation through `coursePath`
  - reconnecting to an open review page for that folder through `hubcoord.FindPage`
  - the review child not being killed when the adapter stops
- The result carries a `session_id`, not a `review_id`.

**One session map.**
- Merge `s.reviews` into `s.sessions`. Review entries keep their extra fields.
- `local_ui_status`:
  - returns `state` (`pending`, `finished`, `failed`), and the URL only while pending
  - for `family_review`, also `outcome`, `result_path` and `revision_notes`, as `review_status` does now
  - for `hub` and `setup`, the setup fields as today
- An unknown `session_id` keeps today's error, with re-call guidance.

**Annotations:**
- `start_local_ui` stays non-destructive. Opening the review page writes nothing; families are emailed only when the teacher presses Send on that page.
- `local_ui_status` stays read-only.

**Remove** `start_parent_review` and `review_status`, from the MCP registrations and from `sessions_test.go`'s direct calls (move those tests to the merged functions). The CLI `parent-review` command stays: it is the page itself.

## Retire `assign_modules_by_tag`

- Remove the MCP tool, CLI `assign-modules` (help, `known`, arity, `parseAssignModules`), `internal/workflow/assign_modules.go` and its tests.
- Remove `assign-modules` from `exit3Outcome`.
- Agents build an `assign-to` draft from `list_modules` and `list_tags` and use `assign_to`. If a seed playbook mentions the shortcut, replace that with one sentence on that route.

## Remove (summary)

**MCP tools:**
- the eight `pull_*` baseline tools listed above
- `validate_document`, `validate_quiz`
- `write_draft`
- `start_parent_review`, `review_status`
- `assign_modules_by_tag`

**CLI:** the eight pull commands and `assign-modules`.

**`check-mcp.mjs`:** retarget every assertion that names a removed tool to the merged one:
- the pull assertions (lines ~109–121, 144–167, 177–178): check `pull`'s `kind`, `target` and `group_id` properties; check that `kind: "rubric", target: "0"` and `kind: "page", group_id: -1` fail; check that `group_id` with `kind: "quiz"` fails
- `write_draft` (~187–188, 216) → `write_workspace_file`, including the `courses/../context/escape.md` escape that must fail
- `validate_quiz` and `validate_document` (~242–317) → `validate`, keeping every example and every must-fail case
- `start_parent_review` and `review_status` (~82)

## Documentation (B8)

**Every seed playbook naming a removed tool**, including authoring, edit, quizzes, group-work, native-content, setup, parent-updates, family-contact, score, install, reading-check and teacher-context. The change is mechanical: `pull_page {course, query}` becomes `pull {course, kind: "page", target}`, and so on.

**`workspace-template/AGENTS.md`, `TEACHER.md`, `docs/mcp-adapter.md`:**
- Use one table row per new tool.
- Add the tools the table lacks: `check_reading` and `clear_work`, which it never listed, and, as of slice 02, `set_submission` and `set_quiz_result` in place of the four old writes.
- Mention `.vtt` among the course-file extensions.

**`engine-docs/formats.md`:** where it names a pull or validate tool.

**Capabilities:** entries whose text names the old tools. Same evidence, new names.

## Done when

- Tests, vet, diff check and the MCP check pass, at 69 − 14 + 2 = **57** tools.
- `grep` finds no removed tool or CLI name outside CHANGELOG history and retired handoffs.
