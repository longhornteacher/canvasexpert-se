# Winter-break audit: remaining work

**Status 2026-12-21.** An architecture audit at `49b7f8a` (2.21.5) found the design sound: no rewrite, package split or new framework is wanted. This records what is left. The findings are suggestions the developer has seen; only the two marked done were approved. Ask which item to start; do them one at a time.

## Before starting

- Commit `7b64d65` (both fixes below) and the commit adding this file are on local `dev` and were **not pushed** when this was written. Check `git status -sb`.
- Branch `claude/paper-corrections-491c48` (four commits, worktree in `.claude/worktrees/`) exists **only on the PC where it was written**. It is not on GitHub. Don't clean up that worktree or branch before it is merged or pushed.
- `go` on that PC's PATH is 1.27.0; packaging needs the pinned `.tools/go1.27.1/go/bin/go.exe` (`-GoExecutable`).

## Done in `7b64d65`

1. Edits of a restricted assignment or New Quiz keep `only_visible_to_overrides` (`pushUpdate`, `restoreRestriction` in `internal/workflow/author.go`; `assignment_restriction_test.go`).
2. The test that failed every GitHub run since 2026-11-04 (143 of 143) compares canonical paths. Reproduced and fixed locally under an 8.3 temp path. Packaging and `scripts/check-mcp.mjs`, which GitHub never reached in that time, pass locally.

**Still to confirm**
- After a push, the "Windows build" run passes on GitHub.
- One Canvas Live check, with the developer's go-ahead: a disposable, unpublished, restricted assignment on a test course; push a date-only edit and confirm the restriction holds. Record the result in both capability records.
- On the same object, with one student override in place: does the update response return the override's date instead of the base date? The 2026-12-17 engine note had seven "uncertain" results and seven existing overrides, which suggests it. This is a guess. If true, `editPatchMatches` can't confirm base dates from that response and needs another source.

## Remaining work, in suggested order

### 1. Merge paper corrections
Follow [its handoff](HANDOFF_Paper_Corrections_2026-12-13.md); the copy on the branch has the implementation record.
- A trial merge conflicts only in `docs/engine-capabilities.md` and `internal/localui/capabilities.go`. With `dev`'s `capabilities.go`, it builds and `internal/localui` tests pass.
- `corrections.go` registers its page under the "Toolbox" menu, which 2.21.4 removed. Left alone, it creates a one-item Toolbox menu. Ask where it belongs; "Cool tools" uses orders 40–42.
- Untested: the Post and "My call" writes, the roster and tray reads, and the page script. Add a fixture test for the two writes. The Canvas Live check in its handoff is still pending.

### 2. Smaller reference reads for agents
Six tool descriptions in `internal/mcpserver/server.go` (`clear_work`, `set_submission`, `set_dates`, `set_quiz_result`, `school_calendar`, `gradebook_facts`) say "See engine_reference formats", which returns all of `engine-docs/formats.md` (131 KB). "Direct-write inputs" is about 3 KB and no focused topic includes it.
- Add focused topics in `EngineFormatSection` (`engine_reference.go`), accept them in `IsEngineReferenceTopic`, and point the six descriptions at them. Check that each tool's section exists in `formats.md`.
- Also narrow the full-guide pointers in `parent-updates.md`, `family-contact.md`, `native-content.md` and `setup.md`.
- Done when no tool description or playbook sends an agent to the whole guide for one operation.

### 3. One capability record
97 of 249 commits from 2026-11-01 to 2.21.5 edited both `capabilities.go` (117 KB) and `engine-capabilities.md` (129 KB) by hand. Propose one source to the developer before changing anything, for example the page rendered from a data file and the document kept for evidence only. Keep live, local and pending evidence distinct. Update the root `AGENTS.md` rule and `capabilities_test.go`.

### 4. Let direct writes finish cleanly
`gracefulStop` (`server.go:689`) lists only `post` and `push-quiz`. Closing the app, or the 15-minute limit, kills `set-submission`, `set-dates`, `set-quiz-result` and `clear-work` mid-batch. Found by reading the code, not reproduced. A rerun reports matching rows as `nothing`, so the main loss is the report.
- Adding the names is not enough: each loop also needs a `StopRequested()` check between students, as in `post.go:297`.
- `longCommand` tells the agent "Still pulling from Canvas" for writes too; reword it.

### 5. Engine gaps still open
From the teacher's engine notes, checked against the code:
- FITB with `options` but no `answer_mode` validates, then becomes a typed blank (`quizforge.go:503`; reproduced with `validate`). Refuse it or infer the mode.
- Modules: no prerequisites or "must submit" requirements, and no module deletion.
- An assignment can't be created restricted with no overrides yet (`validation.go:194`).
- FILEUPLOAD items have no file-count setting (`quizforge.go:758`). The teacher also saw the type restriction off in Canvas although the Engine sends it; that needs a live look.
- Written quiz items worth points but outside the attached rubric can't be scored through `item_scores`; `set_quiz_result` works.

Build only what the developer picks. Several older notes are already fixed; offer to clear those from `context/engine-notes.md`, which is the teacher's file.

### 6. One command table
A command's arity, timeout, stop behavior and partial-result label live in separate string-keyed lists (`arities` in `cmd/cse/remote.go`, `gracefulStop` and `exit3Outcome` in `server.go`). Item 4 is a result. Use one plain table, not a registry or framework, and do it with or after item 4. Keep MCP running the CLI as a child process: it starts in about 35 ms and isolates updates.

### 7. Tidying
- `docs/ARCHITECTURE.md` says "product line is 1.x" and carries superseded inline notes.
- Unused: `daysText` (`set_submission.go:369`).
- Git-ignored `tmp/` holds two throwaway programs that write to a real course, and `./...` compiles them. Ask before deleting.
- Developer's call: `internal/skyward` is imported by nothing (its plan is `docs/skyward/`); `docs/tutor-rooms-spec.md` is a design only.

## Not covered by the audit

No Canvas Live checks, no line-by-line review of `internal/workflow`, and no vulnerability scan of dependencies (`govulncheck` could not be built offline).
