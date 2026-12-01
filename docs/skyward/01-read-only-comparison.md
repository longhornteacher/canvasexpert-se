# Skyward: first slice — live, read-only grade comparison

Status: proposed, 2026-11-16. A source-independent comparison core exists for synthetic normalized observations and confirmed mappings; it is not connected to either live gradebook. No Skyward interface, live read, or comparison has been verified. The teacher chose comparison as the first capability on the path toward working with Skyward live. This slice performs no writes in either system.

## Outcome

For a teacher-selected Canvas course, Skyward class/section, and grading period, read the current grade information available from both systems and show the teacher where comparable records agree, differ, or cannot yet be compared. The report must identify its scope and observation times and say what the values represent; it must not call a mismatch an error or presume that either system should overwrite the other. Support assignment-level comparison only where the live systems expose enough information to establish an unambiguous assignment and student match. Do not label an overall Canvas score as a Skyward term grade without evidence that their scopes and calculations are equivalent.

The immediate development step is a read-only investigation of the open, authenticated gradebook. Determine the supported read/export interface and what data it actually exposes before selecting an adapter or a file format. A successful browser session is not evidence of a stable API, export format, or permission to reuse session credentials. Do not invent an endpoint or treat a page capture as a complete gradebook when it may be filtered or paginated.

## First workflow

1. Identify the selected Skyward school year, class/section, term, and visible filter/page, and the selected Canvas origin and course. Surface scope or coverage that cannot be established.
2. Read Canvas through existing Engine access and retrieve Skyward data through an observed, authorized read-only route. Refresh each side for the comparison and record the retrieval times and any partial reads. Never perform a Skyward write as a side effect of navigation or reading.
3. Resolve course, student, and, if available, assignment identities with verified identifiers or explicit teacher-confirmed mappings. A similar title, row position, or name alone is not proof of identity. If the systems expose a common stable SIS identifier, establish its actual meaning and uniqueness in the selected scope before using it. Where that is unavailable, use a private teacher-facing mapping flow. Keep unresolved, duplicate, or conflicting matches out of comparisons rather than guessing.
4. Compare like values only: retain each system's displayed value, maximum or scale, grade status, and period when known. A zero, empty value, excused status, unpublished grade, and unavailable evidence are distinct. Do not calculate a difference when scales or semantics are unknown. Any normalization must use Engine arithmetic and be identified in the report.
5. Produce an alias-safe report with matched values and differences, unmatched records and reasons, and coverage/partial-read warnings. Do not expose real names, contact data, SIS identifiers, or credentials in agent-facing output when name hiding is on. The private matching interface may show the teacher the identity information required to resolve a mapping; it must not send that information to the agent.

No inferred match is permission to update a grade, and the comparison does not alter an existing rubric assessment, Canvas grade, Skyward grade, or late status. A later write capability needs a separate design and an explicit request for its scope.

## Storage and privacy decision

The teacher confirmed that reusable mappings **and comparison history** should follow them in Sync. This is an explicit exception for comparison history to the existing rule that grading-session results stay in UserInstall. Raw source snapshots stay in UserInstall. The history should contain only what is needed to understand a prior comparison, including scope, observation times, alias-safe result rows and coverage; keep raw source captures, browser session data and student work out of it. Establish the concrete format and retention behavior as the live source semantics become known. With no configured UserSync, the active teacher-setup authority is UserInstall.

Reusable, confirmed class/section, assignment, and student identity mappings are a candidate for the existing active teacher-setup authority; use private storage for mappings containing real identifiers, with scoped origin/year and collision checks. The current Canvas student store is private and exposes stable `student_ref` and alias to agent-facing work. Reuse that boundary rather than producing a name-to-alias file for the agent. Verify that any selected private path participates in setup migration and Sync routing; placing a new file under `.cse/` alone does not establish that contract. Protect concurrent updates and preserve existing mappings. If configured UserSync is unavailable, report the path problem and do not fall back to an inactive local copy.

Credentials, cookies, browser profile data, and tokens never belong in the shared records. Avoid retaining raw captures containing names or session material in agent-accessible paths. Updates to shared history must preserve other sessions and fail clearly if the configured authority is unavailable.

## Facts to establish from the live interface

- What Skyward version and supported read or export routes are available for this account, and whether the active in-app browser session can be used by the Engine without copying credentials or relying on an ephemeral UI session.
- Which stable identifiers are visible for a school year, section, term, student, and assignment; whether the teacher can confirm or correct mappings privately; and whether identifiers remain stable across sessions.
- Whether one Canvas course covers multiple Skyward sections and whether shared assignments have equivalent point scales, due dates, category weights, and term placement.
- Which values and statuses Skyward displays or exports, whether a late adjustment is included, and how blank, missing, excused, excluded, and unposted work are represented in each system.
- How navigation, filters, pagination, loading, access denial, and session expiration affect completeness, and whether the authorized read path provides complete current values.
- Comparison-history retention and the intended cross-install browsing experience; the teacher has already confirmed that mappings and comparison history follow in Sync and that raw snapshots remain local.

## Implementation acceptance

- A teacher can select an observed Skyward scope and a configured Canvas course; both reads are genuinely read-only and partial coverage is visible.
- Confirmed mappings use private identity handling; ambiguous or duplicate identities never silently compare. Reports use aliases when configured and distinguish unknown from zero and from an actual mismatch.
- Comparable values carry source, scale/status, period, and observation time. Differences are calculated only when the relevant semantics are established; unavailable data stays unavailable.
- Storage follows the resolved Sync decision, preserves existing data, and fails clearly if the configured authority is unavailable. No credentials or raw private identity are exposed in ordinary agent output.
- Synthetic tests cover matching collisions, missing and excused values, mismatched scales/periods, partial reads, and configured shared-authority routing. A real read-only check is reported separately from local tests, including its actual scope and limitations. Update `internal/localui/capabilities.go` and `docs/engine-capabilities.md` only when a capability or verification status actually changes.

## Existing Canvas building blocks

`internal/workflow/parent_report.go` already constructs pseudonymized Canvas assignment facts with `student_ref`, alias, assignment ID, point maximum, released score, submission status, period, and `as_of`. Its scope and release rules were designed for parent updates, so assess whether they fit this comparison before reusing it; do not assume it captures every grade or section. `internal/workspace/students.go` and the active rules-location resolver define the private identity and UserSync boundaries. These are starting points, not an assertion that the comparison is implemented.

`internal/skyward` supplies a tested, in-process comparison core for explicit one-to-one pairs and already normalized values. It has no client, endpoint, command, persistent records, matching UI, or real-source adapter. The caller must establish compatible period and scale semantics, report unmatched source observations and coverage, and ensure its safe references are actually safe to expose. Local tests do not establish a live Skyward capability.
