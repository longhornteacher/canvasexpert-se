package localui

import (
	"encoding/json"
	"net/http"

	"canvasexpertse/internal/workspace"
)

// The seating chart is a Cool tool with saved state: rooms shared across
// classes and each class's seats and private rules, in .cse/seating.json.
// Nothing here reaches Canvas or the agent.

type seatingStudent struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Absent bool   `json:"absent,omitempty"`
}

type seatingState struct {
	Version  string                  `json:"version"`
	Students []seatingStudent        `json:"students"`
	Rooms    []workspace.SeatingRoom `json:"rooms"`
	// Others counts, per room, the other classes that use it.
	Others map[string]int          `json:"others"`
	Chart  *workspace.SeatingClass `json:"chart"`
}

type seatingPageData struct {
	classToolData
	Secret string
	State  string
}

type seatingSave struct {
	Version string                 `json:"version"`
	Room    workspace.SeatingRoom  `json:"room"`
	Chart   workspace.SeatingClass `json:"chart"`
}

func init() {
	register(
		page{Path: "/tools/seating", Template: "tools_seating", Scripts: []string{"appearance.js", "seating-layouts.js", "seating.js"},
			Nav:    []navSlot{{Primary: "Cool tools", Label: "Seating chart", Order: 42}},
			Handle: (*Hub).seatingPage},
		page{Path: "/tools/seating/save", Methods: []string{http.MethodPost}, Handle: (*Hub).seatingSavePost},
	)
}

func (h *Hub) seatingPage(w http.ResponseWriter, r *http.Request) {
	data, ok := h.loadClassTool(w, r, "/tools/seating")
	if !ok {
		return
	}
	page := seatingPageData{classToolData: data, Secret: h.secret}
	if data.HasCourses {
		store, err := workspace.OpenSeating(h.root)
		if err != nil {
			h.home(w, 400, "Could not read the saved seating charts: "+err.Error(), "")
			return
		}
		key := workspace.SeatingClassKey(data.Instance, data.CourseID)
		state := seatingState{Version: store.VersionFor(key), Rooms: store.Rooms, Others: map[string]int{}}
		if state.Rooms == nil {
			state.Rooms = []workspace.SeatingRoom{}
		}
		for _, room := range store.Rooms {
			for _, k := range store.UsedBy(room.ID) {
				if k != key {
					state.Others[room.ID]++
				}
			}
		}
		inClass := map[string]bool{}
		for _, n := range data.Names {
			state.Students = append(state.Students, seatingStudent{Key: n.Key, Name: n.Name, Absent: n.Absent})
			inClass[n.Key] = true
		}
		if chart, ok := store.Classes[key]; ok {
			// Students who left the class drop out of the chart on display.
			for seat, who := range chart.Seats {
				if !inClass[who] {
					delete(chart.Seats, seat)
				}
			}
			state.Chart = &chart
		}
		b, err := json.Marshal(state)
		if err != nil {
			h.home(w, 500, "Could not prepare the seating chart.", "")
			return
		}
		page.State = string(b)
	}
	h.render(w, 200, tmpl("tools_seating"), page)
}

func (h *Hub) seatingSavePost(w http.ResponseWriter, r *http.Request) {
	if !h.checkPost(w, r) {
		return
	}
	data, ok := h.loadClassTool(w, r, "/tools/seating")
	if !ok {
		return
	}
	fail := func(code int, msg string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
	}
	if !data.HasCourses {
		fail(http.StatusBadRequest, "Choose a class first.")
		return
	}
	var in seatingSave
	if err := json.Unmarshal([]byte(r.PostForm.Get("data")), &in); err != nil {
		fail(http.StatusBadRequest, "The chart could not be read.")
		return
	}
	students := map[string]bool{}
	for _, n := range data.Names {
		students[n.Key] = true
	}
	if err := workspace.ValidateRoom(in.Room); err != nil {
		fail(http.StatusBadRequest, "Not saved: "+err.Error()+".")
		return
	}
	if in.Chart.Seats == nil {
		in.Chart.Seats = map[string]string{}
	}
	if err := workspace.ValidateClass(in.Chart, in.Room, students); err != nil {
		fail(http.StatusBadRequest, "Not saved: "+err.Error()+".")
		return
	}
	store, err := workspace.OpenSeating(h.root)
	if err != nil {
		fail(http.StatusInternalServerError, "Could not read the saved seating charts: "+err.Error())
		return
	}
	key := workspace.SeatingClassKey(data.Instance, data.CourseID)
	if in.Version != store.VersionFor(key) {
		fail(http.StatusConflict, "Not saved: this class or the room it uses changed in another window. Your chart is still on this page; copy anything you need before you reload.")
		return
	}
	store.PutRoom(in.Room)
	store.Classes[key] = in.Chart
	if err := store.Save(); err != nil {
		fail(http.StatusInternalServerError, "Could not save the seating chart; check file access.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"version": store.VersionFor(key)})
}
