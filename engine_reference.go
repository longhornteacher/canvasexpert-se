package canvasexpertse

import (
	"fmt"
	"path"
	"strings"
)

// formatSection is one focused topic, assembled from formats.md.
type formatSection struct {
	name string
	// use says what the topic covers, for the MCP tool description.
	use string
	// kinds are rows of the "Versioned task documents" table to include.
	kinds    []string
	headings []string
	// request marks tool or command inputs, which skip the document-header rules.
	request bool
}

var formatSections = []formatSection{
	{name: "assignment", use: "assignments and rubrics", kinds: []string{"assignment"}, headings: []string{"### Assignment passage read-aloud", "### Paper assignments, assignment groups and cross-course copies", "### Existing rubrics and personal library", "### Differentiated hub (assignments)", "## Individual assignment audiences from clubs", "## Assignment and New Quiz edits"}},
	{name: "page", use: "Pages", kinds: []string{"page"}, headings: []string{"### Standalone Pages and rich bodies", "### Course Page audiences from clubs"}},
	{name: "module", use: "modules", kinds: []string{"module"}, headings: []string{"### Ordered module assembly"}},
	{name: "quiz", use: "New Quizzes and accommodations", headings: []string{"## Quiz file (QuizForge)", "### Existing New Quiz content (`new-quiz-edit`)", "## Explicit New Quiz accommodations", "## Assignment and New Quiz edits"}},
	{name: "discussion", use: "discussions and announcements", kinds: []string{"discussion", "discussion-packet", "discussion-reply"}, headings: []string{"### Ungraded discussions and announcements (05a)"}},
	{name: "files", use: "course-file receipts and links", headings: []string{"### Course-file receipts and native links"}},
	{name: "groups", use: "group sets, group scoring and club units", kinds: []string{"group-set", "group-memberships", "group-packet", "group-results"}, headings: []string{"## New Quiz audiences from clubs", "## A whole club unit in one shared module"}},
	{name: "tags", use: "differentiation tags and assign_to", headings: []string{"## Assign To by differentiation tag (`assign-to`)", "## Differentiation tag management (`tags`)"}},
	{name: "results", use: "scoring results", kinds: []string{"packet", "student-work", "results"}, headings: []string{"### Scoring without a Canvas rubric", "### Student operations", "### Read-aloud recording check (`check-reading`)", "## Exact feedback sample (offline)"}},
	{name: "direct", use: "set_submission, set_quiz_result and clear_work", headings: []string{"## Direct-write inputs (`set-submission`, `set-quiz-result`)"}, request: true},
	{name: "dates", use: "set_dates", headings: []string{"## Personal dates (`set-dates --input PATH|- [--preview]`)"}, request: true},
	{name: "gradebook", use: "school_calendar and gradebook_facts", headings: []string{"## School calendar and gradebook facts (`school-calendar`, `gradebook-facts`)"}, request: true},
	{name: "family", use: "Family Contact runs", headings: []string{"## Family Contact runs"}, request: true},
	{name: "parent", use: "parent reports, drafts and printed grade sheets", headings: []string{"## Parent update reports and drafts", "## Printed grade sheets"}, request: true},
	{name: "setup", use: "course, grading, student-note and calendar settings", headings: []string{"## Settings"}},
	{name: "inbox", use: "Canvas Inbox", headings: []string{"## Canvas Inbox"}},
}

// IsEngineReferenceTopic lists the offline CLI and MCP reference topics.
func IsEngineReferenceTopic(topic string) bool {
	switch topic {
	case "formats", "fields", "examples":
		return true
	}
	if name, ok := strings.CutPrefix(topic, "formats-"); ok {
		_, ok = findFormatSection(name)
		return ok
	}
	_, err := EngineExample(topic)
	return err == nil
}

func findFormatSection(name string) (formatSection, bool) {
	for _, s := range formatSections {
		if s.name == name {
			return s, true
		}
	}
	return formatSection{}, false
}

// EngineReferenceTopics names every reference topic, for help and errors.
func EngineReferenceTopics() string {
	names := []string{"formats"}
	for _, s := range formatSections {
		names = append(names, "formats-"+s.name)
	}
	return strings.Join(append(names, "fields", "examples", "examples/NAME"), ", ")
}

// EngineFormatTopicUses pairs each focused topic with what it covers.
func EngineFormatTopicUses() string {
	var uses []string
	for _, s := range formatSections {
		uses = append(uses, "formats-"+s.name+" ("+s.use+")")
	}
	return strings.Join(uses, ", ")
}

// EngineExample returns one synthetic example for a topic of the form
// examples/NAME, where NAME is a file in engine-docs/examples with or without
// its extension, so an agent can read the one example it needs instead of all
// of them.
func EngineExample(topic string) (string, error) {
	name, ok := strings.CutPrefix(topic, "examples/")
	if !ok || name == "" || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("not an example topic: %q", topic)
	}
	entries, err := EngineDocs.ReadDir("engine-docs/examples")
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.Name() == name || strings.TrimSuffix(e.Name(), path.Ext(e.Name())) == name {
			b, err := EngineDocs.ReadFile("engine-docs/examples/" + e.Name())
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("# %s\n\n%s\n", e.Name(), b), nil
		}
	}
	return "", fmt.Errorf("no example named %q", name)
}

// EngineFormatSection returns focused contracts from the same embedded format
// source as the full reference, so field changes do not require a second copy.
func EngineFormatSection(section string) (string, error) {
	spec, ok := findFormatSection(section)
	if !ok {
		return "", fmt.Errorf("unknown format section %q", section)
	}
	b, err := EngineDocs.ReadFile("engine-docs/formats.md")
	if err != nil {
		return "", err
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	var out strings.Builder
	fmt.Fprintf(&out, "# %s format\n\n", section)
	if paragraphs := strings.SplitN(text, "\n\n", 3); len(paragraphs) > 1 && !spec.request {
		out.WriteString(paragraphs[1] + "\n\n")
	}
	if len(spec.kinds) > 0 {
		out.WriteString("| Kind | Contract |\n|---|---|\n")
		for _, kind := range spec.kinds {
			start := strings.Index(text, "\n| `"+kind+"` ")
			if start < 0 {
				return "", fmt.Errorf("format reference is missing kind %q", kind)
			}
			row, _, _ := strings.Cut(text[start+1:], "\n")
			out.WriteString(row + "\n")
		}
		out.WriteString("\n")
	}
	for _, heading := range spec.headings {
		start := strings.Index(text, "\n"+heading+"\n")
		if start < 0 {
			return "", fmt.Errorf("format reference is missing %q", heading)
		}
		start++
		depth := strings.Index(heading, " ")
		end := len(text)
		// Locate the next heading at the same or a higher level.
		cursor := start + len(heading) + 1
		for _, line := range strings.SplitAfter(text[cursor:], "\n") {
			trimmed := strings.TrimSuffix(line, "\n")
			if strings.HasPrefix(trimmed, "#") {
				n := strings.Index(trimmed, " ")
				if n > 0 && n <= depth && strings.Trim(trimmed[:n], "#") == "" {
					end = cursor
					break
				}
			}
			cursor += len(line)
		}
		out.WriteString(strings.TrimSpace(text[start:end]) + "\n\n")
	}
	if section == "assignment" {
		start := strings.Index(text, "\nA rubric has a title,")
		end := -1
		if start >= 0 {
			if next := strings.Index(text[start:], "\n#"); next >= 0 {
				end = start + next
			}
		}
		if start >= 0 && end > start {
			out.WriteString(strings.TrimSpace(text[start:end]) + "\n\n")
		}
	}
	return out.String(), nil
}
