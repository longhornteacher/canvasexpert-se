> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 15 — Remove retired workflow remnants

Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md#internal-cleanup) first. Use its local validation steps.

**Outcome.** Delete unused scoring helpers and stop requesting course-wide date and override data for retake pairing.

## Work

Work in `internal/workflow`. Check current references before deleting. Read the group-work guidance before touching the group pull caller.

- In `session_discovery.go`, remove `sessionTimingCandidate`. Its receiver, course, assignment and student arguments do nothing. Call `timingCandidate(sub)` directly in `pull_work.go` and `group_pull.go`. Keep the other discovery helpers still in use.
- Remove unused `validateDateTime` and `review.go:compactText` and their unused imports. Leave unrelated review rendering alone.
- Rename `timetable.go` to reflect the remaining missing-grade policy lookup. Trace `courseLatePolicy` into `set_submission_apply.go`. Keep `Known`, `MissingEnabled` and `MissingDeduction`. Remove unused late deduction, interval and minimum fields. Keep the Canvas endpoint, JSON keys and distinction between a missing policy and a failed read.
- In `retake.go` and `quiz_author.go`, rename `sweepAssignments` for retake pairing and drop both `include[]=all_dates` and `include[]=overrides`. Keep pagination, assignment ID, title and description. Preserve marker-first pairing and the unique-original title fallback. Correct the stale comment about zero matches to reflect creation versus an existing match.

## Local proof

Run the existing scoring discovery, missing-grade and retake authoring fixtures. Inspect the assignment-list request in the existing fake if it asserts query parameters. Keep coverage for ambiguous titles and duplicate prevention. Confirm the retired symbols have no remaining Go callers. Leave historical receipts, retired notes and past seeds intact.

## Result — 2026-12-12

Removed the retired wrappers and unused fields, kept the missing-policy lookup and its error distinction, and limited the paginated retake-pairing list to ordinary assignment data. The fake authoring fixture checks the request; existing pairing, discovery and direct-write fixtures pass. Retired symbols have no remaining Go references.

`go test -count=1 ./...`, `go vet ./...` and `git diff --check` passed. No Canvas Live check was made.
