> **Retired 2026-12-13.** Local workbench implementation and synthetic acceptance are complete. Human and installed-environment evidence remains explicitly recorded in the brief; this packet is retained as evidence, not a request to repeat the work.

# 05 · One private student reference and print path

Inspect students.go, students_roster.go, templates/students.html, templates/students_roster.html, assets/student-reference.js and print.js. Start from the dedicated /students/roster route and its existing student/alias sorting, Goes By column, per-course and all-course grouping. Preserve the current query contract.

- On Home add a Pokémon ↔ Real Name panel with Find a student or alias and Print name key. Use a deliberate “Open private lookup” action before showing real names. A field-shaped launcher may focus the search on the private page. Never preload the roster into Home HTML. No names in URLs, logs, clipboard prompts, session history or shared status. Explain that the printed sheet contains real names.
- On the private page filter locally by student name, preferred name and alias, case-insensitive. Respect current course or explicit all. Carry course and sort only across links. Keep results readable by keyboard. Clear resets results. No match is distinct from an unrefreshed roster. Show saved roster date when known, plus the existing save-before-print warning.
- Print the selected course or all courses in the selected order. A transient search must not silently shorten the printed roster. State the print scope beside Print. Letter portrait, white, black text, date, class heading, repeated columns, avoid splitting rows and start each course on a fresh page. Exclude contact data, notes, controls, wallpaper and navigation in both skins.
- Replace the three Students print choices with a single Name key link and course selector in the canonical view. Remove inline student-reference markup, duplicated print CSS, orphaned script and registrations only after parity. Preserve standalone Students behavior. Add a blank checklist option using the same saved roster, names plus five empty columns, labelled Print roster. Do not show aliases on a plain checklist.

## Done when

Test course boundaries, sorting both ways, preferred name, no matches, inactive course, no data and long names. Verify two-course print preview, header repetition and no private content in the initial Home response. Check protected print paths and script registrations. Use fake names only.

## Fixed routing and privacy decisions

Use the dedicated students_roster.go view. Keep its existing ByName, ByAliasHref and Back targets. Allow only an optional view=checklist variant, default key. Keep the existing course parameter and all value. Home launches this page with an explicit “Open private lookup” link and a “Print name key” preview link. Do not put a live search field inside Home. Print only after the teacher presses Print in the private view. Carry no search terms in links. Select a course or all on the private page using existing course IDs. Link from Students only in hub mode, leaving the standalone handler operable.

Add a labelled search input outside any form. In print.js, if the input exists, compare trimmed lowercase text against each row’s student, alias and preferred-name cell text. Toggle a CSS class, not hidden. Apply the hiding selector only under @media screen. Reset blank query, update a polite result count, and keep complete print rows regardless of filter. A checklist must omit the alias cells from the generated HTML. Use a fixture that includes phone numbers and parent contact names and assert their absence in both views. Retire assets/student-reference.js only together with its registration, script tag, inline copy and related tests. Keep the other callers of print.js working.
