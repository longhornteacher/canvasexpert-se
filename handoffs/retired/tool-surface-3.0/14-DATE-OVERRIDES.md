> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 14 — Use typed personal date overrides

Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md#internal-cleanup) first. Use its local validation steps.

**Outcome.** Preview, freshness checks and observation use the same representation of a personal override. Existing preview JSON remains usable as `expected`.

## Why

In `internal/workflow/set_dates.go`, the preview and readback paths build similar maps by hand. `datesBaselineMismatch` then asserts types back out of the preview map. The existing `DatesExpected` and `OwnOverrideDates` types already describe most of this information.

## Work

1. Extract one conversion from a Canvas override to `OwnOverrideDates`. Reuse the existing field formatting and course timezone. Compare typed effective dates and personal override fields directly, including override identity. Build the public map only at the report boundary.
2. Preserve the distinction between a missing expected key, an explicit null personal override, an inherited field, a cleared date and an unknown observation. Keep existing instant comparisons and mismatch reasons. Do not let an incomplete readback assert that an override is absent.
3. Separate the decision about create, update, remove or no change from the HTTP call and response interpretation. Keep shared-override protections, assignment visibility, section dates and the existing payload rules. No extra Canvas round trips.
4. Isolate decoding of wrapped and direct Canvas responses. Preserve the fix in `0fe5fa2`, including the separate cached-due-date observation and notes after accepted writes. Never fill missing observed values from the request.

## Local proof

Run the existing `set_dates_test.go` cases, especially `TestSetDatesReportsDirectCanvasResponseWithoutInventingOverride`. Reuse a preview as the expected baseline, then change only the personal override ID and confirm the stale row makes no write. Retain coverage for one-field updates, section locks, removal and shared targets.

## Result — 2026-12-12

Preview and response use one typed personal override conversion; freshness compares typed dates and identity. The action decision and Canvas response decoding are separate, and sparse responses leave unobserved fields unknown. Fake-Canvas tests cover the changed-ID hold and sparse response along with the existing date cases.

`go test -count=1 ./...`, `go vet ./...` and `git diff --check` passed. No Canvas Live check was made.
