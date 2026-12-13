> **Retired 2026-12-13.** Local workbench implementation and synthetic acceptance are complete. Human and installed-environment evidence remains explicitly recorded in the brief; this packet is retained as evidence, not a request to repeat the work.

# 01 · Make Home useful before any new data arrives

Start in internal/localui/home.go, templates/home.html, assets/home.js, theme.go, pages.go and README.md. Retain pageData and the existing health checks. Build semantic sections using Studio first. Keep current routes reachable throughout the transition.

1. Keep one header. Under it, a compact connection strip shows Canvas host and existing health state, Sync folder basename or This PC only, and Aliases on/off. Details expose the full resolved path and last known local check privately. Local access never implies cloud delivery. Keep connect, conflict, disconnected folder and authentication fixes inline when relevant. Move permanent Test, Replace token and app setup links into details or Settings. Preserve notices and no-course setup.
2. Render active CourseRows in saved order. Each card has full nickname, Roster, Canvas and a separate scope button. Use the existing Students course route and validated Canvas origin plus numeric course ID. Never nest links inside buttons. Show no made-up totals. Use a Manage courses link. No numeric IDs as everyday labels. Long names wrap.
3. Default to All active courses, or the only course when there is one. Choosing a card updates a visible scope label, prompt text and applicable tools together. Clear selection restores all. Keep scope in the page only, keyed by course ID, never by display order. No selection may silently broaden a targeted action.
4. Below cards place Hand off to your TA with working commands, then Quick tools linking to existing name key, Students and Absences. No empty Resume panel. Later slices insert sections in order. Remove the sidebar, default prompt preview, repeated how-to prose and Any course button. Keep an accessible one-time explanation next to Copy prompt until slice 02.
5. Use a centered maximum reading width, three cards across on wide layouts, two at tablet and one on phones. Use grid wrapping for additional courses. Tools and working panels stack below 760px. Never rely on illustration to communicate state.

## Done when

Exercise no credential, no courses, one, three and six courses, repeated/long nicknames, unhealthy Sync, pending health check and unavailable Canvas. Existing prompts still copy, real links work, and store edits are untouched. Verify complete keyboard operation and no viewport overflow at 360px. No live workload query in this slice.

## Fixed build order

Keep the existing registry until 07. Edit templates/home.html and assets/hub.css first. Put new rules under .workbench. Use main max-width 76rem, 1rem gaps, three equal minmax(0,1fr) tracks from 1100px, two at 760–1099px, one below. Two-column working rows use 3fr 2fr, collapsing below 760px. Keep .home-status, data-canvas-health and all existing health hooks. Use aria-pressed on scope buttons and a visible All active courses reset. No clickable container around other links. Keep the single course selected. Exclude legacy owned rows from automatic aggregate scope. No additional picker for active courses.

Wire the existing home.js to data-course-id plus the display name. Pass IDs as decimal strings in DOM. Resolve names server-side. Derive the Canvas URL from the configured validated origin and /courses/{id}. Disable unavailable destinations with a reason, never a placeholder link. Before changing tests inventory existing selectors with git grep and replace only assertions tied to deliberately retired markup. Check the functional behavior they guarded.
