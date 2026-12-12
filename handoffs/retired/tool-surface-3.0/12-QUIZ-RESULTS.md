> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 12 — Consolidate quiz result interpretation

Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md#internal-cleanup) first. Use its local validation steps.

**Outcome.** Direct quiz changes and written-work scoring agree about ungraded items and conflicting attempt evidence.

## Why

`internal/canvas/newquiz_grading.go` formats a missing score as the literal string `<nil>`. Both workflow consumers interpret that string and `null`. In `setQuizResultRow`, the optional requested attempt and the quiz session already have checks. The item attempt comparison runs only for requested items. A fudge-only request can therefore ignore contradictory result rows.

## Work

1. Give `NewQuizGrading.Item` one explicit representation for an ungraded score. Check all consumers. Keep an explicit zero distinct from an ungraded item and surface unreadable non-null values. Keep the raw result used to preserve untouched items during a write.
2. In `internal/workflow/new_quiz_item_scores.go` and `set_quiz_result.go`, reuse the narrow attempt comparison used by `quizResultFacts`. Check the returned result for conflicting attempt evidence before planning a direct change, including a fudge-only change. Hold only the affected student on conflict. Preserve existing handling where there are no item rows. Do not require points-possible or other pull-only facts to change fudge.
3. Keep submission and session identity checks, exact arithmetic, absolute fudge, comment omission versus clearing, and the existing order of identity, no-change and version checks. Keep the public result and report formats.

## Local proof

Extend `set_quiz_result_test.go` with a matching submission and session but a conflicting item attempt on a fudge-only change. Expect a held row and no result PUT. Retain a successful fudge-only case. Exercise null and scored zero through the adapter and existing scoring fixtures. Assigning zero to an ungraded item still counts as a change.

## Result — 2026-12-12

Done. `NewQuizItemResult.Score` is empty for an ungraded item (absent or null), `"0"` for a scored zero; other values pass through and still hold as unreadable. `resultAttemptConflict` is shared by `quizResultFacts`, the `item_scores` write and `set_quiz_result`; both writes now check every item row before planning, so a fudge-only change holds on conflicting attempt evidence (results with no item rows are unchanged). New tests: fudge-only conflict held with no PUT, then a successful fudge-only change; ungraded vs scored zero through the adapter. `go vet ./...`, `git diff --check` and `go test -count=1 ./...` passed.
