> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 11 — Keep one quiz resume record

Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md#internal-cleanup) first. Use its local validation steps.

**Outcome.** A quiz push carries the same record from the initial load through publication. A failed read cannot silently restart a push or skip the saved-accommodation check.

## Why

In `internal/workflow/quiz_author.go`, `PushQuiz` initializes stages even for ordinary quizzes. Hub delivery, audience changes and `finishQuiz` still reload the sidecar. Today `readSidecar` returns an empty record on both read and decode errors. In the unrestricted path, that can leave `stages == nil` at the publication guard. This is a code path identified in review. No live incident was observed.

## Work

1. Load once at the start of the push. Only a missing file starts a new record. Surface other read errors and malformed JSON before writing to Canvas or replacing the record. Keep valid older records that omit stages and initialize those stages in memory.
2. Follow all callers in `quiz_author.go`, `quiz_hub.go` and `quiz_audience.go`. Pass the same record through preparation, hub page creation, item delivery, audience application and finishing. Update the record before each existing atomic save. Remove rereads only after every writer uses that record.
3. Keep the existing identity and draft checks, accepted IDs, stage outcomes and save points. If a save fails after Canvas accepts work, preserve the existing error and resume behavior. Do not defer saves until the end.
4. Simplify the now-unreachable nil-stage branches in the push. Preserve the checks for incomplete audiences, saved accommodations, explicit skips and previously confirmed publication. Keep the on-disk format.

## Local proof

Extend `quiz_author_test.go` with a malformed existing receipt. Assert no Canvas write and unchanged receipt bytes. Reuse creation/resume, hub, audience and saved-accommodation fixtures. Verify a resumed push keeps accepted IDs, avoids repeating accepted work and cannot publish while required work remains incomplete. Check an older stage-less record through the same load path.

## Result — 2026-12-12

Done. `loadSidecar` replaces `readSidecar`: only a missing record starts fresh; read or decode errors stop the push (and quiz audience prepare/refresh) before any Canvas write. `PushQuiz` loads once and passes the same record to hub delivery, creation, items, `finishQuiz`, `applyQuizAudience` and `prepareQuizAudience`; nil-stage branches are gone because every push initializes stages. New tests: damaged receipt (no Canvas request, bytes unchanged) and a stage-less older record resumed without reposting items. `go vet ./...`, `git diff --check` and `go test -count=1 ./...` passed.
