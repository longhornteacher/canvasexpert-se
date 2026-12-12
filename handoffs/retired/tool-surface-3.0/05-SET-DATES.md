> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 05: `set_dates`

**Depends on** 04 (the effective-dates helper). **Kind of work:** careful, small. Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md) first.

**Outcome.** One call writes exact personal due, unlock and lock dates for named students across any number of assignments, with a preview first. It replaces the pull, read, edit, push loop per assignment for personal dates; `pull(kind=assignment_dates)` + `push_document` stays for base dates, sections and visibility.

CLI: `cse set-dates --input PATH|- [--preview]` (B1). MCP: destructive, external, run through `longCommand`. Add `set-dates` to `exit3Outcome`'s batch list.

```go
type SetDatesInput struct {
	Course  string    `json:"course"`
	Rows    []DateRow `json:"rows"`
	Preview bool      `json:"preview,omitempty"`
}
type DateRow struct {
	Student      string `json:"student"`             // B2
	AssignmentID int64  `json:"assignment_id"`       // a graded discussion's or New Quiz's assignment ID works too
	DueAt        string `json:"due_at,omitempty"`    // RFC3339 with offset; "none" = no date; omitted = keep
	UnlockAt     string `json:"unlock_at,omitempty"`
	LockAt       string `json:"lock_at,omitempty"`
	Remove       bool   `json:"remove,omitempty"`    // delete the student's own override; no dates with it
	Expected     *DatesExpected `json:"expected,omitempty"` // freshness: the preview row's `current`, copied whole
}
type DatesExpected struct {
	UnlockAt    string            `json:"unlock_at"` // the student's effective dates; "none" = no date
	DueAt       string            `json:"due_at"`
	LockAt      string            `json:"lock_at"`
	OwnOverride *OwnOverrideDates `json:"own_override"` // null = the student had no own override
}
type OwnOverrideDates struct {
	ID       int64  `json:"id"`
	UnlockAt string `json:"unlock_at"` // "none" = set to no date; "unset" = this override doesn't set the field
	DueAt    string `json:"due_at"`
	LockAt   string `json:"lock_at"`
}
```

**Input checks** (held row): unparsable dates, `remove` together with dates, a row with neither, the same student and assignment twice (both rows held), an `expected` missing any of its fields.

**Freshness, in brief B5's order.** This is the same protection the assignment-dates writer has (`overrideMatchesBaseline`, `assignment_dates.go:223`): a teacher who changes the override in Canvas while reviewing the preview must not have that change overwritten or deleted.
1. **Identity:** the student resolves and the assignment exists.
2. **Already done:** every requested field already equals the student's own override (for `remove`, the student has no own override). The row is `nothing`, whatever `expected` says.
3. **Freshness:** if `expected` is given, compare it with the live `current`: the effective dates and the own override's ID and dates. Any difference holds the row: "changed in Canvas since the preview: <field> is now <value>".
4. **Write.**

`expected` is optional in the tool. The personal-dates playbook (slice 08) requires it on every apply.

## What a row does

Classify the student's current override for that assignment with slice 04's effective-dates helper.

| Student's current state | Dates given | `remove: true` |
|---|---|---|
| Own override (ad hoc, exactly one student) | update it; send only the given fields; omitted fields keep their values (`preserveOverrideDates`) | delete it; the student falls back to section, group or base dates |
| On a shared ad hoc override (two or more students) | **held:** "on a shared override with N students; change this one in Canvas" | held, same reason |
| An exclusion (`unassign_item`) applies | **held:** "unassigned from this assignment in Canvas; change it there" | held, same reason |
| Inherited only (section, group, module (`context_module_id`) or base) | **create** an ad hoc override for this student; see below | `nothing` |

**Create fills every date.** A field the new override leaves unset is resolved by Canvas from the student's other covering overrides or the base. Sending only `due_at` could therefore silently move the student's lock date if Canvas resolved it differently than the helper does. So:
- Send all three fields.
- Requested fields take the requested values. Omitted fields take the student's **current effective** dates, from the helper.

This is the one non-obvious rule in this slice; test it.

**`"none"`** sends `null` for that field. On an update, `putOverrideDate` already does this.

**Canvas calls**, reusing the `assignment_dates.go` delivery code:
- create: `POST /api/v1/courses/:c/assignments/:a/overrides` with `{"assignment_override": {"student_ids": [id], "due_at": …, "unlock_at": …, "lock_at": …}}`
- update: `PUT …/overrides/:id` with only the changed fields
- remove: `DELETE …/overrides/:id`

**Reads, once per assignment:** the assignment, its overrides and enrollments. After apply, also re-read the touched students' submissions for `cached_due_date`.

## Preview, flags and results (B3)

- `current`: the student's effective `unlock_at`, `due_at`, `lock_at`, their `source` and `override_id`, and `own_override` (the student's own ad hoc override's `id` and dates, or null). It uses exactly the `DatesExpected` shape plus `source` and `override_id`, so the agent can copy it into `expected`.
- `requested`: what the row asked for. On a create, mark which fields were filled from current.
- `observed` (apply): the override's dates as Canvas returned them, and the student's `cached_due_date`.
  - If `cached_due_date` differs from the requested due date, add the note "Canvas uses a later due date from another override".
- **Resulting dates (preview and apply):** apply the requested change to the student's own override and run slice 04's helper again. Under Canvas's most-lenient rule, a section or group override can keep a later date. Then:
  - Report `resulting` dates.
  - Where a resulting date differs from the requested one, add the note "Canvas will keep the later <field> from <source>".
  - The row still writes. The student's own override then holds the requested dates, which take effect if the other override goes away.
- **Flags:**
  - `earlier_than_current`: any requested date earlier than the current effective one
  - `after_lock`: the resulting due date is after the resulting lock date
  - `changes_visibility`: the assignment is `only_visible_to_overrides`, so creating the override gives the student the assignment and removing it takes it away
- `nothing` when Canvas already holds exactly the requested dates. A rerun after apply therefore writes nothing (B5). An uncertain create is safe to compare on rerun: Canvas lets a student be in only one ad hoc override per assignment.

**Holds:**
- unknown student
- an assignment that is not found
- a student with no submission row on that assignment who is not enrolled
- the shared and exclusion cases above
- a checkpointed discussion, for the whole assignment: "dates are set per checkpoint; change them in Canvas"
- a Canvas refusal, for example a date in a closed grading period

These do not stop other rows or other assignments.

## Documentation (B8)

- **`engine-docs/formats.md`:** the input shape.
- **`docs/mcp-adapter.md`:** one row.
- **Capabilities:** one entry. Local tests only. It reuses the override writes behind `push_document` assignment-dates. Cite that route's own evidence status exactly as `engine-capabilities.md` states it.
- **Seed playbooks:** none yet. Slice 08 rewrites the personal-dates procedure around this tool.

## Tests

- Update own override, one field.
- Shared override held.
- Exclusion held.
- **Create for a student in a section with a different lock date:** all three fields are sent, and the lock keeps the section's value.
- Remove: own override deleted; inherited-only gives `nothing`.
- `none` clears.
- A duplicate row is held, along with its partner.
- `changes_visibility` on an `only_visible_to_overrides` assignment.
- A later section due date: the preview's `resulting` keeps it, with the note, and apply reports it through `cached_due_date`.
- A checkpointed discussion is held as a whole.
- A rerun writes nothing, including with the original `expected` after a successful apply.
- An own override changed in Canvas between preview and apply, given `expected`: held, and nothing is written or deleted.
- Two assignments in one call, one with a held row; the other still applies.

## Done when

Tests, vet, diff check and the MCP check pass: **59** tools.
