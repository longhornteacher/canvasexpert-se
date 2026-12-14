package localui

import "fmt"

// SEExpansion keeps the CLI's edition label consistent with the WebUI.
func SEExpansion() string { return "Special Edition" }

// hubNavFor returns the shared primary and secondary navigation for a hub page,
// built from the registered pages' nav slots. Its arguments are internal route
// labels, never request data.
func hubNavFor(primary, secondary string, appearance ...appearanceData) string {
	var control string
	if len(appearance) > 0 {
		control = string(appearance[0].Control())
	}
	link := func(label, href string, current bool) string {
		if current {
			return fmt.Sprintf(`<a href="%s" aria-current="page">%s</a>`, href, label)
		}
		return fmt.Sprintf(`<a href="%s">%s</a>`, href, label)
	}
	entries := navEntries()
	// A primary with no page of its own (such as Cool tools) is a dropdown of
	// its sub-pages. It opens on hover or keyboard focus without a script, and
	// its label links to the first item so a tap always lands somewhere.
	hasTab := map[string]bool{}
	for _, e := range entries {
		if e.label == "" {
			hasTab[e.primary] = true
		}
	}
	menuDone := map[string]bool{}
	var tabs, secondaryNav string
	for _, e := range entries {
		switch {
		case !hasTab[e.primary]:
			if menuDone[e.primary] {
				continue
			}
			menuDone[e.primary] = true
			var items string
			for _, m := range entries {
				if m.primary == e.primary {
					items += link(m.label, m.href, primary == m.primary && secondary == m.label)
				}
			}
			cls := "hub-menu-label"
			if primary == e.primary {
				cls += `" aria-current="page`
			}
			tabs += `<div class="hub-menu"><a class="` + cls + `" href="` + e.href + `" aria-haspopup="true">` + e.primary +
				` <span class="hub-menu-caret" aria-hidden="true">▾</span></a><div class="hub-menu-list" role="group" aria-label="` + e.primary + `">` + items + `</div></div>`
		case e.label == "":
			label := e.primary
			if label == "Settings" {
				label = `<span aria-hidden="true">⚙</span> Settings`
			}
			if label == "Help" {
				label = `<span aria-hidden="true">?</span> Help`
			}
			tabs += link(label, e.href, primary == e.primary)
		case e.primary == primary:
			secondaryNav += link(e.label, e.href, secondary == e.label)
		}
	}
	if secondaryNav != "" {
		secondaryNav = `<nav class="hub-subnav" aria-label="` + primary + `">` + secondaryNav + `</nav>`
	}
	return `<header class="hub-header"><a class="hub-brand" href="/">CanvasExpert <span>SE</span></a><nav class="hub-nav" aria-label="Main navigation">` +
		tabs + `</nav>` + control + `</header>` + secondaryNav
}
