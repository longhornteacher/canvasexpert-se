package localui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"canvasexpertse/internal/workflow"
	"canvasexpertse/internal/workspace"
)

type interventionRow struct {
	CourseID       int64
	CourseName     string
	StudentName    string
	Alias          string
	FailingCount   int
	MissingCount   int
	Monitored      bool
	MissingContact bool
	HasNote        bool
	Priority       int
}

func homeInterventions(root string, courses []homeCourse) ([]interventionRow, string) {
	if root == "" || len(courses) == 0 {
		return nil, ""
	}
	byNick := map[string]homeCourse{}
	for _, c := range courses {
		byNick[c.Nickname] = c
	}
	store, _ := workspace.OpenStudents(root)
	contacts, _ := workspace.OpenContacts(root)
	var notes map[string]string
	if all, _, notesErr := readNotes(root); notesErr == nil {
		notes = notesByRef(all)
	}
	rosters, _ := workspace.ReadRosters(root)

	type studentMeta struct {
		name           string
		alias          string
		monitored      bool
		missingContact bool
		hasNote        bool
	}
	byRef := map[string]studentMeta{}
	hasParent := func(s workspace.Student) bool {
		if contacts == nil {
			return false
		}
		c, ok := contacts.Students[workspace.ContactKey(s)]
		if !ok {
			return false
		}
		for _, p := range c.Parents {
			if strings.TrimSpace(p.Email) != "" || strings.TrimSpace(p.Phone) != "" {
				return true
			}
		}
		return false
	}
	if store != nil {
		for _, s := range store.Rows {
			name := strings.TrimSpace(s.Name)
			if name == "" {
				name = strings.TrimSpace(s.FirstName)
			}
			byRef[s.Ref] = studentMeta{
				name:           name,
				alias:          s.Alias,
				monitored:      s.Monitored,
				missingContact: !hasParent(s),
				hasNote:        strings.TrimSpace(notes[s.Ref]) != "",
			}
		}
	}

	// Track per-(courseID, ref) signals so each student appears once per course.
	type key struct {
		courseID int64
		ref      string
	}
	rowsByKey := map[key]*interventionRow{}
	ensureRow := func(c homeCourse, ref, fallbackAlias string) *interventionRow {
		k := key{c.ID, ref}
		if r, ok := rowsByKey[k]; ok {
			return r
		}
		meta, known := byRef[ref]
		name := meta.name
		alias := meta.alias
		if !known {
			name = fallbackAlias
			alias = fallbackAlias
		}
		if name == "" {
			name = alias
		}
		r := &interventionRow{
			CourseID:       c.ID,
			CourseName:     c.Nickname,
			StudentName:    name,
			Alias:          alias,
			Monitored:      meta.monitored,
			MissingContact: known && meta.missingContact,
			HasNote:        meta.hasNote,
		}
		rowsByKey[k] = r
		return r
	}

	// 1. Load directory students per active course from saved rosters.
	for _, c := range courses {
		for _, r := range rosters {
			if r.CourseID != c.ID {
				continue
			}
			for ref := range r.Members {
				meta, ok := byRef[ref]
				if !ok || !meta.monitored {
					continue
				}
				ensureRow(c, ref, meta.alias)
			}
		}
	}

	// 2. Determine the active (or most recently started) Term period from school-calendar.md.
	var periodName string
	var periodStart, periodEnd time.Time
	hasPeriod := false
	if cal, calErr := workspace.ReadSchoolCalendar(root); calErr == nil {
		if p, ok := mostRecentTermPeriod(cal, time.Now()); ok {
			if start, sErr := p.LocalStart(cal.Timezone); sErr == nil {
				if end, eErr := p.LocalEndExclusive(cal.Timezone); eErr == nil {
					periodName, periodStart, periodEnd, hasPeriod = p.Name, start, end, true
				}
			}
		}
	}

	// 3. Scan latest saved report.json for each active course, scoped to the most recent Term period.
	latestAsOf := ""
	for _, c := range courses {
		packet, ok := latestParentReport(root, c.Nickname)
		if !ok {
			continue
		}
		if hasPeriod && packet.Scope != nil && packet.Scope.PeriodEndDate != "" {
			if endDate, err := time.Parse("2006-01-02", packet.Scope.PeriodEndDate); err == nil {
				if endDate.Before(periodStart.Truncate(24 * time.Hour)) {
					continue
				}
			}
		}
		if packet.AsOf > latestAsOf {
			latestAsOf = packet.AsOf
		}
		for _, st := range packet.Students {
			for _, rc := range st.Courses {
				target, ok := byNick[rc.Course]
				if !ok {
					continue
				}
				failingCount := 0
				missing := 0
				for _, item := range rc.WorkDue {
					if hasPeriod && !itemInPeriod(item.DueAt, periodStart, periodEnd) {
						continue
					}
					if item.Submission == "not_turned_in" {
						missing++
					}
					if item.Percent != nil {
						raw := strings.TrimSpace(strings.TrimSuffix(*item.Percent, "%"))
						if v, parseErr := strconv.ParseFloat(raw, 64); parseErr == nil && v < 70 {
							failingCount++
						}
					}
				}
				meta := byRef[st.Ref]
				if failingCount == 0 && missing < 2 && !(meta.monitored && missing > 0) {
					continue
				}
				row := ensureRow(target, st.Ref, st.Alias)
				if failingCount > row.FailingCount {
					row.FailingCount = failingCount
				}
				if missing > row.MissingCount {
					row.MissingCount = missing
				}
			}
		}
	}

	var out []interventionRow
	for _, r := range rowsByKey {
		p := r.FailingCount*30 + r.MissingCount*10
		if r.Monitored {
			p += 25
		}
		if r.MissingContact {
			p += 10
		}
		r.Priority = p
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		if out[i].FailingCount != out[j].FailingCount {
			return out[i].FailingCount > out[j].FailingCount
		}
		return strings.ToLower(out[i].StudentName) < strings.ToLower(out[j].StudentName)
	})

	source := "Showing Monitored students — pull a parent update in your TA chat to include grade & missing-work signals."
	if latestAsOf != "" {
		datePart := latestAsOf
		if len(datePart) >= 10 {
			datePart = datePart[:10]
		}
		if periodName != "" {
			source = periodName + " · from saved reports (" + datePart + ") and Monitored students."
		} else {
			source = "From saved reports (" + datePart + ") and Monitored students."
		}
	} else if periodName != "" {
		source = periodName + " · " + source
	}
	return out, source
}

// mostRecentTermPeriod returns the active grading period for now, or if now is
// in a break between terms, the most recently started grading period.
func mostRecentTermPeriod(cal workspace.SchoolCalendar, now time.Time) (workspace.GradingPeriod, bool) {
	if p, err := cal.CurrentPeriod(now); err == nil {
		return p, true
	}
	if len(cal.GradingPeriods) == 0 {
		return workspace.GradingPeriod{}, false
	}
	loc, err := time.LoadLocation(cal.Timezone)
	if err != nil {
		loc = time.Local
	}
	today := now.In(loc).Format("2006-01-02")
	var best workspace.GradingPeriod
	found := false
	for _, p := range cal.GradingPeriods {
		if p.StartDate <= today && (!found || p.StartDate > best.StartDate) {
			best = p
			found = true
		}
	}
	if found {
		return best, true
	}
	return cal.GradingPeriods[0], true
}

func itemInPeriod(dueAt string, start, end time.Time) bool {
	if strings.TrimSpace(dueAt) == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, dueAt)
	if err != nil {
		if d, dErr := time.Parse("2006-01-02", dueAt); dErr == nil {
			t = d
		} else {
			return true
		}
	}
	return !t.Before(start) && t.Before(end)
}

func latestParentReport(root, courseNickname string) (workflow.ParentReportPacket, bool) {
	dir := filepath.Join(root, "courses", courseNickname, "parent-updates")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return workflow.ParentReportPacket{}, false
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	for _, name := range dirs {
		raw, readErr := os.ReadFile(filepath.Join(dir, name, "report.json"))
		if readErr != nil {
			continue
		}
		var packet workflow.ParentReportPacket
		if json.Unmarshal(raw, &packet) == nil && len(packet.Students) > 0 {
			return packet, true
		}
	}
	return workflow.ParentReportPacket{}, false
}
