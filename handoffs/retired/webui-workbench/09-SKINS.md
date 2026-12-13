> **Retired 2026-12-13.** Local workbench implementation and synthetic acceptance are complete. Human and installed-environment evidence remains explicitly recorded in the brief; this packet is retained as evidence, not a request to repeat the work.

# 09 · Make appearance interchangeable

Read appearance.go, assets/appearance.js, theme.go, assets.go, pages.go and README.md. Build one shared semantic DOM. Studio is the reference implementation. This slice must be independently shippable without any illustration.

1. Add optional skin to schema 1 in context/appearance.md alongside mode. Missing or unknown skin renders Studio. Preserve historical mode, markdown body and unrelated fields. Changing mode must not reset skin, and vice versa. Preserve OS fallback. Route through existing active authority, no fallback to an inactive local copy. On save error restore prior visible choice and announce failure. No request path derived from an arbitrary skin value.
2. Root attributes data-skin and data-appearance select allowlisted embedded CSS. All templates keep shared semantic classes and controls. Base CSS owns grid, order, typography scale, tap targets, focus, wrapping, error presentation and form behavior. Define CSS custom properties for background, surface, text, muted text, border, focus, accent and its text, three course fills and their text, radius, stroke width, heading stack, backdrop and decorative edge. Document the exact property names in internal/localui/README.md. Provide defaults for missing decoration.
3. A skin owns only those values, bundled licensed fonts or system fallbacks, optional static wallpaper and decorative pseudo-elements. No script, endpoint, page fork, data access, label changes, hidden actions or CSS reordering. The three course tones cycle by configured position. No semantic state conveyed solely by hue. Keep density, contrast and keyboard reach identical. Forced colors and print disable art. The private review, setup and print layouts retain conservative styling, no wallpaper.
4. Preferences offers a labelled skin picker, separate from Light/Dark. Only list complete bundled skins. Do not offer uploads. Provide a short add-a-skin recipe including embedded asset registration, both modes and checks.

## Done when

Test old schema, mode-only updates, new choice, missing assets, unknown skin, unavailable authority, rejected POST and a restart. Use a test palette to demonstrate no template branching. Check no external assets, no CSP weakening and unchanged route/action inventory.

## 09A · Storage and endpoint

Extend appearanceDocument with Skin string tagged yaml:"skin,omitempty" and an inline map for unrecognized YAML keys. Preserve schema 1 and document body. Add Skin to appearanceData with normalized default studio. A missing or unknown string is rendered as studio. A mode-only save retains an unknown stored skin value to support another PC. An explicit skin selection replaces it. Keep the existing saveAppearance(root, mode) entry as a wrapper over a shared read-modify-write helper. Serialize mutations in this process, reread the active document on every change, and use workspace.WriteTeacherDocument. Keep existing read failure behavior.

Use the existing /_cse/appearance handler, not an ordinary settings submit. Keep the same origin, host, POST, body cap, request_secret and rejection flow. Require exactly two form keys and single values: request_secret plus exactly one of mode or skin. Allowed modes stay light and dark. studio is the initial allowed skin. Add pop only in 10. Reject both, neither, duplicates, extras and unknown values. Keep mode success JSON exactly unchanged. Skin-only success returns {"skin":"studio"} or the selected allowed value. Do not add system as a stored value. Missing mode still follows OS. Test that private review actions and student saves never run on appearance POST.

## 09B · Rendering and switch

On hub pages set data-skin from normalized appearanceData. Leave bare wrappers, setup, private review and printable templates on Studio, preserving existing color mode. Use a labelled select in Preferences, outside unrelated forms. Extend appearance.js without assuming a mode button always exists. Disable both controls during a save, apply data-skin in place on success and restore the previous selection with a live error on failure. Do not reload the page, lose drafts or submit a surrounding form.

Use assets.go pageCSS composition with embedded static CSS. Base selectors consume --wb-bg, --wb-surface, --wb-text, --wb-muted, --wb-border, --wb-focus, --wb-accent, --wb-accent-text, --wb-course-1, --wb-course-2, --wb-course-3, --wb-course-text, --wb-radius, --wb-stroke, --wb-heading, --wb-backdrop and --wb-edge. Map to current Studio values first. Reserve aria-hidden decoration outside main and an empty decorative edge slot on every course card. No glyph in those slots carries meaning. Use trusted compile-time inline SVG markup without links, external references, scripts, foreignObject or user strings. Do not modify CSP. Do not use data URLs for background images under the hub's default-src none. Keep decoration excluded from focus, pointer events, forced colors and print. Only the shared decoration component knows which illustration to show.

Run table tests for every malformed form plus prior document fixtures, unavailable sync, subsequent mode/skin writes in either order, preserved body and extra metadata. Confirm one asset registry and unchanged action inventory.
