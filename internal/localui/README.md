# localui: adding and removing hub pages

A hub page is declared once, with `register(page{...})` in an `init` func in the file that owns the feature (see `pages.go`). Routing, method rules, CSP, nav entries and templates derive from that declaration; nothing in `hub.go`, `theme.go` or `assets.go` lists pages.

## Add a page

1. Create `<feature>.go` with the handler `func (h *Hub) fooPage(w, r)` and an `init` calling `register(page{Path: "/foo", ...})`.
   - `Methods`: defaults to GET; other methods get 405 + `Allow`. Handlers still call `h.checkPost` for POSTs (origin and secret).
   - `Template`: `"foo"` parses `templates/foo.html` at init. Render with `h.render(w, 200, tmpl("foo"), data)`.
   - `Scripts`: the `assets/*.js` files the template loads. They must match the template's `<script src="/_cse/…">` tags exactly or init panics; they set CSP `script-src 'self'`.
   - `Connect`: only for pages that poll Canvas health (a GET starts the health check). Pages loading `appearance.js` also receive `connect-src 'self'` for the local preference save, independently of Canvas health.
   - `Unlocked`: the handler runs without `h.mu` and must lock it around hub fields.
   - `Nav`: `navSlot{Primary, Label, Order, Href}`. An empty `Label` is the primary tab; otherwise a sub-tab of `Primary`. The template calls `{{nav "Primary" "Label"}}` to show it.
2. Put page-specific data in the feature's own struct (embed `homeData` if it needs the shared status fields); do not add fields to `homeData`.
3. Add `templates/foo.html` (copy a small one such as `how.html`) and any `assets/foo.js`.
4. Add tests for routes, attributes and headers. Do not assert copy.
5. If the feature changes a capability, update its short entry in `capabilities.go`; evidence goes only in `docs/engine-capabilities.md`.

## Remove a page

Delete the feature's `.go` file, its template, any script only it used, and its tests. Then:

- if a template or test of another feature links to it, remove that link (the nav entry disappears on its own);
- if the page was a capability record, update `capabilities.go` and `docs/engine-capabilities.md`.

`go build` and `go test ./...` fail at init or in the first test if a declared template or script is missing.

## Conventions

- Health states use stable keys (`checking`, `connected`, `rejected`, `unavailable`, `not_connected`) in Go, CSS `data-state`, scripts and the JSON `state`; the human label is separate display text. Never use copy as an identifier.
- `h.render` executes into a buffer and writes only on success, so a template error is a plain 500, not a truncated page.
- Handlers that wait on the network (such as `/setup`) are `Unlocked` and take `h.mu` only around hub fields.
- Earlier design briefs for this layout are in Git history.

## Derived, so never edited by hand

Route table and method rules (`pages`), CSP script/connect sources (`headers`), primary and sub-navigation (`hubNavFor`), template parsing and script/template consistency (`register`).

Shared pieces stay shared: `checkPost`, `render`, `redirect`, `needWorkspace`, `pageData`, the base CSS and `drafts.js`/`canvas-health.js`. Review pages (`review.go`) are one-shot servers with their own inline script and are not registered.

Family Contact and grade updates share that temporary review server. Free-form runs show one shared preview per message above private student recipient cards, with ordinary attachment filenames and per-student Skip. Inline preview images use local data URLs under `img-src data:`; the outgoing Outlook HTML uses CID attachments. The review digest includes shared previews, recipient facts and attachment bytes so edits require a fresh review. Only the teacher's Send or Drafts only action invokes delivery. See [the contract](../../docs/family-contact-flow.md).

Appearance is response-local data (`appearanceFor`), supplied by each page owner and applied on the document root before CSS paints. Active pages load the embedded `appearance.js` and save `request_secret` and exactly one of `mode` or `skin` to `/_cse/appearance`; ordinary form handlers are never involved. Terminal pages embed the same CSS/root mode without a control or external scripts, preserving shutdown behavior. Standalone callers pass the resolved UserInstall explicitly; rootless compatibility calls follow the OS.

## Skin contract

Hub skins supply tokens only. Studio is the fallback; mode (system, light, or dark behavior) is independent of skin. Shared CSS consumes `--wb-bg`, `--wb-surface`, `--wb-text`, `--wb-muted`, `--wb-border`, `--wb-focus`, `--wb-accent`, `--wb-accent-text`, `--wb-course-1`, `--wb-course-2`, `--wb-course-3`, `--wb-course-text`, `--wb-radius`, `--wb-stroke`, `--wb-heading`, `--wb-backdrop`, and `--wb-edge`. Missing decoration defaults to none. Review, setup and print remain conservative.

To add a bundled skin, register an allowlisted ID and label, embed a static CSS asset, define both light and dark tokens, and place any trusted decorative artwork in the shared decoration component. Keep markup, routes, actions, reading order, focus and contrast unchanged; no remote assets or executable artwork. Test storage compatibility, both modes, keyboard use, print and forced colors, then add the complete skin to Preferences. Appearance POSTs send the secret and exactly one of `mode` or `skin`.
