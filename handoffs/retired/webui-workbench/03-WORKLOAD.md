> **Retired 2026-12-13.** Local workbench implementation and synthetic acceptance are complete. Human and installed-environment evidence remains explicitly recorded in the brief; this packet is retained as evidence, not a request to repeat the work.

# 03 · Shared grading workload

Execute A, B, C separately. No redesign of grading eligibility. This is the definition used by 04 and 11.

## 03A · Pure projection

Create internal/workflow/workload.go and workload_test.go. Define WorkloadSnapshot with checked_at (UTC RFC3339), state and courses (non-nil ordered array). Course fields: course_id (int64), nickname, state, candidate_count (*int, never omit null), flagged_assignments (int), reason_code (optional). The additively exposed field is workload. No student or assignment detail here. Use three string states complete, partial, unavailable. Keep the same numeric ID encoding as the Engine. Test using a fixed clock.

Define a reducer over one expected course, its PullAssignmentSummary rows and whether that course finished classification. Preserve first-seen assignment order and count one (course ID, assignment ID) once. Identical duplicates collapse. Conflicting duplicates produce partial with reason conflicting_rows. Never sum candidate totals across groups of uncertain unit. For every row:

| Input | Contribution |
|---|---|
| skipped because zero, closed period or NoUnlockedScoringWork | Zero, even if original Canvas count was positive |
| listed and CandidatesKnown, individual, positive | One flag and Candidates |
| listed and CandidatesKnown, zero | Zero |
| listed, CandidatesKnown false, Canvas count positive | One flag, null count, complete if otherwise covered |
| listed, unresolved nil Canvas count and no known candidates | One flag, partial, null, unknown_count |
| listed group with uncertain unit and positive work | One flag, null, never count members as separate submissions |
| failed, not-reached or unexpected outcome | No guessed flag, partial, null, incomplete_discovery |

Assignment group labels (grade categories) are not student group submissions. Use the same grouped predicate as listUnlockedScoringWork. Carry a private fact into the reducer rather than assuming GroupID identifies every group. Ignore failure to fetch optional category labels when eligibility is unaffected. Unstarted or failed before usable data is unavailable with null. A completed empty course is complete with numeric zero. Top-level complete only if every expected course completed, unavailable for no usable results, else partial. No configured scope is a separate setup state. Do not expose error strings.

Use [the eleven synthetic cases](workload-cases.json) as the fixed oracle. In 03A copy this fixture to internal/workflow/testdata/workbench-workload.json and read that copy from Go tests so retirement of the handoff cannot break the build. Input keys describe a test-only adapter to the reducer, not a public API. Missing canvas_count means nil. A finished empty list is verified zero. An unfinished course with only failed rows is unavailable. Conflicting duplicates retain one flag and no candidate count. Compare exactly the listed expected fields, then assert nickname, timestamp, reason codes and permitted output keys separately. Use a fixed clock. Run go test -count=1 ./internal/workflow before 03B.

## 03B · Attach to existing list discovery

Use Service.PullWorkWithOptions(ctx, "", "", PullWorkOptions{Session:true, List:true}) once. Follow the same path for explicit CLI course. In pull_work.go initialize a local accumulator from the exact courses selected after the nickname branch. Retain c.Current && c.Owner == "" for automatic scope. Do not match by nickname. Add Workload *WorkloadSnapshot to PullReport with omitempty. In list mode only, call begin for the current course and finish with report.Assignments[summaryStart:] just before the existing list continue. Finalize in a defer on the named report, retaining earlier completed courses on early return. The failing course and remaining unstarted courses never become complete zero. Do not change fail-fast behavior, retries or normal pulls. If no report is available return an unavailable response at the UI boundary.

The baseline already bypasses students.Save and packet writes on List. Keep that branch. In-memory student upserts are not permission to save. No new submission or attachment fetch. Verify with temporary files and request counters. The typical unlocked Canvas row has no CandidatesKnown. It therefore shows assignment counts. Never trade accuracy for the illustrated “36”. No new tool or second discovery scan.

## 03C · Carry the projection through CLI and MCP

The default command prints text, not an existing JSON document. Keep pullWorkArgs and its tests unchanged. In cmd/cse/remote.go accept additive --workload-json only alongside --session --list. Print the existing report unchanged by default. Machine mode captures normal report stdout in a buffer and returns exactly one encoded JSON envelope {text, workload} on success or existing partial exit. Keep stderr separate. Structure the command wrapper so existing early exits and exit codes survive, and list failure without an envelope stays an error. Do not scrape tables or change retries.

In internal/mcpserver/server.go command, append that flag only to the child argv for pull-work with the two exact list flags. Preserve longCommand job keys, injected runner signature, deadlines and cancellation. Decode the envelope before merging stderr, expose optional typed workload on TextOutput, and preserve text/state/outcome. Keep field omitted for other operations. Respect the existing stale-adapter guard. For malformed success output report a protocol error, never a zero. If adding a direct workflow import would create a cycle, put only the two transport structs in internal/domain and use type aliases. Update CLI help and a synthetic example. Add no MCP input or new tool.

## Verification

Run go test -count=1 ./internal/workflow ./cmd/cse ./internal/mcpserver. Test raw positive counts without locks, null, grouped, closed period, protected assignment, new attempt after attempt-only lock, duplicate nickname, and B failing after A while C was never reached. Compare envelope round-trip against reducer fixture. Non-list stdout and MCP payloads must remain unchanged.
