package workflow

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

// Starting thresholds from docs/reading-check-spec.md; adjust after the
// first real class set.
const (
	readingRunWords      = 6
	readingWrongCoverage = 25.0
	readingStopFraction  = 0.10
)

// ReadingCheck is one attempt's comparison of a verbatim transcript with the
// assigned passage. It measures coverage, not word accuracy.
type ReadingCheck struct {
	Schema           int            `yaml:"schema"`
	Kind             string         `yaml:"kind"`
	StudentRef       string         `yaml:"student_ref"`
	Alias            string         `yaml:"alias,omitempty"`
	Attempt          int            `yaml:"attempt"`
	Transcript       string         `yaml:"transcript"`
	TranscriptSource string         `yaml:"transcript_source"`
	PassageWords     int            `yaml:"passage_words"`
	MatchedWords     int            `yaml:"matched_words"`
	Coverage         float64        `yaml:"coverage"`
	Skipped          []ReadingSkip  `yaml:"skipped,omitempty"`
	Extra            []ReadingExtra `yaml:"extra,omitempty"`
	WordDifferences  int            `yaml:"word_differences"`
	ReadingSeconds   *float64       `yaml:"reading_seconds,omitempty"`
	WordsPerMinute   *float64       `yaml:"words_per_minute,omitempty"`
	Flags            []string       `yaml:"flags,omitempty"`
}

// ReadingSkip is a run of passage words with no match in the transcript.
type ReadingSkip struct {
	FirstWord int    `yaml:"first_word"` // 1-based passage word positions
	LastWord  int    `yaml:"last_word"`
	Words     int    `yaml:"words"`
	Starts    string `yaml:"starts"`
	Ends      string `yaml:"ends"`
	At        string `yaml:"at,omitempty"` // recording time where the stretch was expected
}

// ReadingExtra is a run of transcript words with no place in the passage.
type ReadingExtra struct {
	Words int    `yaml:"words"`
	Text  string `yaml:"text"`
	At    string `yaml:"at,omitempty"`
	Kind  string `yaml:"kind"` // reread or unrelated
}

// ReadingCheckReport summarizes a check-reading run.
type ReadingCheckReport struct {
	Checked    []ReadingCheckRow
	NotChecked []ReadingCheckRow
}

// ReadingCheckRow is one student's summary line.
type ReadingCheckRow struct {
	StudentRef string
	Alias      string
	Path       string // reading-check.yaml, when checked
	Summary    string
}

type readingWord struct {
	norm string
	raw  string
	at   float64 // seconds; -1 without timing
}

// CheckReading compares each attempt's transcript in a pull-work packet with
// the passage. It reads only local files and writes reading-check.yaml beside
// each transcript.
func CheckReading(root, packetRel, passageRel string) (ReadingCheckReport, error) {
	var report ReadingCheckReport
	packetPath, err := workspace.ConstrainPath(root, filepath.FromSlash(strings.TrimSpace(packetRel)))
	if err != nil {
		return report, err
	}
	var packet domain.PacketDocument
	if _, err = workspace.ReadDocument(packetPath, &packet); err != nil {
		return report, fmt.Errorf("check-reading needs a packet from pull-work: %w", err)
	}
	passagePath, err := workspace.ConstrainPath(root, filepath.FromSlash(strings.TrimSpace(passageRel)))
	if err != nil {
		return report, err
	}
	if ext := strings.ToLower(filepath.Ext(passagePath)); ext != ".txt" && ext != ".md" {
		return report, errors.New("the passage must be a .txt or .md file")
	}
	raw, err := os.ReadFile(passagePath)
	if err != nil {
		return report, fmt.Errorf("passage %s cannot be read: %w", passageRel, err)
	}
	passage := readingWords(stripMarkdown(string(raw)), -1, -1)
	if len(passage) == 0 {
		return report, errors.New("the passage file has no words")
	}
	dir := filepath.Dir(packetPath)
	for _, rel := range packet.Students {
		studentPath, err := workspace.ConstrainPath(root, filepath.FromSlash(strings.TrimSpace(rel)))
		if err != nil {
			return report, err
		}
		var work domain.StudentWorkDocument
		if _, err = workspace.ReadDocument(studentPath, &work); err != nil {
			return report, fmt.Errorf("%s: %w", rel, err)
		}
		row := ReadingCheckRow{StudentRef: work.StudentRef, Alias: work.Alias}
		attempt := work.Current.Ref.Attempt
		attemptDir := filepath.Join(dir, "attachments", work.StudentRef, fmt.Sprintf("attempt-%d", attempt))
		transcript := ""
		for _, name := range []string{"transcript.vtt", "transcript.txt"} {
			if st, e := os.Stat(filepath.Join(attemptDir, name)); e == nil && !st.IsDir() {
				transcript = filepath.Join(attemptDir, name)
				break
			}
		}
		if attempt == 0 {
			row.Summary = "not checked: no submitted attempt"
			report.NotChecked = append(report.NotChecked, row)
			continue
		}
		if transcript == "" {
			row.Summary = fmt.Sprintf("not checked: no transcript.vtt or transcript.txt in %s", relSlash(root, attemptDir))
			report.NotChecked = append(report.NotChecked, row)
			continue
		}
		words, source, timed, err := readTranscript(transcript)
		if err != nil {
			row.Summary = "not checked: " + err.Error()
			report.NotChecked = append(report.NotChecked, row)
			continue
		}
		check := compareReading(passage, words, timed)
		check.Schema, check.Kind = 1, "reading-check"
		check.StudentRef, check.Alias, check.Attempt = work.StudentRef, work.Alias, attempt
		check.Transcript, check.TranscriptSource = relSlash(root, transcript), source
		out, err := yaml.Marshal(check)
		if err != nil {
			return report, err
		}
		outPath := filepath.Join(attemptDir, "reading-check.yaml")
		if err = workspace.WriteFile(outPath, out, 0644); err != nil {
			return report, err
		}
		row.Path = relSlash(root, outPath)
		row.Summary = readingSummary(check)
		report.Checked = append(report.Checked, row)
	}
	return report, nil
}

func readingSummary(c ReadingCheck) string {
	s := fmt.Sprintf("coverage %.1f%% (%d of %d words), %d skipped, %d extra, %d word differences", c.Coverage, c.MatchedWords, c.PassageWords, len(c.Skipped), len(c.Extra), c.WordDifferences)
	if c.WordsPerMinute != nil {
		s += fmt.Sprintf(", %.0f wpm", *c.WordsPerMinute)
	}
	if len(c.Flags) > 0 {
		s += ", flags: " + strings.Join(c.Flags, ", ")
	}
	return s + "; source: " + c.TranscriptSource
}

var (
	mdLink      = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	mdHTMLTag   = regexp.MustCompile(`<[^>]+>`)
	mdListMark  = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+`)
	vttTiming   = regexp.MustCompile(`^\s*((?:\d+:)?\d{1,2}:\d{2}[.,]\d{1,3})\s+-->\s+((?:\d+:)?\d{1,2}:\d{2}[.,]\d{1,3})`)
	wordSplit   = regexp.MustCompile(`[\s\x{2014}\x{2013}/]+|--+`)
	nonWordChar = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

// stripMarkdown drops headings and markup so only the passage's words count.
func stripMarkdown(s string) string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") || t == "---" || t == "***" {
			continue
		}
		t = strings.TrimLeft(t, "> ")
		t = mdListMark.ReplaceAllString(t, "")
		t = mdLink.ReplaceAllString(t, "$1")
		t = mdHTMLTag.ReplaceAllString(t, " ")
		t = strings.NewReplacer("**", "", "__", "", "`", "", "*", "", "&nbsp;", " ").Replace(t)
		out = append(out, t)
	}
	return strings.Join(out, "\n")
}

// readingWords splits text into normalized words. Timed text spreads its
// words evenly across the cue.
func readingWords(text string, start, end float64) []readingWord {
	var out []readingWord
	for _, raw := range wordSplit.Split(text, -1) {
		for _, n := range normalizeReadingToken(raw) {
			out = append(out, readingWord{norm: n, raw: strings.Trim(raw, `"'.,;:!?()[]“”‘’`), at: -1})
		}
	}
	if start >= 0 && len(out) > 0 {
		step := 0.0
		if end > start {
			step = (end - start) / float64(len(out))
		}
		for i := range out {
			out[i].at = start + step*float64(i)
		}
	}
	return out
}

// normalizeReadingToken lowercases, folds apostrophes and hyphens, and spells
// whole numbers so "1865" equals "eighteen sixty-five".
func normalizeReadingToken(raw string) []string {
	t := strings.ToLower(raw)
	t = strings.NewReplacer("’", "", "'", "", "‘", "", "ʼ", "").Replace(t)
	if digits := strings.ReplaceAll(strings.Trim(t, `"“”.,;:!?()[]`), ",", ""); digits != "" {
		if n, err := strconv.Atoi(digits); err == nil && n >= 0 {
			return strings.Fields(spellNumber(n))
		}
	}
	var out []string
	for _, part := range strings.Split(t, "-") {
		if w := nonWordChar.ReplaceAllString(part, ""); w != "" {
			out = append(out, w)
		}
	}
	return out
}

var (
	ones = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen"}
	tens = []string{"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"}
)

// spellNumber writes n as it is usually read aloud: years from 1100 to 1999
// and 2010 to 2099 in pairs ("nineteen fifty-eight"), others as cardinals.
func spellNumber(n int) string {
	if (n >= 1100 && n <= 1999 && n%100 != 0) || (n >= 2010 && n <= 2099) {
		return under100(n/100) + " " + under100(n%100)
	}
	return cardinal(n)
}

func under100(n int) string {
	if n < 20 {
		return ones[n]
	}
	if n%10 == 0 {
		return tens[n/10]
	}
	return tens[n/10] + " " + ones[n%10]
}

func cardinal(n int) string {
	switch {
	case n < 100:
		return under100(n)
	case n < 1000:
		s := ones[n/100] + " hundred"
		if n%100 != 0 {
			s += " " + under100(n%100)
		}
		return s
	}
	for _, scale := range []struct {
		size int
		name string
	}{{1000000000, "billion"}, {1000000, "million"}, {1000, "thousand"}} {
		if n >= scale.size {
			s := cardinal(n/scale.size) + " " + scale.name
			if n%scale.size != 0 {
				s += " " + cardinal(n%scale.size)
			}
			return s
		}
	}
	return strconv.Itoa(n)
}

// readTranscript reads a WebVTT or plain-text transcript and its source line.
func readTranscript(path string) ([]readingWord, string, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, "", false, err
	}
	defer f.Close()
	source := "not stated"
	vtt := strings.EqualFold(filepath.Ext(path), ".vtt")
	var words []readingWord
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	first, inNote := true, false
	start, end := -1.0, -1.0
	var cue []string
	flush := func() {
		if len(cue) > 0 {
			words = append(words, readingWords(mdHTMLTag.ReplaceAllString(strings.Join(cue, " "), " "), start, end)...)
		}
		cue = nil
	}
	for sc.Scan() {
		line := strings.TrimPrefix(sc.Text(), "\ufeff")
		trimmed := strings.TrimSpace(line)
		if !vtt {
			if first && strings.HasPrefix(strings.ToLower(trimmed), "source:") {
				source = strings.TrimSpace(trimmed[len("source:"):])
			} else {
				words = append(words, readingWords(trimmed, -1, -1)...)
			}
			first = first && trimmed == ""
			continue
		}
		switch {
		case first && strings.HasPrefix(trimmed, "WEBVTT"):
		case strings.HasPrefix(trimmed, "NOTE"):
			flush()
			inNote = true
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "NOTE"))
			if strings.HasPrefix(strings.ToLower(rest), "source:") {
				source = strings.TrimSpace(rest[len("source:"):])
			}
		case trimmed == "":
			flush()
			inNote = false
		case inNote:
			if strings.HasPrefix(strings.ToLower(trimmed), "source:") {
				source = strings.TrimSpace(trimmed[len("source:"):])
			}
		default:
			if m := vttTiming.FindStringSubmatch(trimmed); m != nil {
				flush()
				start, end = vttSeconds(m[1]), vttSeconds(m[2])
			} else if start >= 0 {
				cue = append(cue, trimmed)
			}
		}
		if trimmed != "" {
			first = false
		}
	}
	flush()
	if err = sc.Err(); err != nil {
		return nil, "", false, err
	}
	return words, source, vtt, nil
}

func vttSeconds(s string) float64 {
	parts := strings.Split(strings.ReplaceAll(s, ",", "."), ":")
	total := 0.0
	for _, p := range parts {
		v, _ := strconv.ParseFloat(p, 64)
		total = total*60 + v
	}
	return total
}

func clock(sec float64) string {
	s := int(math.Round(sec))
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// compareReading aligns the transcript to the passage in order (longest
// common subsequence of words) and reports coverage, runs and timing.
func compareReading(passage, said []readingWord, timed bool) ReadingCheck {
	c := ReadingCheck{PassageWords: len(passage)}
	if len(said) == 0 {
		c.Flags = []string{"no_speech"}
		return c
	}
	n, m := len(passage), len(said)
	// LCS table, kept in int32 rows: a few thousand words each way fits easily.
	dp := make([][]int32, n+1)
	for i := range dp {
		dp[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if passage[i].norm == said[j].norm {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	pMatch := make([]int, n) // passage index -> transcript index, or -1
	sMatch := make([]int, m)
	for i := range pMatch {
		pMatch[i] = -1
	}
	for j := range sMatch {
		sMatch[j] = -1
	}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case passage[i].norm == said[j].norm:
			pMatch[i], sMatch[j] = j, i
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			i++
		default:
			j++
		}
	}
	// A lone common word ("the", "and") matched inside unrelated or skipped
	// speech is chance, not reading: keep only matches in runs of two or more
	// consecutive words on both sides.
	for i := 0; i < n; i++ {
		j := pMatch[i]
		if j < 0 {
			continue
		}
		before := i > 0 && j > 0 && pMatch[i-1] == j-1
		after := i+1 < n && pMatch[i+1] == j+1
		if !before && !after {
			pMatch[i], sMatch[j] = -1, -1
		}
	}
	matched := 0
	for _, j := range pMatch {
		if j >= 0 {
			matched++
		}
	}
	c.MatchedWords = matched
	c.Coverage = math.Round(float64(matched)*1000/float64(n)) / 10
	timeBefore := func(i int) (float64, bool) { // last matched transcript time at or before passage i
		for k := i; k >= 0; k-- {
			if pMatch[k] >= 0 && said[pMatch[k]].at >= 0 {
				return said[pMatch[k]].at, true
			}
		}
		if timed && said[0].at >= 0 {
			return said[0].at, true
		}
		return 0, false
	}
	for _, run := range unmatchedRuns(pMatch) {
		if run[1]-run[0]+1 < readingRunWords {
			c.WordDifferences++
			continue
		}
		skip := ReadingSkip{FirstWord: run[0] + 1, LastWord: run[1] + 1, Words: run[1] - run[0] + 1, Starts: rawSpan(passage, run[0], min(run[1], run[0]+4)), Ends: rawSpan(passage, max(run[0], run[1]-4), run[1])}
		if at, ok := timeBefore(run[0] - 1); ok && timed {
			skip.At = clock(at)
		}
		c.Skipped = append(c.Skipped, skip)
	}
	grams := passageTrigrams(passage)
	for _, run := range unmatchedRuns(sMatch) {
		if run[1]-run[0]+1 < readingRunWords {
			// A misread word leaves a short run on both sides; count that place
			// once, from the passage side. Count only pure insertions here.
			if run[0] == 0 || run[1] == m-1 || sMatch[run[1]+1]-sMatch[run[0]-1] == 1 {
				c.WordDifferences++
			}
			continue
		}
		extra :=ReadingExtra{Words: run[1] - run[0] + 1, Text: rawSpan(said, run[0], run[1]), Kind: "unrelated"}
		if timed && said[run[0]].at >= 0 {
			extra.At = clock(said[run[0]].at)
		}
		if rereadShare(said[run[0]:run[1]+1], grams) >= 0.5 {
			extra.Kind = "reread"
		}
		c.Extra = append(c.Extra, extra)
	}
	if timed {
		first, last := -1, -1
		for _, j := range pMatch {
			if j >= 0 && said[j].at >= 0 {
				if first < 0 {
					first = j
				}
				last = j
			}
		}
		if first >= 0 && last > first {
			secs := math.Round((said[last].at-said[first].at)*10) / 10
			if secs > 0 {
				wpm := math.Round(float64(matched)/(secs/60)*10) / 10
				c.ReadingSeconds, c.WordsPerMinute = &secs, &wpm
			}
		}
	}
	tail := int(math.Ceil(float64(n) * (1 - readingStopFraction)))
	stopped := tail < n
	for i := tail; i < n; i++ {
		if pMatch[i] >= 0 {
			stopped = false
			break
		}
	}
	if stopped {
		c.Flags = append(c.Flags, "stopped_early")
	}
	if c.Coverage < readingWrongCoverage {
		c.Flags = append(c.Flags, "wrong_passage")
	}
	return c
}

// unmatchedRuns returns [first, last] index pairs of consecutive -1 entries.
func unmatchedRuns(match []int) [][2]int {
	var runs [][2]int
	for i := 0; i < len(match); {
		if match[i] >= 0 {
			i++
			continue
		}
		j := i
		for j+1 < len(match) && match[j+1] < 0 {
			j++
		}
		runs = append(runs, [2]int{i, j})
		i = j + 1
	}
	return runs
}

func rawSpan(words []readingWord, from, to int) string {
	parts := make([]string, 0, to-from+1)
	for i := from; i <= to; i++ {
		if len(parts) == 0 || words[i].raw != words[i-1].raw || i == from {
			parts = append(parts, words[i].raw)
		}
	}
	return strings.Join(parts, " ")
}

func passageTrigrams(p []readingWord) map[string]bool {
	g := map[string]bool{}
	for i := 0; i+2 < len(p); i++ {
		g[p[i].norm+" "+p[i+1].norm+" "+p[i+2].norm] = true
	}
	return g
}

// rereadShare is the share of a run's word triples found in the passage.
func rereadShare(run []readingWord, grams map[string]bool) float64 {
	if len(run) < 3 {
		return 0
	}
	hit := 0
	for i := 0; i+2 < len(run); i++ {
		if grams[run[i].norm+" "+run[i+1].norm+" "+run[i+2].norm] {
			hit++
		}
	}
	return float64(hit) / float64(len(run)-2)
}
