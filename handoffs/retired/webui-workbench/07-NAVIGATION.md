> **Retired 2026-12-13.** Local workbench implementation and synthetic acceptance are complete. Human and installed-environment evidence remains explicitly recorded in the brief; this packet is retained as evidence, not a request to repeat the work.

# 07 · Organize the tools around teacher tasks

Use the internal/localui page registry and its navSlot ordering. Keep old GET routes, form methods, secrets, selected sections, redirect targets and direct setup links working. Change navigation and contextual entry points before deleting redundant markup. No second router.

| Primary destination | Contents and migration |
|---|---|
| Home | Workbench. Logo always returns here. |
| Students | Existing /students. Directory, name key, absences and protected grades. |
| Courses | Existing /courses. Management and grade policy. |
| Toolbox | New /toolbox registered page. Direct utilities first, then All tasks from slice 02. |
| Settings gear | Existing /settings. Label for assistive technology. Connections, Preferences, Advanced. |
| Help | Existing /how plus link to capability details. Accessible through Settings and Toolbox. |

- Remove Classroom and Guide as top-level categories. Keep /connect in Connections, Files and System under Advanced, existing preferences plus Appearance under Preferences. Leave diagnostics, version, folder, shutdown, playbook comparison and replacement accessible. No loss of confirmation or warning copy. Keep /capabilities as an advanced evidence view, linked from Help. No technical evidence matrix on the workbench.
- Quick tools shows Print roster, Student notes, Name key if not already present, and All tasks. Use a real link to the appropriate course or a picker for multi-course tools. Grade reports that require an agent belong in All tasks with Copy prompt. Do not make a prompt look like an instant print operation.
- Toolbox presents available direct actions before agent tasks. Filter by plain language using task name and description. Include the same prompt component as Home, plus a short example of editing it. Optional scheduling advice belongs in Help only and must reflect client support. No new task engine or agent dependency for browsing.
- Course policy explanations become accessible help beside each existing input, keeping units and consequential blank versus zero distinctions visible. Do not change validations.

## Done when

Audit existing GET routes and navigation registrations. Exercise old bookmarks, first-run connection, bad token repair, Sync recovery, edit preferences, inspect advanced settings and reach Help from the keyboard. Search the seed and docs for retired navigation wording. Test no duplicate top-level links and no unreachable forms.

## Fixed navigation map

Keep existing registry and primary ordering values 10 Home, 20 Students, 30 Courses, 40 Toolbox, 50 Settings, 60 Help. Render the last two as labelled icon controls, not empty glyphs. Assign existing Students, Absences and Scoring locks to the Students primary in that order. Preserve /scoring-locks and use Protected grades for the label. Courses has no second chooser. Preserve exact existing section keys connections, preferences, files and system. Advanced is a disclosure with links to files and system. The AI app route remains reachable from Connections. Keep /how and /capabilities registered. Never create another set of settings POST handlers.

Parse shared task markup as a named template only for home and toolbox via the existing pageTemplate helper in assets.go. Keep matching script registrations per README.md. All tasks links carry only the selected numeric course, validated against current configuration. An unknown ID shows a clear error and requires reselection, never silently expands the scope. No saved dashboard layout or separate Help search index.
