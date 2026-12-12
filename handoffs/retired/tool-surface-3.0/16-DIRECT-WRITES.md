> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 16 — Trim repeated direct-write plumbing

Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md#internal-cleanup) first. Use its local validation steps.

**Optional.** Keep only changes that make the three direct writes easier to follow. If the proposed helper needs command-specific switches, reflection or a new operation interface, leave those few lines duplicated and record the decision.

## Work

1. Compare `set-submission`, `set-dates` and `set-quiz-result` in `cmd/cse/remote.go`. Start with their identical report printing and exit handling. Keep typed inputs and service calls visible. Reuse `readBatchInput` in `cmd/cse/batch_input.go`. Preserve file and stdin support, command-specific usage errors, and preview when either JSON or the CLI flag requests it.
2. In `internal/mcpserver/server.go`, consider a small helper for `batchInputArgs` followed by `longCommand`. Keep the literal command choices, typed registrations, schemas and descriptions at each call site. Preserve canonical input paths, retry joining and long-command handling. Leave read-only commands alone.
3. Move `appendUniqueFlag` from `set_quiz_result.go` to `direct_report.go`. Place `submissionWriteBody` and `submissionObserved` next to the shared submission change logic if they still serve individual and group writes. Read the group-work guidance before moving code from `set_submission_group.go`.
4. Keep per-operation planning, identity checks, group handling, Canvas calls and observation in their respective workflows. No tool inventory, public JSON or storage changes.

## Local proof

Use existing CLI and MCP batch tests. Check that preview cannot be disabled by the other input source, reports print once, held or uncertain rows retain exit 3, and retries use the same long command. Preserve workflow error handling. Skip new tests for pure helper moves.

## Result — 2026-12-12

Shared the direct-report printing/exit handling and the three write adapters' batch-to-long-command plumbing. Typed inputs, command choices and preview ORs remain at their call sites. Moved the flag helper and shared submission helpers beside their common logic. Focused tests cover report output and held/uncertain exit codes and a repeated batch joining one running command.

`go test -count=1 ./...` passed on rerun. The first run failed the previously documented intermittent `TestPullDownloadsAttachmentsConcurrentlyAtClientCap` (peak five). `go vet ./...` and `git diff --check` passed. No Canvas Live check was made.
