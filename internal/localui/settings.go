package localui

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	embedded "canvasexpertse"
	"canvasexpertse/internal/platform"
	"canvasexpertse/internal/workspace"
)

type settingsCalendarPeriod struct {
	Name    string
	Dates   string
	Current bool
}

type settingsCalendar struct {
	Timezone       string
	SchoolYear     string
	CurrentPeriod  string
	Periods        []settingsCalendarPeriod
	NonSchoolCount int
	NonSchoolItems []string
}

// settingsData is homeData plus what only the Settings page needs.
type settingsData struct {
	homeData
	SettingsNav        template.HTML
	SettingsDraftClear string
	SetupOpen          bool
	SetupOrigin        string
	Voice              string
	FeedbackGuidance   string
	Calendar           *settingsCalendar
}

func init() {
	nav := []navSlot{{Primary: "Settings", Order: 50}}
	register(
		page{Path: "/settings", Methods: []string{http.MethodGet, http.MethodPost}, Template: "settings",
			Scripts: []string{"canvas-health.js", "drafts.js", "appearance.js"}, Connect: true, Nav: nav, Handle: (*Hub).settingsPageHandler},
		page{Path: "/rules-location", Methods: []string{http.MethodPost}, Handle: (*Hub).saveRulesLocation},
		page{Path: "/rules/browse", Methods: []string{http.MethodPost}, Unlocked: true, Handle: (*Hub).browseRules},
		page{Path: "/rules/test", Methods: []string{http.MethodPost}, Unlocked: true, Handle: (*Hub).testRulesLocation},
	)
}

func (h *Hub) settingsPageHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		h.saveSettings(w, r)
		return
	}
	message, notice := h.takeFlash()
	h.settingsRequest(w, r, 200, message, notice)
}

// settingsPage gathers the Settings page data.
func (h *Hub) settingsPage(_ string) settingsData {
	data := settingsData{homeData: h.pageData()}
	data.SettingsNav = template.HTML(hubNavFor("Settings", ""))
	if h.setup != nil {
		data.SetupOrigin = h.setup.prefill()
	} else {
		data.SetupOrigin = h.knownOrigin()
	}
	if h.root != "" {
		if g, _, err := readGrading(h.root); err == nil {
			data.Voice, data.FeedbackGuidance = g.Voice, g.FeedbackGuidance
		}
		data.Calendar = loadSettingsCalendar(h.root)
	}
	return data
}

func loadSettingsCalendar(root string) *settingsCalendar {
	cal, err := workspace.ReadSchoolCalendar(root)
	if err != nil {
		return nil
	}
	out := &settingsCalendar{
		Timezone:   cal.Timezone,
		SchoolYear: formatDateRange(cal.StartDate, cal.EndDate),
	}
	current, hasCurrent := mostRecentTermPeriod(cal, time.Now())
	if hasCurrent {
		out.CurrentPeriod = current.Name
	}
	for _, p := range cal.GradingPeriods {
		out.Periods = append(out.Periods, settingsCalendarPeriod{
			Name:    p.Name,
			Dates:   formatDateRange(p.StartDate, p.EndDate),
			Current: hasCurrent && p.Name == current.Name && p.StartDate == current.StartDate,
		})
	}
	for _, d := range cal.NonSchoolDates {
		out.NonSchoolItems = append(out.NonSchoolItems, formatShortDate(d))
	}
	for _, r := range cal.NonSchoolRanges {
		out.NonSchoolItems = append(out.NonSchoolItems, formatDateRange(r.StartDate, r.EndDate))
	}
	out.NonSchoolCount = len(out.NonSchoolItems)
	return out
}

func formatShortDate(raw string) string {
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(raw)); err == nil {
		return t.Format("Jan 2, 2006")
	}
	return raw
}

func formatDateRange(start, end string) string {
	if start == "" && end == "" {
		return ""
	}
	return formatShortDate(start) + " – " + formatShortDate(end)
}

func (h *Hub) settingsSection(w http.ResponseWriter, status int, message, notice, section string) {
	data := h.settingsPage(section)
	data.Message, data.Notice = message, notice
	h.render(w, status, tmpl("settings"), data)
}

func (h *Hub) settingsRequest(w http.ResponseWriter, r *http.Request, status int, message, notice string) {
	query := r.URL.Query()
	data := h.settingsPage(query.Get("section"))
	data.SettingsDraftClear = query.Get("clear")
	if query.Get("setup") == "1" {
		data.SetupOpen = true
	}
	if query.Has("setup_origin") {
		data.SetupOrigin = query.Get("setup_origin")
	}
	if query.Has("sync_root") {
		data.SyncRoot = query.Get("sync_root")
	}
	if query.Get("browse_cancel") == "1" {
		notice = "No folder picked. Nothing changed."
	}
	if query.Get("browse_error") == "1" {
		message = "The folder picker didn't open. Type or paste the folder's location in the box instead."
	}
	data.Message, data.Notice = message, notice
	h.render(w, status, tmpl("settings"), data)
}

func (h *Hub) saveSettings(w http.ResponseWriter, r *http.Request) {
	if !h.checkPost(w, r) {
		return
	}
	if h.needWorkspace(w) {
		return
	}
	config, body, err := h.readConfig()
	if err != nil {
		h.settingsSection(w, 400, "Couldn't read your settings. Try again.", "", "preferences")
		return
	}
	config.Aliases = r.PostForm.Get("aliases") == "on"
	if err = workspace.WriteTeacherDocument(h.root, "context/courses.md", config, body); err != nil {
		h.settingsSection(w, 400, "Couldn't save your settings. Try again.", "", "preferences")
		return
	}
	if r.PostForm.Get("return") == "home" {
		notice := "Hide names turned off."
		if config.Aliases {
			notice = "Hide names turned on."
		}
		h.redirect(w, r, "/", notice, "")
		return
	}
	h.redirect(w, r, "/settings?clear=prefs", "Settings saved.", "")
}

// saveRulesLocation explicitly binds this UserInstall to a teacher-selected UserSync
// directory. The shared rules helper validates and initializes the directory
// before persisting the local binding.
func (h *Hub) saveRulesLocation(w http.ResponseWriter, r *http.Request) {
	if !h.checkPost(w, r) || h.needWorkspace(w) {
		return
	}
	if r.PostForm.Get("action") == "local" {
		loc, err := workspace.SetRulesLocation(h.root, "", embedded.WorkspaceTemplate, "workspace-template")
		if err != nil {
			h.redirect(w, r, settingsDraftURL("connections", r.PostForm.Get("sync_root")), "", "Couldn't switch folders: "+err.Error())
			return
		}
		if loc.Mode != "local" {
			h.redirect(w, r, settingsDraftURL("connections", r.PostForm.Get("sync_root")), "", "Couldn't switch back to this PC. Try again.")
			return
		}
		h.redirect(w, r, "/settings?clear=sync#rules", "Your settings are now saved on this PC only.", "")
		return
	}
	syncRoot := strings.TrimSpace(r.PostForm.Get("sync_root"))
	if r.PostForm.Get("action") == "save" && syncRoot == "" {
		h.redirect(w, r, settingsDraftURL("connections", syncRoot), "", "Choose Browse and pick a folder first.")
		return
	}
	loc, err := workspace.SetRulesLocation(h.root, syncRoot, embedded.WorkspaceTemplate, "workspace-template")
	if err != nil {
		h.redirect(w, r, settingsDraftURL("connections", syncRoot), "", "Couldn't switch folders: "+err.Error())
		return
	}
	if loc.Mode == "sync" {
		notice := "Your settings are now saved in " + loc.RulesRoot + ". On your other PC, open Settings and choose the same folder."
		if adoption := seedAdoptionNotice(h.root); adoption != "" {
			notice += " " + adoption
		}
		h.redirect(w, r, "/settings?clear=sync#rules", notice, "")
		return
	}
	h.redirect(w, r, "/settings?clear=sync#rules", "Your settings are now saved on this PC only.", "")
}

func settingsDraftURL(_ string, candidate string) string {
	query := url.Values{"sync_root": {candidate}}
	return "/settings?" + query.Encode()
}

func inspectRulesLocation(root string) (workspace.RulesLocation, string, string, error) {
	loc, err := workspace.GetRulesLocation(root)
	if err != nil {
		return loc, "Unavailable", "CanvasExpert can't find where your settings are saved. It won't use this PC's old copy instead. Choose Browse and pick your OneDrive or Google Drive folder again.", err
	}
	if loc.Mode != "sync" {
		return loc, "This PC only", "Your settings are saved on this PC. To use them on another PC, choose a OneDrive or Google Drive folder in Settings.", nil
	}
	directory, err := os.Open(loc.RulesRoot)
	if err == nil {
		_, err = directory.ReadDir(1)
		_ = directory.Close()
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return loc, "Unavailable", "CanvasExpert can't open your settings folder, " + loc.RulesRoot + ". It won't use this PC's old copy instead. Make sure OneDrive or Google Drive is running and signed in, then choose Check the folder.", fmt.Errorf("couldn't open %s: %w", loc.RulesRoot, err)
	}
	return loc, "Available", "Your settings are saved in " + loc.RulesRoot + ". OneDrive or Google Drive copies them to your other PCs. If a change doesn't show up there, check that it's signed in on both PCs.", nil
}

func (h *Hub) browseRules(w http.ResponseWriter, r *http.Request) {
	if !h.checkPost(w, r) {
		return
	}
	if h.root == "" {
		http.Error(w, "Open the hub from a UserInstall before selecting teacher rules.", http.StatusBadRequest)
		return
	}
	candidate := r.PostForm.Get("sync_root")
	h.mu.Lock()
	pick, ctx := h.pickFolderFn, h.ctx
	h.mu.Unlock()
	if pick == nil {
		pick = platform.PickFolder
	}
	if ctx == nil {
		ctx = context.Background()
	}
	selected, err := pick(ctx)
	query := url.Values{"sync_root": {candidate}}
	switch {
	case err != nil:
		query.Set("browse_error", "1")
	case strings.TrimSpace(selected) == "":
		query.Set("browse_cancel", "1")
	default:
		query.Set("sync_root", strings.TrimSpace(selected))
	}
	http.Redirect(w, r, "/settings?"+query.Encode(), http.StatusSeeOther)
}

func (h *Hub) testRulesLocation(w http.ResponseWriter, r *http.Request) {
	if !h.checkPost(w, r) {
		return
	}
	if h.root == "" {
		http.Error(w, "Open the hub from a UserInstall before testing teacher rules.", http.StatusBadRequest)
		return
	}
	_, state, _, err := inspectRulesLocation(h.root)
	message := "Folder check: " + state + "."
	problem := ""
	if err != nil {
		problem = message + " " + err.Error()
		message = ""
	}
	h.mu.Lock()
	query := url.Values{"sync_root": {r.PostForm.Get("sync_root")}}
	h.redirect(w, r, "/settings?"+query.Encode(), message, problem)
	h.mu.Unlock()
}
