package localui

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"canvasexpertse/internal/workspace"
)

// Cool tools are small classroom helpers that run entirely in the browser.
// They read the saved roster for names and never write to Canvas.

type pickerName struct {
	Name   string
	Absent bool
	// Key is the student's cross-PC identity (Canvas origin and user ID).
	Key string
}

// classToolData is what every Cool tools page gets: course tabs and the
// chosen class's names.
type classToolData struct {
	Appearance  appearanceData
	Path        string
	Message     string
	Tabs        []courseTab
	CourseID    int64
	CourseName  string
	HasCourses  bool
	Names       []pickerName
	AbsentCount int
	Instance    string
}

func init() {
	register(
		page{Path: "/tools/names", Template: "tools_names", Scripts: []string{"appearance.js", "name-picker.js"},
			Nav: []navSlot{{Primary: "Cool tools", Label: "Name picker", Order: 40}},
			Handle: func(h *Hub, w http.ResponseWriter, r *http.Request) {
				h.classToolPage(w, r, "/tools/names", "tools_names")
			}},
		page{Path: "/tools/teams", Template: "tools_teams", Scripts: []string{"appearance.js", "team-builder.js"},
			Nav: []navSlot{{Primary: "Cool tools", Label: "Team builder", Order: 41}},
			Handle: func(h *Hub, w http.ResponseWriter, r *http.Request) {
				h.classToolPage(w, r, "/tools/teams", "tools_teams")
			}},
	)
}

// classToolPage serves a Cool tools page for the chosen active course.
func (h *Hub) classToolPage(w http.ResponseWriter, r *http.Request, path, name string) {
	if data, ok := h.loadClassTool(w, r, path); ok {
		h.render(w, 200, tmpl(name), data)
	}
}

// loadClassTool reads the chosen course's names for a Cool tools page. It
// writes the error response itself and reports false when there is none.
func (h *Hub) loadClassTool(w http.ResponseWriter, r *http.Request, path string) (classToolData, bool) {
	if h.needWorkspace(w) {
		return classToolData{}, false
	}
	config, _, err := h.readConfig()
	if err != nil {
		h.home(w, 400, "Could not read context/courses.md.", "")
		return classToolData{}, false
	}
	raw := r.URL.Query().Get("course")
	course, selected := selectedCourse(config, raw)
	if !selected && raw != "" {
		http.Error(w, "Active course not found", http.StatusNotFound)
		return classToolData{}, false
	}
	data := classToolData{Appearance: appearanceFor(h.root, h.secret), Path: path, Instance: config.Instance, CourseID: course.ID, CourseName: course.Nickname, HasCourses: selected}
	for _, active := range config.Courses {
		if active.Current {
			data.Tabs = append(data.Tabs, courseTab{ID: active.ID, Name: active.Nickname, Selected: active.ID == course.ID})
		}
	}
	if !selected {
		return data, true
	}
	rosters, err := workspace.ReadRosters(h.root)
	if err != nil {
		h.home(w, 400, "Could not read the saved course rosters.", "")
		return classToolData{}, false
	}
	// Same refresh rule as Students: once per course each hub session.
	if !h.loaded[course.ID] {
		rosters, err = h.syncRoster(config, course, rosters)
		if h.loaded == nil {
			h.loaded = map[int64]bool{}
		}
		h.loaded[course.ID] = true
		if err != nil {
			data.Message = strings.TrimRight(err.Error(), ".") + ". Using the last saved class list, if there is one."
		}
	}
	students, err := workspace.OpenStudents(h.root)
	if err != nil {
		h.home(w, 400, "Could not read the student table.", "")
		return classToolData{}, false
	}
	members := rosterFor(rosters, config.Instance, course.ID).Members
	var roster []workspace.Student
	for _, v := range students.Rows {
		if _, ok := members[v.Ref]; ok && v.Instance == config.Instance {
			roster = append(roster, v)
		}
	}
	today := time.Now().Format("2006-01-02")
	absences, _ := workspace.OpenAbsences(h.root)
	names := pickerNames(roster)
	for i, v := range roster {
		row := pickerName{Name: names[i], Key: workspace.ContactKey(v)}
		if absences != nil {
			for _, d := range absences.Dates(v.Instance, v.Ref) {
				if d == today {
					row.Absent = true
					data.AbsentCount++
				}
			}
		}
		data.Names = append(data.Names, row)
	}
	sort.SliceStable(data.Names, func(i, j int) bool { return strings.ToLower(data.Names[i].Name) < strings.ToLower(data.Names[j].Name) })
	return data, true
}

// pickerNames returns the name each student goes by, adding a last initial
// when two students in the class share it.
func pickerNames(roster []workspace.Student) []string {
	first := make([]string, len(roster))
	count := map[string]int{}
	for i, v := range roster {
		name := strings.TrimSpace(v.FirstName)
		if name == "" {
			if f := strings.Fields(v.Name); len(f) > 0 {
				name = f[0]
			}
		}
		first[i] = name
		count[strings.ToLower(name)]++
	}
	for i, v := range roster {
		if count[strings.ToLower(first[i])] < 2 {
			continue
		}
		if f := strings.Fields(v.Name); len(f) > 1 {
			if last := []rune(f[len(f)-1]); len(last) > 0 {
				first[i] += " " + string(last[0]) + "."
			}
		}
	}
	return first
}
