package localui

import (
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/workspace"
)

type homeData struct {
	Appearance                                        appearanceData
	Secret, Message, Notice, CanvasOrigin, Root       string
	Program, Version                                  string
	CanvasHealth, CanvasHealthLabel, CanvasHealthNote string
	CanvasChecking                                    bool
	SyncHealth, SyncHealthNote                        string
	ActiveCourses                                     int
	PickedCourseID                                    int64
	CanvasHost, SyncName                              string
	CourseRows                                        []homeCourse
	Connected                                         bool
	ConnectionTested                                  bool
	Preferences, Aliases                              bool
	Students, Monitored                               int
	CanvasUser                                        string
	RulesMode, RulesRoot, SyncRoot, RulesError        string
	FoundSync                                         []string
	FoundSyncNote                                     string
	Commands                                          []homeCommand
	CommandRows                                       []homeCommandRow
	CommandsNote, PickedCourse, FirstPrompt           string
	InterventionRows                                  []interventionRow
	InterventionSource                                string
}

type homeCommandRow struct {
	Index                       int
	Name, About, Prompt, Filled string
	StockScoring                bool
}

type homeCourse struct {
	ID          int64
	Nickname    string
	CanvasURL   string
	PromptScope string
	ActiveScope bool
}

func init() {
	register(
		page{Path: "/", Template: "home", Scripts: []string{"canvas-health.js", "home.js", "workload.js", "reviews.js", "appearance.js"}, Connect: true,
			Nav:    []navSlot{{Primary: "Home", Order: 10}},
			Handle: func(h *Hub, w http.ResponseWriter, r *http.Request) { h.home(w, 200, "", "") }},
	)
}

func (h *Hub) home(w http.ResponseWriter, status int, message, notice string) {
	if notice == "" {
		notice, h.seedNotice = h.seedNotice, ""
	}
	data := h.pageData()
	data.Message, data.Notice = message, notice
	data.Commands, data.CommandsNote = homeCommands(h.root)
	if len(data.CourseRows) == 1 {
		data.PickedCourse = data.CourseRows[0].Nickname
		data.PickedCourseID = data.CourseRows[0].ID
	}
	if len(data.Commands) > 0 {
		scope := "one of my courses"
		if data.PickedCourseID != 0 {
			scope = data.CourseRows[0].PromptScope
		}
		data.FirstPrompt = fillPrompt(data.Commands[0].Prompt, scope)
	}
	scope := "one of my courses"
	if data.PickedCourseID != 0 {
		scope = data.CourseRows[0].PromptScope
	}
	var seed commandsDoc
	if b, err := seedBytes(commandsFile); err == nil {
		_, _ = workspace.ParseDocument(b, &seed)
	}
	for i, c := range data.Commands {
		stock := false
		for _, starter := range seed.Commands {
			if starter.Name == "Scoring session" && c == starter {
				stock = true
				break
			}
		}
		data.CommandRows = append(data.CommandRows, homeCommandRow{i, c.Name, c.About, c.Prompt, fillPrompt(c.Prompt, scope), stock})
	}
	data.InterventionRows, data.InterventionSource = homeInterventions(h.root, data.CourseRows)
	h.render(w, status, tmpl("home"), data)
}

func (h *Hub) pageData() homeData {
	data := homeData{Appearance: appearanceFor(h.root, h.secret), Secret: h.secret, Root: h.root, Program: h.programDir, Version: h.version, SyncHealth: "This PC only", SyncHealthNote: "Your settings are saved on this PC."}
	data.ConnectionTested = h.connectionTested
	data.CanvasHealth, data.CanvasHealthNote = h.canvasHealth, h.canvasHealthNote
	if data.CanvasHealth == "" {
		data.CanvasHealth, data.CanvasHealthNote = canvasHealthNotConnected, canvasHealthNote(canvasHealthNotConnected)
	}
	data.CanvasHealthLabel, data.CanvasChecking = canvasHealthLabel(data.CanvasHealth), data.CanvasHealth == canvasHealthChecking
	if c, err := h.loadSavedCredential(); err == nil {
		data.Connected, data.CanvasOrigin, data.CanvasUser = true, c.Origin, h.canvasUser
		if _, err := canvas.New(c.Origin, c.Token); err == nil {
			if u, err := url.Parse(c.Origin); err == nil {
				data.CanvasOrigin = "https://" + u.Host
				data.CanvasHost = u.Host
			}
		} else {
			data.CanvasOrigin = ""
		}
	}
	if h.root != "" {
		loc, health, healthNote, rulesErr := inspectRulesLocation(h.root)
		data.RulesMode, data.RulesRoot, data.SyncRoot = loc.Mode, loc.RulesRoot, ""
		data.SyncHealth, data.SyncHealthNote = health, healthNote
		if loc.Mode == "sync" {
			data.SyncRoot = loc.RulesRoot
			data.SyncName = filepath.Base(loc.RulesRoot)
		} else if rulesErr == nil {
			data.FoundSync = workspace.DiscoverUserSync(h.root)
			if len(data.FoundSync) > 0 {
				data.SyncHealth, data.SyncHealthNote = "Not connected", "This PC has a shared folder it isn't using yet."
				data.FoundSyncNote = workspace.UnconnectedSyncNote(data.FoundSync)
				data.SyncRoot = data.FoundSync[0]
			}
		}
		if rulesErr != nil {
			data.RulesError = rulesErr.Error()
		}
		if config, _, err := h.readConfig(); err == nil {
			data.Preferences, data.Aliases = true, config.Aliases
			for _, c := range config.Courses {
				if c.Current {
					data.ActiveCourses++
					nickname := strings.TrimSpace(c.Nickname)
					if nickname == "" {
						nickname = fmt.Sprintf("Course %d", c.ID)
					}
					row := homeCourse{ID: c.ID, Nickname: nickname, PromptScope: fmt.Sprintf("%s (course ID %d)", nickname, c.ID), ActiveScope: c.Owner == ""}
					if data.CanvasOrigin != "" && strings.EqualFold(strings.TrimRight(config.Instance, "/"), data.CanvasOrigin) && c.ID > 0 {
						row.CanvasURL = fmt.Sprintf("%s/courses/%d", data.CanvasOrigin, c.ID)
					}
					data.CourseRows = append(data.CourseRows, row)
				}
			}
		}
		if s, err := workspace.OpenStudents(h.root); err == nil {
			data.Students = len(s.Rows)
			for _, row := range s.Rows {
				if row.Monitored {
					data.Monitored++
				}
			}
		}
	}
	return data
}
