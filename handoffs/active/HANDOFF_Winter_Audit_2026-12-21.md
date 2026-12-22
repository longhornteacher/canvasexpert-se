# Winter-break audit: remaining work

**Status 2026-12-21, end of day.** An architecture audit at `49b7f8a` (2.21.5) found the design sound: no rewrite, package split or new framework is wanted. This records what is left. The findings are suggestions; the developer picks which to start, one at a time.

## Start here

- Audit fixes, item 1 and item 2 are on `origin/dev` (code through `ac8618e`). None of it is in a teacher release yet.
- **Recommended next: item 4** (direct writes stop cleanly). Item 3 needs a proposal the developer accepts before any change.
- Before the next release, run the Canvas Live checks below. Paper corrections writes real grades. Each check needs the developer's go-ahead and a test course.
- `go` on the PATH of the PC used for this work is 1.27.0; use the pinned `.tools/go1.27.1/go/bin/go.exe`. Packaging needs it (`-GoExecutable`).
- `internal/workflow` is the slow test package (about 50 s). Building its test binary once and running the test names in four parallel parts is faster.
- Branch `claude/paper-corrections-491c48` and its worktree are fully merged and on GitHub through `dev`, so they can be removed when the developer agrees.

## Done

1. `7b64d65`: edits of a restricted assignment or New Quiz keep `only_visible_to_overrides` (`pushUpdate`, `restoreRestriction` in `internal/workflow/author.go`; `assignment_restriction_test.go`).
2. `7b64d65`: the test that failed every GitHub run since 2026-11-04 compares canonical paths. The "Windows build" run passed at `1091ceb`.
3. `1091ceb`, item 1: paper corrections merged under Cool tools. Its score history was wrong as written and now reads the gradebook history feed; see the 2026-12-21 update in [its handoff](HANDOFF_Paper_Corrections_2026-12-13.md).
4. `ac8618e`, item 2: every tool description, Engine message and seed playbook names a focused format topic (`formatSections` in `engine_reference.go`). `engine_reference_test.go` fails on a pointer to the whole guide or to a missing topic.

## Canvas Live checks pending

- **Paper corrections:** the check listed in its handoff (a hand edit appears in the tray; Paper corrections and My call each give the right score and comment; a late submission keeps its deduction). Also look at the page in a browser: its script has no automated test, and nobody has opened it since the merge.
- **Restricted assignment:** on a disposable, unpublished, restricted assignment, push a date-only edit and confirm the restriction holds.
- On that same assignment, with one student override in place: does the update response return the override's date instead of the base date? The 2026-12-17 engine note had seven "uncertain" results and seven existing overrides, which suggests it. This is a guess. If true, `editPatchMatches` can't confirm base dates from that response and needs another source.

Record results in both capability records, separate from local tests.

## Remaining work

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
