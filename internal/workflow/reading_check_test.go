package workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

const readingTestPassage = `# The Lantern

The lantern flickered on the porch as the storm rolled over the hills.
Mara counted the seconds between the flash and the thunder, just as her grandfather had taught her.

By 1865 the old farmhouse had stood for forty years, and it had seen many storms like this one.
She pulled her blanket tighter and decided the storm would pass before morning came.`

func readingPassageWords(t *testing.T) []readingWord {
	t.Helper()
	return readingWords(stripMarkdown(readingTestPassage), -1, -1)
}

func spoken(text string) []readingWord { return readingWords(text, -1, -1) }

func TestCompareReadingCoverageSkipsAndFlags(t *testing.T) {
	p := readingPassageWords(t)
	full := "The lantern flickered on the porch as the storm rolled over the hills. Mara counted the seconds between the flash and the thunder, just as her grandfather had taught her. By eighteen sixty-five the old farmhouse had stood for forty years, and it had seen many storms like this one. She pulled her blanket tighter and decided the storm would pass before morning came."
	c := compareReading(p, spoken(full), false)
	if c.Coverage != 100 || len(c.Skipped) != 0 || len(c.Flags) != 0 || c.WordDifferences != 0 || c.ReadingSeconds != nil {
		t.Fatalf("full read with spelled-out year: %+v", c)
	}

	// The second sentence (17 words) is skipped.
	skip := strings.Replace(full, "Mara counted the seconds between the flash and the thunder, just as her grandfather had taught her. ", "", 1)
	c = compareReading(p, spoken(skip), false)
	if len(c.Skipped) != 1 || c.Skipped[0].Words != 17 || !strings.HasPrefix(c.Skipped[0].Starts, "Mara counted") || !strings.HasSuffix(c.Skipped[0].Ends, "taught her") || len(c.Flags) != 0 {
		t.Fatalf("skipped sentence: %+v", c)
	}

	// Stops after the first two sentences.
	c = compareReading(p, spoken(strings.SplitAfter(full, "taught her.")[0]), false)
	if !hasFlag(c, "stopped_early") || hasFlag(c, "wrong_passage") {
		t.Fatalf("early stop: %+v", c)
	}

	c = compareReading(p, spoken("Once upon a time a fox and a crow argued about a piece of cheese in the forest near a river."), false)
	if !hasFlag(c, "wrong_passage") || len(c.Extra) != 1 || c.Extra[0].Kind != "unrelated" {
		t.Fatalf("wrong passage: %+v", c)
	}

	reread := strings.Replace(full, "taught her.", "taught her. Mara counted the seconds between the flash and the thunder.", 1)
	c = compareReading(p, spoken(reread), false)
	if c.Coverage != 100 || len(c.Extra) != 1 || c.Extra[0].Kind != "reread" {
		t.Fatalf("reread line: %+v", c)
	}

	// A single misread word is a difference to listen for, not a skip.
	c = compareReading(p, spoken(strings.Replace(full, "flickered", "flicked", 1)), false)
	if c.WordDifferences != 1 || len(c.Skipped) != 0 || c.Coverage >= 100 {
		t.Fatalf("misread word: %+v", c)
	}

	if c = compareReading(p, nil, false); len(c.Flags) != 1 || c.Flags[0] != "no_speech" {
		t.Fatalf("empty transcript: %+v", c)
	}
}

func hasFlag(c ReadingCheck, flag string) bool {
	for _, f := range c.Flags {
		if f == flag {
			return true
		}
	}
	return false
}

func TestNormalizeReadingNumbers(t *testing.T) {
	for raw, want := range map[string]string{"1865": "eighteen sixty five", "2,000": "two thousand", "200,000": "two hundred thousand", "150": "one hundred fifty", "2011": "twenty eleven", "don't": "dont", "great-grandmother": "great grandmother"} {
		if got := strings.Join(normalizeReadingToken(raw), " "); got != want {
			t.Errorf("%s: got %q want %q", raw, got, want)
		}
	}
}

// End to end: a VTT transcript places the skip at its recording time, a text
// transcript has no timing fields, and an attempt without one is listed.
func TestCheckReadingPacket(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "courses", "ela7", "work", "run1")
	writeDoc := func(rel string, v any) {
		t.Helper()
		if err := workspace.WriteDocument(filepath.Join(dir, rel), v, ""); err != nil {
			t.Fatal(err)
		}
	}
	refs := []string{"s-a", "s-b", "s-c"}
	var students []string
	for _, ref := range refs {
		writeDoc(ref+".md", domain.StudentWorkDocument{Schema: 1, Kind: "student-work", StudentRef: ref, Alias: "Alias " + ref, AssignmentID: 10, Current: domain.AttemptWork{Ref: domain.AttemptRef{Attempt: 1, SubmittedAt: "2026-12-10T15:00:00Z"}}})
		students = append(students, "courses/ela7/work/run1/"+ref+".md")
	}
	snapshot, err := Snapshot(noRubricAssignment(), "https://canvas.example.edu")
	if err != nil {
		t.Fatal(err)
	}
	writeDoc("packet.md", domain.PacketDocument{Schema: 1, Kind: "packet", Course: "ELA7", Assignment: snapshot, Students: students})
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("courses/ela7/passage.md", readingTestPassage)
	write("courses/ela7/work/run1/attachments/s-a/attempt-1/transcript.vtt", `WEBVTT

NOTE source: listened directly (test model)

00:00:00.000 --> 00:00:05.000
The lantern flickered on the porch as the storm rolled over the hills.

00:00:20.000 --> 00:00:30.000
By 1865 the old farmhouse had stood for forty years, and it had seen many storms like this one.

00:00:30.000 --> 00:00:40.000
She pulled her blanket tighter and decided the storm would pass before morning came.
`)
	write("courses/ela7/work/run1/attachments/s-b/attempt-1/transcript.txt", "source: whisper.cpp small\nThe lantern flickered on the porch as the storm rolled over the hills.")

	report, err := CheckReading(root, "courses/ela7/work/run1/packet.md", "courses/ela7/passage.md")
	if err != nil || len(report.Checked) != 2 || len(report.NotChecked) != 1 || report.NotChecked[0].StudentRef != "s-c" {
		t.Fatalf("report: %+v %v", report, err)
	}
	var a, b ReadingCheck
	for _, x := range []struct {
		ref string
		to  *ReadingCheck
	}{{"s-a", &a}, {"s-b", &b}} {
		data, err := os.ReadFile(filepath.Join(dir, "attachments", x.ref, "attempt-1", "reading-check.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if err = yaml.Unmarshal(data, x.to); err != nil {
			t.Fatal(err)
		}
	}
	if a.TranscriptSource != "listened directly (test model)" || len(a.Skipped) != 1 || a.Skipped[0].At != "0:05" || a.ReadingSeconds == nil || a.WordsPerMinute == nil {
		t.Fatalf("vtt check: %+v", a)
	}
	if b.TranscriptSource != "whisper.cpp small" || b.ReadingSeconds != nil || b.Skipped[0].At != "" || !hasFlag(b, "stopped_early") {
		t.Fatalf("text check: %+v", b)
	}
}
