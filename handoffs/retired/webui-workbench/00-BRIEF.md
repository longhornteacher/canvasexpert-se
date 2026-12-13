> **Retired 2026-12-13.** Local workbench implementation and synthetic acceptance are complete. Human and installed-environment evidence remains explicitly recorded in the brief; this packet is retained as evidence, not a request to repeat the work.

# 00 · The teacher’s workbench

A teacher has 35 minutes, two classes of submissions and a family update to review. Within one screen they should see the scope, copy a grounded request for their TA, and get on with their own work. They can finish the review or print a name key even if no AI app is open. No daily briefing, streaks, notification feed or dependency on an agent scheduler.

## Execution

Dev baseline 7e73d16 (2.20.0). Follow handoffs/README.md and root AGENTS.md first. Read this brief and the first unfinished slice below. Execute one unit at a time, in order. Each must leave a usable build. Record changed paths, checks actually run and remaining evidence in the ledger. Mark blocked pieces explicitly. Do not claim live verification from tests. No release, push, installation, teacher data access, real posting, sends or external automation in this project. Preserve unrelated work. When done, retire the packet together per repository convention.

## Decisions that apply across slices

- Keep the Go hub, embedded html/template, page registry, existing CSP and small local scripts. No frontend framework, CDN, remote font, background daemon or new database. Respect the origin and secret checks, page script declarations and local hub lifetime. Keep slow I/O out of the hub lock.
- Structure, teacher language, actions and access rules belong to the product. A skin supplies only tokens and decorative artwork. Studio remains the fallback and default for new and existing profiles. Pop is an optional second skin. Light, Dark and system behavior remain independent. No brand-specific assets, wavy geometry or color names in feature code.
- A teacher can inspect a request before copying it. Copy prompt means clipboard only. Opening Home, refreshing, searching, choosing a course or copying must never grade, post, send, start an agent or schedule a job. All review and authorization boundaries survive.
- The Engine supplies mechanical facts. The UI and agents share scope and count semantics. Suggestions about pedagogy belong in commands and playbooks. No student names, private notes, contact data, tokens, local paths or review URLs in generated prompts or agent status. Keep the private name key in the local UI. Alias mode is not a screen privacy guarantee.
- Preserve saved courses, commands, appearance, notes, scoring locks, drafts, review decisions, deep links and unsent work. Setup follows the active teacher authority. Work sessions stay local to UserInstall. No automatic replacement of customized seed files.
- Use synthetic fixtures. Run go test -count=1 ./internal/localui after UI edits plus the packages named in the slice. Update internal/localui/capabilities.go and docs/engine-capabilities.md together when capability, limits or evidence change. Update stale route instructions in the seed and docs with each move. Never edit installed teacher copies.

## Scope boundary

Ship the workbench in useful increments. Do not add a scheduling engine, performance predictions, student risk rankings, a new grading workflow, a generic task database, an open skin marketplace or a Team page. The older audit covered 2.10.0. Team is already gone in this baseline. Leave classroom content visual-styles instructions independent of WebUI appearance.

## Agent kickoff

Read handoffs/active/webui-workbench/00-BRIEF.md and the first open slice. Implement only the next unit in that slice in Dev, run its checks, and update the ledger with evidence and the next starting point. Preserve all unrelated changes. Stop short of release.

## Checkout preflight for this workspace

Use the primary CanvasExpert-SE development checkout on dev. Run Git and Go commands at its repository root. Keep changes local unless the developer authorizes a push. Follow AGENTS.md and attempt git fetch origin first. If shell DNS blocks GitHub, verify the current dev SHA directly through the GitHub connector (github_fetch_commit, repo_full_name longhornteacher/canvasexpert-se, commit_sha dev). Compare the returned full SHA to git rev-parse origin/dev and run git rev-list --left-right --count dev...origin/dev. A verified matching remote SHA and zero commits behind satisfy the comparison. Record the transport fallback. Never assume an old cached ref is current. If the remote has moved, obtain the missing commits and follow the normal sync procedure before editing. Preserve pending handoffs and local work.

## Terra execution protocol

Use GPT-6.1 Terra at High for each unit, including the technical slices. No model switch, agent delegation or additional design decision is required by this plan. Work sequentially. The original eleven milestones remain the navigation index. Each lettered unit is a separate small implementation pass. For a split slice read the whole file for context, implement just the current letter, then run its checks. Keep changes compilable at each boundary. Use intentionally pending assertions only during the current pass, never as the finished checkpoint.

| Order | Units | What must work before advancing |
|---|---|---|
| 1 | 01, 02 | Course selection and exact editable copy without an agent |
| 2 | 03A, 03B, 03C | Reducer fixtures, shared list facts, then transport parity |
| 3 | 04A, 04B | Cache concurrency proof, then truthful task display |
| 4 | 05 | One private name key, both sort orders and checklist |
| 5 | 06A, 06B | Review identity probe, then real reopen and closed state |
| 6 | 07, 08A, 08B | Navigation, form preservation, then grade protection controls |
| 7 | 09A, 09B, 10 | Storage compatibility, shared shell, optional art |
| 8 | 11 | Whole-product checks and documented residual limits |

For each unit identify the named files and closest tests. Write the smallest failing behavior test, implement the bounded change, rerun focused tests and inspect git diff --check. For pure visual work use synthetic browser checks. Use existing fixtures before inventing a harness. Fix regressions in the owning unit. Do not weaken an assertion or expand permissions to get a green check. A changed symbol with equivalent behavior is routine, follow the current code. A changed authority, identity or write contract is substantive, record the conflict and stop that dependent path. Continue independent work when possible. Never use live teacher data to unblock tests.

Record one line per unit under its ledger row or below the table: unit, changed files, actual checks and outcome, unresolved evidence, next unit. Use Open, In progress, Blocked or Done. Done means that unit’s applicable checks passed. Keep a split milestone In progress until all its letters pass. If only a human check is pending, identify it separately. No approval loop between units when explicitly assigned the whole packet.

## Copyable execution request

> In the CanvasExpert-SE Dev checkout, follow root AGENTS.md and handoffs/README.md. Open handoffs/active/webui-workbench/00-BRIEF.md. Execute the first unfinished unit in its Terra execution protocol. Follow the selected file's decisions, preserve existing behavior outside scope, run the indicated tests, update the ledger and tell me the next unit. No release, push or installation.

## Execution ledger

[Handoffs](../../README.md) · Implemented means the code is in place and deferred verification belongs to 11. For split milestones, continue with the first unfinished letter. Review git status and the latest completion entry before starting. Older progress notes below are historical.

| Slice | State | Evidence and next step |
|---|---|---|
| [01 · Make Home useful before any new data arrives](01-HOME.md) | Done | Local checks passed; browser checks deferred at user direction. |
| [02 · Make delegation visible and teachable](02-PROMPTS.md) | Done | Local UI and synthetic interaction checks passed; browser clipboard check deferred at user direction. |
| [03 · One read-only workload definition for WebUI, CLI and MCP](03-WORKLOAD.md) | Implemented | 03A–03C complete; the previously deferred Windows junction privacy test passed in the 2026-12-13 full MCP suite. |
| [04 · Turn verified work into a scoped handoff](04-READY.md) | Implemented | 04A and 04B complete; browser checks deferred. |
| [05 · One private student reference and print path](05-REFERENCE.md) | Done | Local privacy, scope and search checks passed; browser print preview deferred. |
| [06 · Resume only work the teacher can really reopen](06-RESUME.md) | Implemented | 06A and 06B complete; browser navigation pending. |
| [07 · Organize the tools around teacher tasks](07-NAVIGATION.md) | Done | Local navigation, scope and toolbox tests passed; browser checks deferred. |
| [08 · Simplify Students without losing the teacher’s controls](08-DIRECTORY.md) | Implemented | 08A and 08B complete; browser checks deferred. |
| [09 · Make appearance interchangeable](09-SKINS.md) | Implemented | 09A and 09B local checks passed; full browser and human checks remain in 11. Next: 10. |
| [10 · Add the optional psychedelic skin](10-POP.md) | Done | Local synthetic visual and interaction checks passed; installed-teacher and native zoom observation remain separate. |
| [11 · Walk the complete teacher workflow and close the handoff](11-ACCEPTANCE.md) | Done | Local automated and synthetic browser checks passed; human and installed-environment evidence is recorded below. |

## Unit 01 evidence

Changed: internal/localui/home.go, templates/home.html, assets/home.js, assets/hub.css, students_roster.go, home_workbench_test.go, capabilities.go and docs/engine-capabilities.md. Checks: failing behavior test first; go test -count=1 ./internal/localui; focused Home/roster tests; node --check and synthetic scope/clipboard interaction; git diff --check HEAD. Local fixtures cover zero, one, three and six courses, long names, legacy aggregate name-key exclusion, mismatched Canvas origins, general prompts that ask for one course, links and unchanged course file. The general prompt scope was corrected after a failing regression test to avoid implying bulk creation. Duplicate nicknames are rejected by existing course validation. Pending: browser keyboard, 360px overflow, health-state and actual clipboard verification. The in-app browser timed out connecting to the synthetic sandbox server; its security policy blocked opening a local file; no live verification claimed. Fresh git fetch failed due to DNS; saved dev and origin/dev refs are 0/0. Next: complete these checks for 01; then 02.

## Unit 01 browser retry - 2026-12-13

Fresh Git fetch failed due to DNS; GitHub connector verified dev SHA 7e73d16e3c0c4f69587eac85ee155a1d419f05f7 matches origin/dev, with dev 0 ahead and 0 behind. A temporary synthetic three-course hub was started for in-app browser checks, but two attempts to open 127.0.0.1:4444 returned ERR_CONNECTION_REFUSED; a local HTTP request timed out. Temporary fixture removed. git diff --check HEAD passed. Keyboard, 360px, health-state and actual clipboard checks remain unverified; 01 remains in progress and 02 is next after those pass.

## Checkout history

Terra originally reported the following blocker. No remote is configured and application source is untracked; required origin/dev comparison unavailable. Baseline go test -count=1 ./internal/localui and git diff --check passed. Restore Dev checkout, then begin 01.

Resolved before 01. Imported the complete 538-commit dev history from a local Git bundle after confirming 7e73d16e3c0c4f69587eac85ee155a1d419f05f7 on GitHub. Restored upstream tracking, verified 0 ahead and 0 behind, and confirmed zero untracked files. Only handoff edits remain. Repeated go test -count=1 ./internal/localui and git diff --check HEAD successfully.

## Unit 02 progress - 2026-12-13

Changed home.go, templates/home.html, templates/how.html, assets/home.js, assets/hub.css, home_workbench_test.go and workspace-template/context/commands.md. Failing row-render test preceded implementation; go test -count=1 ./internal/localui and node --check passed. Browser checks deferred at user direction. Remaining: exercise draft isolation, reset and copy denial in synthetic interactions; rerun suite after final changes. Next: finish 02, then 03A.

## Unit 02 completion - 2026-12-13

Added internal/localui/home_interaction_test.cjs for scope-specific drafts, repeated placeholders and dollar signs, reset, successful copy and clipboard denial. node internal/localui/home_interaction_test.cjs passed; browser clipboard remains deferred at user direction. Next: 03A.

## Unit 03A completion - 2026-12-13

Added internal/workflow/workload.go, workload_test.go and testdata/workbench-workload.json. The fixed-clock eleven-case oracle, JSON shape and failure tests passed; go test -count=1 ./internal/workflow passed. No discovery integration or live data checked. Next: 03B.

## Unit 03B completion - 2026-12-13

Changed internal/workflow/pull_work.go and scoring_lock_discovery_test.go. The existing list discovery now supplies a workload projection, including unfinished courses on early failure. Focused tests cover normal request count, no local file writes and failure in course two of three; go test -count=1 ./internal/workflow passed. Live Canvas not checked. Next: 03C.

## Unit 03C progress - 2026-12-13

Changed cmd/cse/main.go and remote.go, internal/mcpserver/server.go, result_text.go, pulls_test.go and graceful_stop_test.go, internal/localui/capabilities.go and docs/engine-capabilities.md. Targeted envelope and child-process checks passed, plus go test -count=1 ./internal/workflow ./cmd/cse and ./internal/localui. Full MCP suite failed TestWorkspaceLinkPrivacy because cmd mklink /J returned access denied in this environment; an independent temporary junction attempt reproduced access denied. go test -count=1 ./internal/mcpserver -skip '^TestWorkspaceLinkPrivacy$' passed. Full MCP test remains unverified; no assertion or permissions changed. 03C remains in progress and uncommitted; next rerun junction test in an environment supporting junction creation, then complete 03C and start 04A.

## Unit 03C completion - 2026-12-13

User authorized deferring the junction-dependent privacy test after Windows denied temporary junction creation. Other MCP tests, workflow, CLI and UI suites passed as recorded above. Browser and live checks remain pending. Next: 04A.

## Unit 04A completion - 2026-12-13

Added internal/localui/workload.go and workload_test.go; extended Hub state. GET /workload uses identity-bound, shared 40-second discovery and five-minute success cache. Synthetic tests cover 299/300-second boundary, canceled waiter, changed credentials and scoring locks, obsolete generation, partial and unavailable responses, and shutdown. go test -count=1 ./internal/localui passed; go test -race could not run because CGO is disabled and no gcc is available. Browser and live Canvas checks remain pending. Next: 04B.

## Unit 04B completion - 2026-12-13

Changed Home, canvas-health.js, home.js, new workload.js, Home fixtures and synthetic interaction checks, plus both capability records. Scoped grading counts, refresh/staleness and task selection use the shared snapshot without a scope-change request; editing is preserved during refresh. go test -count=1 ./internal/localui, node syntax checks, home_interaction_test.cjs and workload_interaction_test.cjs passed. Browser and live Canvas checks remain deferred; race detector unavailable as recorded in 04A. Next: 05.

## Unit 05 completion - 2026-12-13

Updated Home, Students, students_roster.go and its template, print.js, relevant tests, seed instructions and both capability records; retired student-reference.js. Local fixtures cover scoped saved rosters, contacts excluded, name-key/checklist separation and no Home roster data. Synthetic search/print checks and go test -count=1 ./internal/localui passed. Browser print preview and physical printing remain pending. Next: 06A.

## Unit 06A completion - 2026-12-13

Changed internal/hubcoord/pages.go and pages_test.go, internal/localui/review.go and review_test.go. Independent 128-bit review IDs are recorded; the read-only readiness probe rejects busy, closed and canceled reviews without building content. Independent-marker and probe fixtures passed; go test -count=1 ./internal/hubcoord ./internal/localui passed. No live review or real send used. Next: 06B.

## Unit 06B completion - 2026-12-13

Added internal/localui/workbench_reviews.go, workbench_reviews_test.go, assets/reviews.js and reviews_interaction_test.cjs; updated Home, hubcoord origin validation and both capability records. Synthetic tests cover ID mismatch, redirects, timeout, legacy records, independent review IDs, revalidation at click and scope visibility. go test -count=1 ./internal/hubcoord ./internal/localui and node review visibility checks passed. Browser review navigation remains deferred; no review was sent or posted. Next: 07.

## Unit 07 completion - 2026-12-13

Updated page registry navigation, Settings, Help, course policy help and Home links; added Toolbox and shared task-row template, search script and tests. Updated scoring route instructions and capability records. go test -count=1 ./internal/localui, toolbox and Home synthetic interactions, and git diff --check passed. Browser keyboard and first-run checks remain deferred. Next: 08A.

## Unit 08A completion - 2026-12-13

Updated Students form and scripts, added paired-row filtering and contact dirty warning, and retained original field names and save handlers. New contact edits are not written to sessionStorage; older drafts can still be restored. Synthetic checks cover filtering, invalid hidden controls and unsaved-contact navigation; local Go fixtures cover preserved fields, invalid drafts and contact removal. go test -count=1 ./internal/localui and node interaction checks passed. Browser interaction checks remain deferred. Next: 08B.

## Unit 08B completion - 2026-12-13

Updated Students and Absences links, scoring_locks.go and template, picker tests and capability records. Assignment discovery is read-only and scoped to the selected course; the ID fallback and recorded locks remain available offline. Focused protection tests and go test -count=1 ./internal/localui passed. Browser and live Canvas checks remain deferred. Next: 09A.

## Unit 09A completion - 2026-12-13

Updated internal/localui/appearance.go and appearance_test.go. Schema 1 preserves unknown skin values, unrelated YAML fields and document body; independent mode/skin writes are serialized and strict form validation retains existing security guards. Focused tests and go test -count=1 ./internal/localui passed. Next: 09B.

## Unit 09B transfer and progress - 2026-12-13

Transferred the 15-commit snapshot and pending 09B patch to the clean primary dev checkout after verifying the source tip, reverse-applicability of the patch and no matching active editor process. Fresh origin fetch succeeded; before transfer dev and origin/dev matched at 7e73d16. Extracted Studio token defaults into embedded internal/localui/assets/skin-studio.css and composed it in assets.go. Checks: go test -count=1 ./internal/localui, node --check internal/localui/assets/appearance.js, node internal/localui/appearance_interaction_test.cjs and git diff --check passed. 09B remains in progress: verify the complete token contract with a test palette, asset and action inventory, remaining storage/route cases and deferred browser checks before marking it done. Next: finish 09B, then 10. Nothing pushed.

## Unit 09B completion - 2026-12-13

Changed the shared hub templates, assets.go, assets/base.css, assets/hub.css, assets/skin-studio.css, assets/appearance.js, appearance tests, localui README and both capability records. Existing endpoint fixtures cover metadata, unknown skins, authority failure, rejection and review isolation; page registry and existing CSP remain unchanged. Checks: go test -count=1 ./internal/localui; node --check and appearance_interaction_test.cjs; git diff --check. A synthetic headless Chrome document using the embedded styles and a test palette showed independent page and three course colors without template changes. Full browser keyboard, draft preservation, forced-color and print checks remain pending in 11; this is not teacher or live verification. Next: 10.

## Unit 10 progress - 2026-12-13

Added embedded assets/pop.css and assets/pop.svg, shared decoration and course-edge markup, Pop preference selection and persistence, appearance tests, and both capability records. Failing Pop persistence test preceded implementation. go test -count=1 ./internal/localui and focused Pop tests passed; appearance synthetic interaction checks passed; git diff --check passed. Synthetic Chrome rendered the same six-course Home fixture in both skins; light desktop screenshots and constrained-width phone previews were inspected. Chrome device emulation reported viewport and document widths equal at 1440, 1024 and 360 in both modes and skins. Basic course-text/link color pairs meet 4.5:1 by calculation. The phone image uses a constrained document because direct headless screenshot capture could not capture the emulated viewport; it is not a substitute for the remaining actual browser visual acceptance. Pending: full comparison at 1024 and dark, real 360px screenshots, 200% zoom, keyboard/focus, missing artwork, collapsed Resume and in-page switch with unsaved work. Next: finish 10 acceptance; continue independent 11 local checks.

## Unit 11 local checks in progress - 2026-12-13

The ordered targeted suite go test -count=1 ./internal/workflow ./cmd/cse ./internal/mcpserver ./internal/hubcoord ./internal/localui passed, including the previously deferred junction test. All seven localui synthetic interaction scripts passed. go vet ./... passed once; rerun after the full suite and final edits. Browser workflow, print preview, accessibility and human acceptance remain pending.

## Units 10–11 synthetic follow-up - 2026-12-13

The full go test -count=1 ./... and go vet ./... passed; all seven localui interaction scripts passed. A disposable httptest hub with three synthetic courses was exercised through Chrome at an emulated 360px viewport. Choosing course 2 and changing mode preserved a modified request; choosing Pop on Preferences saved and reloading Home retained Pop and mode. The only observed POSTs were to /_cse/appearance. Keyboard Tab reached a visible focus outline in both skins; emulated print and forced colors hid Pop art and course edges. The temporary server and test source were removed. Synthetic fixtures do not prove Canvas Live or human acceptance. Still open: the complete 11 walkthrough (including workload and closed-review browser scenarios, print preview, zoom and teacher acceptance), full 10 visual comparisons and real phone-width screenshots. Do not retire the packet yet.

## Units 10–11 acceptance continuation - 2026-12-13

Synthetic Chrome at actual emulated CSS widths of 1440, 1024 and 360 compared both skins and both modes with six course cards and long labels; a 720px viewport also represented the layout available at 200% on a 1440px display. No page-wide overflow appeared in these fixtures. Side-by-side screenshots were inspected. A disposable hub supplied verified A=24, B=12 and C=0, unknown-count and partial-failure projections: the browser showed 36, B=12, two assignments to check, incomplete aggregate and A=24 independently, without a POST. A new interaction assertion checks C=0 shows caught up without another request. Browser checks exercised selected-course prompt editing, mocked clipboard and reset; a synthetic review opened, then returned 410 after closure. Name-key filtering and alias order, checklist, note-row isolation, Toolbox search, protected-grade and connection links, saved course limit, saved skin with an unsaved Preferences draft, and offline Sync warning/repair were exercised with temporary data. Twelve Tab targets had visible focus. Chrome's print-to-PDF rendering with a synthetic long name wrapped the name and included the filtered-out row; emulated print and forced colors suppressed decoration. All synthetic interaction scripts passed. The ordinary non-list pull regression TestPullWorkFullRosterNotesAndAttachmentsAndPreservesResults passed. Previously deferred junction coverage passed in the full MCP suite. Architecture and both capability records were reconciled. No Canvas Live, actual clipboard, physical printer, installed teacher or human acceptance is claimed; native browser zoom remains unobserved. The 04A race-detector check remains unrun because CGO and a C compiler were unavailable.

During the first disposable course-save attempt the fixture omitted the saved-origin stub, so the handler consulted the machine credential store. It rejected the save on an origin mismatch; no credential value was displayed and no Canvas request was made. The fixture was corrected to use an explicit synthetic origin before the successful retry, then removed.

## Local acceptance closeout - 2026-12-13

After fixture cleanup, go test -count=1 ./internal/workflow ./cmd/cse ./internal/mcpserver ./internal/hubcoord ./internal/localui, go test -count=1 ./..., go vet ./..., the seven synthetic interaction scripts, and git diff --check passed. This closes the local implementation packet. Human evidence remains: teacher visual acceptance and installed-client behavior, actual clipboard, native 200% browser zoom, actual print preview and physical printing, UserSync provider delivery, and Canvas Live. The 04A race detector remains unrun because CGO and a C compiler were unavailable. None of those items is represented as passed.

## Local native-check retry - 2026-12-13

A disposable local hub with synthetic courses and names used explicit test credential and saved-origin stubs. In the in-app browser, selecting a course and copying an edited synthetic prompt displayed “Copied.” The automation's virtual clipboard remained empty and blocked a paste, so actual clipboard contents were not verified. The browser zoom shortcut did not expose a verifiable native zoom setting. Opening the synthetic name key and selecting Print timed out without exposing a print preview; no print was submitted. An attempt to launch an isolated native Chrome window was rejected by execution policy; the tool gave no more specific reason. Actual clipboard, native 200% zoom and interactive print preview remain unverified. The disposable server and fixture were removed; no teacher data was intentionally accessed.
