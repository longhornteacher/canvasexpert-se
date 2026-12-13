package localui

import (
	"fmt"
	"net/http"
	"strconv"
)

func init() {
	register(page{Path: "/toolbox", Template: "toolbox", Scripts: []string{"home.js", "toolbox.js", "appearance.js"}, Nav: []navSlot{{Primary: "Toolbox", Order: 40}}, Handle: (*Hub).toolboxPage})
}
func (h *Hub) toolboxPage(w http.ResponseWriter, r *http.Request) {
	data := h.pageData()
	data.Commands, data.CommandsNote = homeCommands(h.root)
	raw := r.URL.Query().Get("course")
	scope := "one of my courses"
	if raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		found := false
		if err == nil && id > 0 {
			for _, c := range data.CourseRows {
				if c.ID == id {
					data.PickedCourseID = id
					data.PickedCourse = c.Nickname
					scope = c.PromptScope
					found = true
					break
				}
			}
		}
		if !found {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprint(w, `<!doctype html><title>Choose a course</title><h1>Choose a course</h1><p>That course is not active. Please choose a course again.</p><a href="/toolbox">Choose a course</a>`)
			return
		}
	}
	for i, c := range data.Commands {
		data.CommandRows = append(data.CommandRows, homeCommandRow{Index: i, Name: c.Name, About: c.About, Prompt: c.Prompt, Filled: fillPrompt(c.Prompt, scope)})
	}
	h.render(w, http.StatusOK, tmpl("toolbox"), data)
}
