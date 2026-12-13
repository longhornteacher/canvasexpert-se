> **Retired 2026-12-13.** Local workbench implementation and synthetic acceptance are complete. Human and installed-environment evidence remains explicitly recorded in the brief; this packet is retained as evidence, not a request to repeat the work.

# 08 · Simplify Students without losing the teacher’s controls

Work in students.go, templates/students.html, absences.go, scoring_locks.go and associated scripts. Keep existing submission semantics and save behavior. Do not replace all private forms with a new API.

- Default roster shows Student, Goes By, Pokémon alias, tag, monitored status and Details. Add local filtering and a per-student disclosure for extra time, quiz time, fewer choices, contacts and private notes. Keep existing warnings about what actually changes Canvas. All fields remain within the original save form. Hidden or filtered rows must not be dropped, duplicated or reset. Show unsaved edits when changing courses. No contacts or notes on Home.
- Link Absences from the course roster with course preselected and a return link. Preserve dates, date ranges, removal, recorded history and local-only explanation. No new attendance integration.
- Rename the navigation label Scoring locks to Protected grades. Retain the original route. Offer course then assignment by name using existing authenticated assignment listing, with due date and ID to disambiguate. Keep the current ID lookup as a fallback. Revalidate course, assignment and student server-side. Preserve the distinct attempt-only and assignment-final decisions, final points, current Canvas grade link and explicit Reopen. No grade writes from this screen.
- Collapse administrative detail without hiding availability or existing recorded decisions. Update docs/SCORING-RULES.md navigation references and Help.

## Done when

Synthetic test with two students having the same preferred name. Edit one, filter to another, save and compare all persisted fields. Cover contact opt-outs, notes, invalid inputs, standalone editor, absence removal, renamed assignments, invalid IDs, new attempts and permanent protection. Confirm protected work stays excluded by slice 03.

## 08A · Roster mechanics

Keep the original form, students_version, request_secret, course and all original field names, radio groups and data-draft-fields. Render exactly one main row and one associated detail row per Ref in the original order. Use type=button, aria-controls and aria-expanded for toggling. No nested forms. Keep the existing contact and note controls, including JS hooks and “Add parent contact” indices. Use a screen-only local filter on names and aliases and hide both rows together. Never disable, clone, reindex, remove or virtualize filtered controls. If a hidden input is invalid, reveal the matching row and detail using a capture-phase invalid listener before focus. The private page alone may render private fields.

Retain drafts.js and its exact persistence allowlist. Never add contacts to sessionStorage. Cover contact changes with a dirty-page warning on navigation, roster refresh and course change. Suppress the warning for a valid originating save only. Reuse existing stale-version conflict handling. Submit the original full form. Test unchecking a box, removing a contact, a rejected save, an invalid field in a filtered row and standalone Save & close. Compare serialized fields before and after the layout change.

## 08B · Absences and protection entry points

Leave all existing POST handlers unchanged. Link to Absences and Protected grades with course only. Keep the existing scoringLockConfig, scoringLockCourse, scoringLockAssignment, loadScoringLockAssignment and recordScoringLock validation path. For /scoring-locks?course=N with no assignment, show the picker rather than parsing an empty assignment as a failure. Reuse authenticated workflow.Assignments for that validated course, GET only. Sort by displayed title then numeric ID. Option text includes due date when known and ID, value is decimal assignment ID. Use a separate GET fallback form for manual ID to avoid duplicate assignment fields. Do not fetch all courses when opening the page. On failure keep the manual form and recorded locks accessible. Preserve recorded-lock decisions and explicit Reopen. No save triggered by selecting a course, assignment or student.

Test invalid course, missing title, duplicate titles, no due date, fallback when offline and a mismatched assignment. Keep protections for new attempts versus permanent decisions intact. Verify README links and rerun the slice 03 protected-work fixtures.
