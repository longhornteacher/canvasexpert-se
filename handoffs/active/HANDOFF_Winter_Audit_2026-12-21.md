# Winter-break audit: remaining work

**Status 2026-12-21, end of day.** An architecture audit at `49b7f8a` (2.21.5) found the design sound: no rewrite, package split or new framework is wanted. This records what is left. The findings are suggestions; the developer picks which to start, one at a time.

## Start here

- Audit fixes, item 1 and item 2 are on `origin/dev` (code through `ac8618e`). Released in 2.22.0 on 2026-12-21.
- **Next is the developer's pick:** item 5 needs a choice of gaps, and item 7 is one keep-or-remove decision.
- The Canvas Live check below was still open when 2.22.0 was released. Paper corrections writes real grades. Each check needs the developer's go-ahead and a test course.
- `go` on the PATH of the PC used for this work is 1.27.0; use the pinned `.tools/go1.27.1/go/bin/go.exe`. Packaging needs it (`-GoExecutable`).
- `internal/workflow` is the slow test package (about 50 s). Building its test binary once and running the test names in four parallel parts is faster.
- Branch `claude/paper-corrections-491c48` and its worktree are fully merged and on GitHub through `dev`, so they can be removed when the developer agrees.

## Done

1. `7b64d65`: edits of a restricted assignment or New Quiz keep `only_visible_to_overrides` (`pushUpdate`, `restoreRestriction` in `internal/workflow/author.go`; `assignment_restriction_test.go`).
2. `7b64d65`: the test that failed every GitHub run since 2026-11-04 compares canonical paths. The "Windows build" run passed at `1091ceb`.
3. `1091ceb`, item 1: paper corrections merged under Cool tools. Its score history was wrong as written and now reads the gradebook history feed; see the 2026-12-21 update in [its handoff](HANDOFF_Paper_Corrections_2026-12-13.md).
4. `ac8618e`, item 2: every tool description, Engine message and seed playbook names a focused format topic (`formatSections` in `engine_reference.go`). `engine_reference_test.go` fails on a pointer to the whole guide or to a missing topic.
5. Item 4: `set-submission`, `set-dates`, `set-quiz-result` and `clear-work` finish the student or group in progress and report the rest as `not_started` (`stop.go`). Local tests only.
6. Item 6: argument counts, time limit, stop behavior and exit-3 label are one table, `internal/commands/commands.go`, checked equal to the old lists when it replaced them. No behavior change. Its last group lists the writers a cancel still kills (`push`, `set-tags`, `assign-to`, `copy-module`, `inbox-send` and so on); give one a clean stop only when it matters, with a `StopRequested()` check in its loop.
7. Item 3: the Capabilities page holds short status entries (400 characters at most, tested) and `docs/engine-capabilities.md` is the only evidence record. The page's old text that the record lacked or worded differently is under "Details moved from the Capabilities page" there; it repeats some facts and can be thinned as features get new evidence.
8. Item 7: outdated notes in `docs/ARCHITECTURE.md` and the unused `daysText` are gone, and the two throwaway programs in `tmp/` were deleted.
9. Item 5, first two gaps: `FITB` options without a mode are refused; `FILEUPLOAD` type limits work and `max_files` exists (checked in the Collab quiz editor).

## Canvas Live checks pending

- **Paper corrections, late submission:** a corrected score keeps its late deduction. This needs an open course with a late penalty and an enrolled test account. CS8 closed when its term ended on 2026-12-19.

Checked 2026-12-21 in Collab: restricted assignment edits, the student-override question (it was true, and is fixed), and the rest of the paper corrections check, page included. A development `ui` run opens the teacher's browser, and its Settings page can link the scratch folder to the real UserSync; that happened during this check. Use a scratch folder with no real roster, and close the page when done.

Record results in `docs/engine-capabilities.md`, separate from local tests, and update the page entry when its status changes.

## Remaining work

### 5. Engine gaps still open
From the teacher's engine notes, checked against the code:
- Modules: no prerequisites or "must submit" requirements, and no module deletion.
- An assignment can't be created restricted with no overrides yet (`validation.go:194`).
- Written quiz items worth points but outside the attached rubric can't be scored through `item_scores`; `set_quiz_result` works.

Build only what the developer picks. Several older notes are already fixed; offer to clear those from `context/engine-notes.md`, which is the teacher's file.

### 7. Developer's calls left from tidying
- `internal/skyward` is a tested comparison core imported by nothing (its plan is `docs/skyward/`); `docs/tutor-rooms-spec.md` is a design only. Keep or remove.

## Not covered by the audit

No Canvas Live checks, no line-by-line review of `internal/workflow`, and no vulnerability scan of dependencies (`govulncheck` could not be built offline).
