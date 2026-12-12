> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 13 — Unify timing and custom status checks

Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md#internal-cleanup) first. Use its local validation steps.

**Outcome.** Pulling and posting the same Canvas submission agree about its custom status. Individual and group posting use the same saved timing comparison.

## Why

In `internal/workflow`, `pull_work.go:hasCustomGradeStatus` treats JSON zero and the empty string as absent. `late_timing.go:hasCustomStatus` treats both as present. The same raw value can produce different answers without any Canvas change. The two saved timing comparisons also duplicate the rule for older work that lacks custom-status evidence.

## Work

1. Read the group-work README, shared contracts and relevant grading slice before editing group code. Locate `observedTiming`, `timingMatchesBaselineFromWork`, `sameObservedTiming` and the known-field checks in `internal/domain/scoring.go`.
2. Use one custom-status interpretation for pull, gradebook facts, direct submission flags and posting. Preserve the pull convention for null, empty string and numeric zero. Preserve affirmative IDs, and keep field presence separate from the value so missing evidence stays unknown.
3. Put the shared known-field check and directional baseline comparison with `domain.ObservedTiming` if that removes duplication. Keep the saved baseline first. When it records custom status, the observation must know and match it. Older baselines that lack this field must remain usable. Keep the checks for late, seconds late and nullable policy status.
4. Keep comparisons against a requested new state separate from comparisons against a saved baseline. Preserve the existing treatment of custom statuses during writes and all teacher-directed timing values.

## Local proof

Use a small pull-to-post fixture for the two disputed representations. Check that an unchanged observation matches and a real custom-status change is detected. Reuse individual and group tests for unknown fields, older baselines and changed attempts. No saved work rewrite.

## Result — 2026-12-12

Pull, gradebook facts and posting share the custom-status interpretation; individual and group posting share the directional saved-baseline comparison. A fake-Canvas pull-to-post fixture covers empty string and zero, unchanged and changed to a real status.

`go test -count=1 ./...` passed on rerun; the first run failed `TestPullSummaryCountsObservedStatesAndSeparatesFetch`, which passed when rerun alone. The first run's failure detail was not retained. `go vet ./...` and `git diff --check` passed. No Canvas Live check was made.
