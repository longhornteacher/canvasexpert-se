> **Retired 2026-12-13.** Local workbench implementation and synthetic acceptance are complete. Human and installed-environment evidence remains explicitly recorded in the brief; this packet is retained as evidence, not a request to repeat the work.

# 04 · Workload on Home

## 04A · Bounded hub service

Create internal/localui/workload.go and workload_test.go. Add a Hub field with one current generation, one last successful snapshot, optional in-flight completion channel, last result and cancel function. Inject a now function and list function for tests. Use h.ctx plus 40-second timeout for a shared fetch (hub WriteTimeout is 60s). No new goroutine per waiter. Register GET /workload with Unlocked:true and Connect:false. Keep Home health orchestration and normal origin/host protections. Use Cache-Control: no-store and JSON only. No request-supplied workspace or course. Accept only absent refresh or refresh=1. Return {state, snapshot, previous, reason_code}. Fresh success includes snapshot only. A current partial response never merges old and new totals. An unavailable response may include previous with original timestamp for the same identity. No paths or tokens.

Identity includes canonical root, active authority root, Canvas origin, credential fingerprint already used by health, ordered current course IDs and nicknames, and a digest of current scoring lock contents. No raw keys in responses, logs or cache keys. Treat inaccessible required setup as unavailable. Resolve file inputs outside h.mu. Under h.mu inspect/swap the short-lived state only. On key change bump generation, cancel old work and clear cached values. Do not use transient checking state as the identity. A miss creates a shared flight, a concurrent hit joins even on manual Refresh. A waiter whose request is canceled leaves without canceling other waiters. Each flight owns its done channel closed once on every exit. Recheck key and generation before publishing. Discard obsolete results. Serve a successful same-key snapshot for strictly less than five minutes. Do not cache failures for five minutes. No polling, no disk cache.

## 04B · Client and task selection

Register the script via the existing page registry. Trigger once per Home load at the first healthy state using the existing canvas-health.js update path. Never block initial template render. One explicit Refresh bypasses TTL. Newest request wins. Store the full snapshot in page memory and derive the visible subset on every scope change. No additional request on a filter change. Show checked time in local format and mark five-minute-old data stale on visibility return or one expiry timer. No timed network request.

| Condition, first match wins | Card | Scoring row |
|---|---|---|
| Setup missing | Connect or choose courses | No fabricated work |
| Pending | Checking… | General scoring starter |
| Failure or partial | Couldn’t check or Check incomplete, Retry | Check grading queue |
| Stale | Last checked plus time, Refresh | Check grading queue |
| Complete, positive verified individual count | N to grade | Grade N submissions |
| Complete, flags with unknown candidate total | N assignments to check | Check grading queue |
| Complete, no flags and zero candidates | Caught up | General starter only in All tasks |

Use correct singulars. Aggregate only when every in-scope course is current and complete and all counts are known. Partial all-scope does not disqualify a single independently complete course. Keep current saved custom tasks. When there is actionable grading, prepend the scoring row then fill up to three from the original order excluding only the unchanged stock scoring starter. Use this exact editable copy, replacing the scope with its unique label or “all my active courses”:

> Start a scoring session for {scope}. Check what still needs grading, respect my scoring preferences and protected grades, and show me what needs my judgment before posting anything.

If an edit is in progress, do not replace it, move keyboard focus or clear its selection during refresh. Show updated counts independently. Never inject a student name or hard-coded count in the copy.

## Verification

Fake clock at 299 and 300 seconds. Two tabs and concurrent refresh produce one request. Cancel one waiter, complete the other. Change credential or lock while A waits, complete B first and then release A. B must survive. Exercise unavailable Sync, timeout, shutdown, partial pages, scopes, errors and health transition twice. Use channels, not sleeps. Run go test -count=1 ./internal/localui and race tests if supported locally.
