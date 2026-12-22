package canvasexpertse

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestEngineFormatSections(t *testing.T) {
	for _, section := range []string{"assignment", "page", "module", "quiz", "inbox", "results"} {
		t.Run(section, func(t *testing.T) {
			text, err := EngineFormatSection(section)
			if err != nil || len(text) < 500 || section != "results" && strings.Contains(text, "### Student operations") {
				t.Fatalf("section %s: size=%d err=%v", section, len(text), err)
			}
			if !IsEngineReferenceTopic("formats-" + section) {
				t.Fatal("focused topic is unavailable")
			}
			if section == "assignment" && !strings.Contains(text, "copy-assignment") {
				t.Fatal("assignment copy contract is missing")
			}
			if section == "results" && (!strings.Contains(text, "### Student operations") || !strings.Contains(text, "### Scoring without a Canvas rubric") || !strings.Contains(text, "| `results` |") || strings.Contains(text, "## Quiz file (QuizForge)")) {
				t.Fatal("results contract is incomplete or carries other kinds")
			}
			if section == "page" && strings.Contains(text, "copies an ordinary assignment") {
				t.Fatal("assignment copy contract leaked into page reference")
			}
		})
	}
	if _, err := EngineFormatSection("missing"); err == nil {
		t.Fatal("unknown section accepted")
	}
}

func TestEngineExampleByName(t *testing.T) {
	for _, topic := range []string{"examples/synthetic-results-two", "examples/synthetic-results-two.md"} {
		text, err := EngineExample(topic)
		if err != nil || !strings.HasPrefix(text, "# synthetic-results-two.md") || strings.Contains(text, "synthetic-page-create") {
			t.Fatalf("%s: %v", topic, err)
		}
		if !IsEngineReferenceTopic(topic) {
			t.Fatalf("%s is not a reference topic", topic)
		}
	}
	for _, topic := range []string{"examples/", "examples/missing", "examples/../formats.md", "examples-synthetic-results-two"} {
		if IsEngineReferenceTopic(topic) {
			t.Fatalf("%s accepted", topic)
		}
	}
}

// Each tool's own contract must be in the topic its description names.
func TestFocusedTopicsCarryTheirContracts(t *testing.T) {
	for section, wants := range map[string][]string{
		"direct":     {"`set_submission` (one", "`set_quiz_result` (one", "`clear_work` reports", "expected_version"},
		"dates":      {"own_override", "remove:true"},
		"gradebook":  {"shift_days", "`turn_in`", "coverage.gaps"},
		"family":     {"contact.json"},
		"parent":     {"drafts.json", "predicate_mode", "print_student_reports"},
		"tags":       {"set-tags FILE", "assign-to"},
		"discussion": {"| `discussion` |", "| `discussion-reply` |"},
		"groups":     {"| `group-set` |", "| `group-results` |"},
		"files":      {"receipt"},
		"setup":      {"context/courses.md", "minimum_grade"},
	} {
		text, err := EngineFormatSection(section)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("formats-%s is missing %q", section, want)
			}
		}
	}
	for _, section := range []string{"direct", "dates", "gradebook"} {
		if text, _ := EngineFormatSection(section); len(text) > 8000 {
			t.Errorf("formats-%s is %d bytes; keep a one-operation topic small", section, len(text))
		}
	}
}

// Tool descriptions, Engine messages and seed playbooks name a focused topic
// that exists, never the whole guide for one operation.
func TestReferencePointersNameFocusedTopics(t *testing.T) {
	topic := regexp.MustCompile("formats-[a-z]+")
	whole := regexp.MustCompile("(engine_reference`? (topic )?`?formats|help formats)([^-a-z]|$)")
	for _, root := range []string{"workspace-template", "internal", "cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") || path == filepath.Join("internal", "localui", "capabilities.go") || !strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, ".md") {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if m := whole.Find(b); m != nil {
				t.Errorf("%s sends agents to the whole guide: %q", path, m)
			}
			for _, name := range topic.FindAllString(string(b), -1) {
				if !IsEngineReferenceTopic(name) {
					t.Errorf("%s names unknown topic %s", path, name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
