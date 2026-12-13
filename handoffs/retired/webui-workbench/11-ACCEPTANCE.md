> **Retired 2026-12-13.** Local workbench implementation and synthetic acceptance are complete. Human and installed-environment evidence remains explicitly recorded in the brief; this packet is retained as evidence, not a request to repeat the work.

# 11 · Walk the complete teacher workflow and close the handoff

Use a disposable synthetic Dev workspace and fake Canvas only. Do not open real teacher pages or send test mail. Preserve any work already in progress. Compare both skins with identical fixture data. Review docs, route inventory and existing tests before deleting dead markup or scripts.

## Required walkthrough

1. Start with no connection. Reach setup and select courses. Simulate disconnected Sync with saved settings. Confirm the problem is visible and no inactive setup is used.
2. Load three fake courses. A has 24 candidates, B has 12 and C has verified zero. Confirm 36 across all, then select B and check the prompt targets B alone. Edit, copy, reset, switch scope and copy again. Show that no grading starts. Repeat with ambiguous counts and one failed course. No false total or all-clear.
3. While the workload call is delayed, use saved private lookup, sort by alias and print a two-course name key. Filter Students, edit a note and verify a second row is unchanged. Check checklist output and no leaked contacts. Clear private results before returning Home.
4. Open a synthetic pending review registered by 06A. Close it elsewhere and retry. Verify no repeated action. Without eligible work the panel disappears. Validate any deferred source explicitly and remove unsupported promises from Help.
5. Find a less common task, customize its prompt, find protected grades, edit a course limit and reach connection repair via old and new entry points. Change skin and mode independently, then restart and check persistence.
6. Keyboard-only and 200% zoom. At 360px the entire page must not horizontally scroll. Local tables can scroll within labelled containers. Inspect contrast, focus and errors in both skins. Check print preview with synthetic long names. No network calls to third parties.

## Evidence and finish

Run go test -count=1 ./... and go vet ./... from Dev. Follow existing docs/build.md for necessary local setup. Report specific failures and unrun checks, never mark browser or Canvas Live verification from unit tests. Compare tool contracts, seed links, capability evidence, architecture and Help. Record what is actually resumable, which counts are estimates, and what remains for human review. Retire only completed scope under handoffs/retired per repository practice. Keep unresolved work visible. Release and installation remain separate developer actions.

## Repeatable release gate

Run the following checks against the same build and fixture. Log result, command, observed outcome, and unresolved items. No screenshots containing real people’s data.

| Fixture | Expected outcome |
|---|---|
| Known individual candidates 24 and 12, third course finished empty | 36 across all, 12 scoped to B, C caught up |
| Same raw Canvas counts without verified candidates, one listed assignment each | Two assignments flagged, never 36 verified submissions |
| A complete, B failed, C not reached | No aggregate success. A still usable |
| A protected, B new attempt after an attempt lock | Only B eligible if scoring rules otherwise allow |
| Legacy owner in configured courses | Excluded from automatic total and all-course handoff |
| Review closed between list and click | Closed message, no duplicate write |
| One old appearance file with only mode and one unknown skin | Both render Studio and retain mode |
| Custom command containing literal markup and a repeated placeholder | Literal text copied, no HTML execution |

Run the suite in order: go test -count=1 ./internal/workflow ./cmd/cse ./internal/mcpserver ./internal/hubcoord ./internal/localui, then go test -count=1 ./..., then go vet ./.... Repeat targeted tests after corrections. Include a negative check for changed public CLI behavior using an ordinary non-list pull fixture. Inspect the final diff for real credentials, student data, accidental build products and changes outside the named scope. Record UI evidence separately from Go results. A missing browser check is outstanding evidence, not a test pass.
