> **Retired 2026-12-13.** Local workbench implementation and synthetic acceptance are complete. Human and installed-environment evidence remains explicitly recorded in the brief; this packet is retained as evidence, not a request to repeat the work.

# 06 · Reopen a live private review

## 06A · Discover the existing review safely

Source finding at 7e73d16: ReviewWithTest in internal/localui/review.go starts its own loopback listener. It already calls hubcoord.MarkPage(root, "review", origin, path) and removes the record on return. internal/hubcoord/pages.go records Kind, URL and Subject. An answering TCP port alone does not prove a review is pending. A record has no course scope, student count or reliable updated timestamp. Do not derive these from Subject. Do not inspect draft contents.

Add one small instance check. Generate an independent random 128-bit public page ID at review start. Never reuse the form secret. Add optional review_id,omitempty to PageRecord and a review-specific wrapper over the existing marker writer. Preserve MarkPage for every current caller and its cleanup semantics. Do not create a new persistent index. Legacy records without the ID continue to work for existing users but are not offered on Home.

Add a read-only HEAD /_cse/review-ready branch to reviewHandler.ServeHTTP after Host validation. While the handler is active and neither done nor canceled, return 204 with X-CSE-Review-ID matching the marker. Otherwise return 410. No build, template, subject, student information, secret, test-send, POST, side effect or CORS. Do not wait for a slow post. If the handler is busy, suppress the offer until the next read. Preserve /review GET and all original POST guards.

## 06B · Revalidate at the click

Use the existing root-scoped page registry. Filter kind review and valid 32 hex review IDs. Use hubcoord validation of the literal loopback origin. No request-supplied host, target or path. For readiness checks use a local HTTP client with proxies and redirects disabled, 500ms timeout and no cookies. Require 204 and a matching ID. Read away from h.mu. Do not have Home delete legacy markers on a failed HTTP check. If reusing OpenPageRecords, preserve its existing cleanup behavior, never broaden it.

Add same-origin GET /workbench/reviews, Unlocked:true, no-store, returning only active opaque IDs, never URL, path or Subject. Fetch separately after initial render, independently of Canvas health. For multiple entries use stable ID order and neutral labels “Review 1”, “Review 2”. Do not invent titles. Only show these under All active courses, including the one-course default when no narrower filter was explicitly selected. Hide empty section and expand the handoff area. Manual refresh rechecks it.

Open via a same-origin link /workbench/review?id=… in a separate tab with noopener and noreferrer. Look up that exact ID in the current root again and repeat readiness check. On success redirect only to the validated record origin plus literal /review with no-referrer and no-store. If invalid or gone show “This review has closed” and Back to Home. This GET only navigates. Never repeat a write or duplicate the review. No agent receives a new private-session link. No promise of cross-restart recovery.

## Verification

Use temporary hubcoord roots and synthetic local listeners. Test correct ID, wrong ID at a reused port, legacy marker, non-review, wrong root, bad host, timeout, redirect, canceled handler, two active reviews, completion between display and click, no records and selected course. Assert zero builds on HEAD, zero sends or posts during discovery and navigation. Exercise actual existing test-send and approval tests without real delivery. Run go test -count=1 ./internal/hubcoord ./internal/localui. If the current branch has replaced the private-review lifecycle, stop only this slice and record the conflicting symbol. Never substitute file scanning.
