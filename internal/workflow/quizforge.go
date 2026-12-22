package workflow

// QuizForge v3.0-json -> Canvas New Quizzes items. The item shapes, scoring
// algorithms and gotchas below were verified live in the original CanvasExpert
// (api/transform.py there). The public API cannot create stimuli; push-quiz
// creates them through the quiz editor's session (canvas.NewQuizBuild) and
// copies their HTML into the linked items only as a fallback.

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"canvasexpertse/internal/canvas"
)

var qfEnvelope = regexp.MustCompile(`(?s)<QUIZFORGE_JSON>(.*?)</QUIZFORGE_JSON>`)

type QuizForge struct {
	Version          string          `json:"version"`
	QuizForgeVersion string          `json:"quizforge_version"`
	Notes            json.RawMessage `json:"notes"`
	Title            string          `json:"title"`
	Instructions     string          `json:"instructions"`
	QuizEngine       string          `json:"quiz_engine"`
	// Differentiation "hub" (New Quizzes) delivers each tier's supports as a
	// restricted Canvas Page linked from instructions via {{tier:LABEL}}.
	Differentiation string                     `json:"differentiation"`
	Tiers           []qfTier                   `json:"tiers"`
	Metadata        map[string]json.RawMessage `json:"metadata"`
	Items           []qfItem                   `json:"items"`
	Rationales      []qfRationale              `json:"rationales"`
	Warnings        []string                   `json:"-"`
}

type qfItem struct {
	ID            string                     `json:"id"`
	Type          string                     `json:"type"`
	Prompt        string                     `json:"prompt"`
	Points        *float64                   `json:"points"`
	StimulusID    string                     `json:"stimulus_id"`
	Title         string                     `json:"title"`  // STIMULUS: student-facing heading
	Layout        string                     `json:"layout"` // STIMULUS: "beside" (default) or "below"
	Choices       []qfChoice                 `json:"choices"`
	Answer        json.RawMessage            `json:"answer"`
	Evaluation    qfEvaluation               `json:"evaluation"`
	Pairs         []qfPair                   `json:"pairs"`
	Distractors   []string                   `json:"distractors"`
	Items         json.RawMessage            `json:"items"` // ORDERING: [string]; CATEGORIZATION: [{label,category}]
	Header        string                     `json:"header"`
	Categories    []string                   `json:"categories"`
	Accept        json.RawMessage            `json:"accept"`
	AnswerMode    string                     `json:"answer_mode"`
	Options       []string                   `json:"options"`
	CaseSensitive bool                       `json:"case_sensitive"`
	FuzzyMatch    bool                       `json:"fuzzy_match"`
	Metadata      map[string]json.RawMessage `json:"metadata"`
	// ESSAY and FILEUPLOAD (student-visible settings only; rubric_hint and
	// length_guidance are teacher notes and are never sent).
	WordLimitMin    *int            `json:"word_limit_min"`
	WordLimitMax    *int            `json:"word_limit_max"`
	AcceptedFormats []string        `json:"accepted_formats"`
	MaxFiles        *int            `json:"max_files"`
	RubricHint      json.RawMessage `json:"rubric_hint"`
	LengthGuidance  json.RawMessage `json:"length_guidance"`
	Notes           json.RawMessage `json:"notes"`
	// HOTSPOT: a local image file (relative to the quiz file) and the correct
	// region the student must click, in proportions of the image size.
	Image  string    `json:"image"`
	Region *qfRegion `json:"region"`

	imagePath string // resolved by ReadQuizForge
	rationale *qfRationale
	unknown   []string
}

type qfChoice struct {
	ID       string          `json:"id"`
	Text     string          `json:"text"`
	Correct  bool            `json:"correct"`
	Metadata json.RawMessage `json:"metadata"`
	Notes    json.RawMessage `json:"notes"`
	unknown  []string
}

func unknownQuizKeys(raw []byte, known string) ([]string, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	allowed := set(known)
	var unknown []string
	for key := range fields {
		if !allowed[key] {
			unknown = append(unknown, key)
		}
	}
	sort.Strings(unknown)
	return unknown, nil
}

func (it *qfItem) UnmarshalJSON(raw []byte) error {
	type plain qfItem
	if err := json.Unmarshal(raw, (*plain)(it)); err != nil {
		return err
	}
	var err error
	it.unknown, err = unknownQuizKeys(raw, "id type title layout prompt points stimulus_id choices answer evaluation pairs distractors items header categories accept answer_mode options case_sensitive fuzzy_match metadata word_limit_min word_limit_max accepted_formats max_files rubric_hint length_guidance notes image region")
	return err
}

func (c *qfChoice) UnmarshalJSON(raw []byte) error {
	type plain qfChoice
	if err := json.Unmarshal(raw, (*plain)(c)); err != nil {
		return err
	}
	var err error
	c.unknown, err = unknownQuizKeys(raw, "id text correct metadata notes")
	return err
}

type qfRegion struct {
	Type        string `json:"type"` // oval, square or polygon
	Coordinates []struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	} `json:"coordinates"`
}

type qfPair struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}
type qfEvaluation struct {
	Mode  string      `json:"mode"`
	Value json.Number `json:"value"`
	Min   json.Number `json:"min"`
	Max   json.Number `json:"max"`
}
type qfRationale struct {
	ItemID    string `json:"item_id"`
	Rationale string `json:"rationale"`
	Choices   []struct {
		ID        string `json:"id"`
		Rationale string `json:"rationale"`
	} `json:"choices"`
}

var qfScoredTypes = map[string]bool{"MC": true, "MA": true, "TF": true, "MATCHING": true, "FITB": true, "ORDERING": true, "CATEGORIZATION": true, "NUMERICAL": true, "HOTSPOT": true}

// ReadQuizForge reads a QuizForge file (envelope or bare JSON) and validates it
// including Canvas settings. Unknown item/choice keys warn; misplaced inline
// rationales fail rather than silently losing student feedback.
func ReadQuizForge(path string) (QuizForge, error) {
	var q QuizForge
	b, e := os.ReadFile(path)
	if e != nil {
		return q, e
	}
	raw := string(b)
	if m := qfEnvelope.FindStringSubmatch(raw); m != nil {
		raw = m[1]
	}
	if e = json.Unmarshal([]byte(strings.TrimSpace(raw)), &q); e != nil {
		return q, fmt.Errorf("quiz file is not valid QuizForge JSON: %v", e)
	}
	if e = q.validate(); e != nil {
		return q, e
	}
	if e = q.resolveImages(filepath.Dir(path)); e != nil {
		return q, e
	}
	_, e = q.settings()
	return q, e
}

// resolveImages checks each hot-spot image before anything is written to
// Canvas: it must exist, be a PNG, JPEG, GIF or WebP by content, and fit the limit.
func (q *QuizForge) resolveImages(dir string) error {
	for i := range q.Items {
		it := &q.Items[i]
		if it.Type != "HOTSPOT" {
			continue
		}
		label := fmt.Sprintf("item %d (HOTSPOT %s)", i+1, it.ID)
		if !filepath.IsLocal(it.Image) {
			return fmt.Errorf("%s: image %q must be a path inside the quiz file's folder", label, it.Image)
		}
		p := filepath.Join(dir, it.Image)
		f, e := os.Open(p)
		if e != nil {
			return fmt.Errorf("%s: image file %q cannot be opened", label, it.Image)
		}
		st, e := f.Stat()
		head := make([]byte, 512)
		n, _ := io.ReadFull(f, head)
		f.Close()
		if e != nil || st.IsDir() {
			return fmt.Errorf("%s: image %q is not a file", label, it.Image)
		}
		if st.Size() == 0 || st.Size() > canvas.MaxQuizMediaBytes {
			return fmt.Errorf("%s: image %q must be between 1 byte and 20 MiB", label, it.Image)
		}
		if canvas.QuizMediaType(head[:n]) == "" {
			return fmt.Errorf("%s: image %q must be a PNG, JPEG, GIF or WebP file", label, it.Image)
		}
		it.imagePath = p
	}
	return nil
}

func (q *QuizForge) validate() error {
	q.Warnings = nil
	switch q.QuizEngine {
	case "", "new":
	case "classic":
		return fmt.Errorf("Classic quizzes are retired; remove quiz_engine, because Engine quizzes are New Quizzes")
	default:
		return fmt.Errorf(`quiz_engine must be "new" (got %q)`, q.QuizEngine)
	}
	if strings.TrimSpace(q.Title) == "" || len(q.Items) == 0 {
		return fmt.Errorf("quiz needs a title and at least one item")
	}
	if e := q.validateHub(); e != nil {
		return e
	}
	stimuli := map[string]bool{}
	ids := map[string]int{}
	for _, it := range q.Items {
		if it.Type == "STIMULUS" {
			if it.ID == "" {
				return fmt.Errorf("a STIMULUS item needs an id")
			}
			if it.Layout != "" && it.Layout != "beside" && it.Layout != "below" {
				return fmt.Errorf("STIMULUS %s layout must be \"beside\" or \"below\"", it.ID)
			}
			stimuli[it.ID] = true
		}
		if it.ID != "" {
			ids[it.ID]++
		}
	}
	inStimulus := false
	scored := 0
	for i := range q.Items {
		it := &q.Items[i]
		label := fmt.Sprintf("item %d (%s %s)", i+1, it.Type, it.ID)
		for _, key := range it.unknown {
			if key == "rationale" {
				return fmt.Errorf("%s: inline rationale is not supported; move it to top-level rationales: [{\"item_id\": %q, \"rationale\": \"...\"}] (MC/MA use choices there); see engine_reference formats-quiz", label, it.ID)
			}
			q.Warnings = append(q.Warnings, fmt.Sprintf("%s: unknown field %q is ignored; see engine_reference formats-quiz", label, key))
		}
		for j, choice := range it.Choices {
			for _, key := range choice.unknown {
				if key == "rationale" {
					return fmt.Errorf("%s choice %d (%s): inline rationale is not supported; move it to top-level rationales: [{\"item_id\": %q, \"choices\": [{\"id\": %q, \"rationale\": \"...\"}]}]; see engine_reference formats-quiz", label, j+1, choice.ID, it.ID, choice.ID)
				}
				q.Warnings = append(q.Warnings, fmt.Sprintf("%s choice %d (%s): unknown field %q is ignored; see engine_reference formats-quiz", label, j+1, choice.ID, key))
			}
		}
		switch it.Type {
		case "STIMULUS":
			inStimulus = true
			continue
		case "STIMULUS_END":
			inStimulus = false
			continue
		}
		writing := it.isWriting()
		if !qfScoredTypes[it.Type] && !writing {
			return fmt.Errorf("%s: unknown type", label)
		}
		scored++
		if strings.TrimSpace(it.Prompt) == "" && !(it.Type == "ORDERING" && it.Header != "") {
			return fmt.Errorf("%s needs a prompt", label)
		}
		if it.Points == nil || *it.Points < 0 || math.IsNaN(*it.Points) || math.IsInf(*it.Points, 0) {
			return fmt.Errorf("%s needs an explicit nonnegative points value", label)
		}
		if it.StimulusID != "" && !stimuli[it.StimulusID] {
			return fmt.Errorf("%s names stimulus_id %q, which does not exist", label, it.StimulusID)
		}
		if inStimulus && it.StimulusID == "" {
			return fmt.Errorf("%s sits inside a stimulus but has no stimulus_id, so students would not see the passage; add stimulus_id", label)
		}
		if it.MaxFiles != nil && (it.Type != "FILEUPLOAD" || *it.MaxFiles < 1) {
			return fmt.Errorf("%s: max_files is a whole number of 1 or more on a FILEUPLOAD item", label)
		}
		if e := it.validateShape(); e != nil {
			return fmt.Errorf("%s: %v", label, e)
		}
	}
	if scored == 0 {
		return fmt.Errorf("quiz has no scored items")
	}
	seen := map[string]bool{}
	for _, r := range q.Rationales {
		if r.ItemID == "" || ids[r.ItemID] != 1 || seen[r.ItemID] {
			return fmt.Errorf("rationale item_id %q must match exactly one item and appear once", r.ItemID)
		}
		seen[r.ItemID] = true
	}
	for i := range q.Items {
		for j := range q.Rationales {
			if q.Items[i].ID != "" && q.Items[i].ID == q.Rationales[j].ItemID {
				if q.Items[i].isWriting() {
					return fmt.Errorf("item %s takes no rationale; remove its rationales entry", q.Items[i].ID)
				}
				q.Items[i].rationale = &q.Rationales[j]
			}
		}
	}
	for i := range q.Items {
		if e := q.Items[i].validateRationale(); e != nil {
			return e
		}
	}
	return nil
}

// validateRationale requires student feedback on every auto-scored item: MC/MA
// explain every choice (why it is, or isn't, the best answer); other types
// explain the correct answer.
func (it *qfItem) validateRationale() error {
	if !qfScoredTypes[it.Type] {
		return nil
	}
	name := it.ID
	if name == "" {
		name = it.Type
	}
	if it.ID == "" {
		return fmt.Errorf("item %s needs an id so its rationales entry can name it; every auto-scored item gets student feedback", name)
	}
	if it.Type != "MC" && it.Type != "MA" {
		if it.rationale == nil || strings.TrimSpace(it.rationale.Rationale) == "" {
			return fmt.Errorf("item %s needs a rationales entry with a rationale explaining why the correct answer is correct", name)
		}
		return nil
	}
	have := map[string]bool{}
	if it.rationale != nil {
		for _, c := range it.rationale.Choices {
			if strings.TrimSpace(c.Rationale) != "" {
				have[c.ID] = true
			}
		}
	}
	for i, c := range it.Choices {
		key := c.ID
		if key == "" {
			key = string(rune('A' + i))
		}
		if !have[key] {
			why := "why it isn't the best answer"
			if c.Correct {
				why = "why it is the best answer"
			}
			return fmt.Errorf("item %s choice %s needs a rationale in its rationales entry explaining %s; every choice gets one", name, key, why)
		}
	}
	return nil
}

func (it *qfItem) validateShape() error {
	switch it.Type {
	case "MC", "MA":
		if len(it.Choices) < 2 {
			return fmt.Errorf("needs at least two choices")
		}
		n := 0
		for i, c := range it.Choices {
			if strings.TrimSpace(c.Text) == "" {
				return fmt.Errorf("choice %d has no text", i+1)
			}
			if c.Correct {
				n++
			}
		}
		if it.Type == "MC" && n != 1 {
			return fmt.Errorf("has %d correct choices (need 1)", n)
		}
		if it.Type == "MA" && n < 2 {
			return fmt.Errorf("has %d correct choices (need at least 2)", n)
		}
	case "TF":
		var v bool
		if json.Unmarshal(it.Answer, &v) != nil {
			return fmt.Errorf("answer must be true or false")
		}
	case "NUMERICAL":
		var n json.Number
		if json.Unmarshal(it.Answer, &n) != nil || n == "" {
			return fmt.Errorf("answer must be a number")
		}
	case "MATCHING":
		if len(it.Pairs) < 2 {
			return fmt.Errorf("needs at least two pairs")
		}
	case "ORDERING":
		var s []string
		if json.Unmarshal(it.Items, &s) != nil || len(s) < 2 {
			return fmt.Errorf("items must list at least two strings in correct order")
		}
	case "CATEGORIZATION":
		var s []struct{ Label, Category string }
		if json.Unmarshal(it.Items, &s) != nil || len(s) == 0 || len(it.Categories) < 2 {
			return fmt.Errorf("needs 2+ categories and items of {label, category}")
		}
		cats := map[string]bool{}
		for _, c := range it.Categories {
			cats[c] = true
		}
		for _, x := range s {
			if !cats[x.Category] {
				return fmt.Errorf("item %q names unknown category %q", x.Label, x.Category)
			}
		}
	case "FITB":
		_, e := it.fitbBlanks()
		return e
	case "HOTSPOT":
		return it.validateHotspot()
	}
	return nil
}

func (it *qfItem) validateHotspot() error {
	if it.ID == "" {
		return fmt.Errorf("a HOTSPOT item needs an id")
	}
	if strings.TrimSpace(it.Image) == "" {
		return fmt.Errorf("needs image: a local image file path, relative to the quiz file")
	}
	r := it.Region
	if r == nil {
		return fmt.Errorf("needs region: {\"type\": \"oval|square|polygon\", \"coordinates\": [{\"x\":0.1,\"y\":0.2}, ...]}")
	}
	switch r.Type {
	case "oval", "square":
		if len(r.Coordinates) != 2 {
			return fmt.Errorf("a %s region needs exactly two coordinates (oval: center then width/height; square: top-left then bottom-right)", r.Type)
		}
	case "polygon":
		if len(r.Coordinates) < 3 {
			return fmt.Errorf("a polygon region needs at least three coordinates")
		}
	default:
		return fmt.Errorf("region type must be oval, square or polygon")
	}
	for _, c := range r.Coordinates {
		if c.X < 0 || c.X > 1 || c.Y < 0 || c.Y > 1 || math.IsNaN(c.X) || math.IsNaN(c.Y) {
			return fmt.Errorf("region coordinates are proportions of the image size and must be between 0 and 1")
		}
	}
	return nil
}

var blankToken = regexp.MustCompile(`\[blank\d*\]`)

// fitbBlanks returns the accepted answers per blank after the shape checks.
func (it *qfItem) fitbBlanks() ([][]string, error) {
	tokens := blankToken.FindAllString(it.Prompt, -1)
	mode := strings.ToLower(it.AnswerMode)
	if mode == "" {
		mode = "open_entry"
		if len(it.Options) > 0 {
			return nil, fmt.Errorf("options needs answer_mode: use \"dropdown\" for a menu in the sentence or \"wordbank\" for a list of words to drag, or remove options for a typed blank")
		}
	}
	if mode != "open_entry" && mode != "dropdown" && mode != "wordbank" {
		return nil, fmt.Errorf("answer_mode %q is not supported; use open_entry, dropdown or wordbank", it.AnswerMode)
	}
	if mode == "open_entry" && len(it.Options) > 0 {
		return nil, fmt.Errorf("answer_mode open_entry is a typed blank and never shows options; use dropdown or wordbank, or remove options")
	}
	var flat []string
	var nested [][]string
	if json.Unmarshal(it.Accept, &flat) != nil {
		flat = nil
		if json.Unmarshal(it.Accept, &nested) != nil {
			return nil, fmt.Errorf("accept must be a list of answers (or one list per blank)")
		}
	}
	if len(tokens) > 1 {
		if len(tokens) > 3 {
			return nil, fmt.Errorf("multi-blank FITB supports at most 3 blanks")
		}
		if mode != "open_entry" {
			return nil, fmt.Errorf("multi-blank FITB supports open_entry only; use separate single-blank items for %s", mode)
		}
		if len(nested) != len(tokens) {
			return nil, fmt.Errorf("multi-blank FITB needs one non-empty accept array per blank")
		}
		for _, g := range nested {
			if len(g) == 0 {
				return nil, fmt.Errorf("multi-blank FITB needs one non-empty accept array per blank")
			}
		}
		return nested, nil
	}
	if len(tokens) == 1 && flat == nil && len(nested) == 1 {
		flat = nested[0]
	}
	if len(tokens) != 1 || len(flat) == 0 {
		return nil, fmt.Errorf("single-blank FITB needs exactly one [blank] and a non-empty flat accept list")
	}
	if mode == "dropdown" || mode == "wordbank" {
		if len(it.Options) == 0 {
			return nil, fmt.Errorf("%s requires a non-empty options array", mode)
		}
		if _, ok := fitbSelected(it.Options, flat); !ok {
			return nil, fmt.Errorf("%s accept answer must appear in options", mode)
		}
	}
	return [][]string{flat}, nil
}

func fitbSelected(options, accept []string) (int, bool) {
	for i, o := range options {
		for _, a := range accept {
			if strings.EqualFold(strings.TrimSpace(o), strings.TrimSpace(a)) {
				return i, true
			}
		}
	}
	return 0, false
}

func (it qfItem) isWriting() bool { return it.Type == "ESSAY" || it.Type == "FILEUPLOAD" }

// preparedItems returns every item students answer, in order, with its
// stimulus passage inlined and its prompt presented (code blocks, TEKS label).
// Written-response items are included.
func (q *QuizForge) preparedItems() []qfItem { return q.prepareItems(true) }

// prepareItems is preparedItems; inline false leaves each passage to its real
// Canvas stimulus.
func (q *QuizForge) prepareItems(inline bool) []qfItem {
	stim := map[string]string{}
	for _, it := range q.Items {
		if it.Type == "STIMULUS" {
			stim[it.ID] = it.Prompt
		}
	}
	var out []qfItem
	for _, it := range q.Items {
		if !qfScoredTypes[it.Type] && !it.isWriting() {
			continue
		}
		if inline && it.StimulusID != "" {
			it.Prompt = stim[it.StimulusID] + it.Prompt
		}
		if it.Prompt != "" {
			it.Prompt = highlightCodeBlocks(it.Prompt) + teksLabel(it.teksCodes())
		}
		out = append(out, it)
	}
	return out
}

// itemPayloads prepares and transforms every scored item in order, with each
// stimulus passage inlined.
func (q *QuizForge) itemPayloads() []map[string]any { return q.buildPayloads(true) }

func (q *QuizForge) buildPayloads(inline bool) []map[string]any {
	var out []map[string]any
	for _, it := range q.prepareItems(inline) {
		pos := len(out) + 1
		p := normalizeStudentText(it.build()).(map[string]any)
		p["item"].(map[string]any)["points_possible"] = *it.Points
		p["item"].(map[string]any)["position"] = pos
		out = append(out, p)
	}
	return out
}

var emDash = regexp.MustCompile(`(?i)\s*(?:\x{2014}|&mdash;|&#8212;|&#x2014;)\s*`)

// normalizeStudentText replaces em dashes in every string a student will see.
func normalizeStudentText(v any) any {
	switch x := v.(type) {
	case string:
		return emDash.ReplaceAllString(x, " - ")
	case []any:
		for i := range x {
			x[i] = normalizeStudentText(x[i])
		}
		return x
	case []string:
		out := make([]any, len(x))
		for i := range x {
			out[i] = normalizeStudentText(x[i])
		}
		return out
	case []map[string]any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = normalizeStudentText(x[i])
		}
		return out
	case map[string]string:
		out := map[string]any{}
		for k, s := range x {
			out[k] = normalizeStudentText(s)
		}
		return out
	case map[string]any:
		for k, s := range x {
			x[k] = normalizeStudentText(s)
		}
		return x
	}
	return v
}

func para(s string) string {
	if strings.HasPrefix(strings.TrimSpace(s), "<") {
		return s
	}
	return "<p>" + s + "</p>"
}

func wrap(entry map[string]any) map[string]any {
	return map[string]any{"item": map[string]any{"entry_type": "Item", "entry": entry}}
}

// Student feedback colors are fixed by the Engine, whatever the rationale text
// carries: green explains a correct answer, red explains a distractor.
const (
	feedbackGreen = "#2e7d32"
	feedbackRed   = "#c62828"
)

var (
	feedbackStyleAttr = regexp.MustCompile(`(?i)\s+style\s*=\s*("[^"]*"|'[^']*')`)
	feedbackColorTags = regexp.MustCompile(`(?i)</?(span|font)\b[^>]*>`)
	feedbackParaBreak = regexp.MustCompile(`(?i)</p>\s*<p\b[^>]*>`)
	feedbackParaOpen  = regexp.MustCompile(`(?i)^<p\b[^>]*>`)
	feedbackParaClose = regexp.MustCompile(`(?i)</p>$`)
	feedbackOldLabel  = regexp.MustCompile(`(?i)^(<(strong|b)>\s*)?why this[^:<]{0,40}:\s*(</(strong|b)>)?\s*`)
)

// rationaleInner reduces an authored rationale to its explanation: wrappers,
// colors and an earlier "Why this ..." label are removed so the Engine's own
// label and color apply.
func rationaleInner(s string) string {
	s = strings.TrimSpace(s)
	s = feedbackStyleAttr.ReplaceAllString(s, "")
	s = feedbackColorTags.ReplaceAllString(s, "")
	s = feedbackParaBreak.ReplaceAllString(s, "<br>")
	s = strings.TrimSpace(feedbackParaOpen.ReplaceAllString(s, ""))
	s = strings.TrimSpace(feedbackParaClose.ReplaceAllString(s, ""))
	return strings.TrimSpace(feedbackOldLabel.ReplaceAllString(s, ""))
}

func feedbackHTML(color, label, text string) string {
	return `<p style="color: ` + color + `;"><strong>` + label + `</strong> ` + rationaleInner(text) + `</p>`
}

// choiceFeedback colors one MC/MA choice's rationale by whether it is correct.
func (it qfItem) choiceFeedback(correct bool, text string) string {
	switch {
	case it.Type == "MA" && correct:
		return feedbackHTML(feedbackGreen, "Why this choice is correct:", text)
	case it.Type == "MA":
		return feedbackHTML(feedbackRed, "Why this choice isn't correct:", text)
	case correct:
		return feedbackHTML(feedbackGreen, "Why this is the best answer:", text)
	}
	return feedbackHTML(feedbackRed, "Why this isn't the best answer:", text)
}

var choiceTextTags = regexp.MustCompile(`<[^>]*>`)

// missedFeedback explains one correct choice in the item's incorrect feedback:
// Canvas shows a choice's rationale only for the choice the student picked, so
// a student who missed the question would otherwise never see why the correct
// answer is correct.
func (it qfItem) missedFeedback(choiceText, rationale string) string {
	label := "Why “%s” is the best answer:"
	if it.Type == "MA" {
		label = "Why “%s” is a correct choice:"
	}
	text := strings.Join(strings.Fields(choiceTextTags.ReplaceAllString(choiceText, " ")), " ")
	return feedbackHTML(feedbackGreen, fmt.Sprintf(label, text), rationale)
}

// neutralFeedback is shown whatever the student answered: for MC/MA it is the
// optional general note beside the per-choice feedback; for other auto-scored
// items it explains the correct answer, in green.
func (it qfItem) neutralFeedback() map[string]any {
	if it.rationale == nil || strings.TrimSpace(it.rationale.Rationale) == "" {
		return map[string]any{}
	}
	if it.Type == "MC" || it.Type == "MA" {
		return map[string]any{"neutral": "<p>" + rationaleInner(it.rationale.Rationale) + "</p>"}
	}
	return map[string]any{"neutral": feedbackHTML(feedbackGreen, "Why this is correct:", it.rationale.Rationale)}
}

func (it qfItem) title(def string) string {
	if it.ID != "" {
		return it.ID
	}
	return def
}

func (it qfItem) build() map[string]any {
	switch it.Type {
	case "MC", "MA":
		return it.buildChoice()
	case "TF":
		var v bool
		_ = json.Unmarshal(it.Answer, &v)
		return wrap(map[string]any{"title": it.title("TF"), "item_body": it.Prompt, "interaction_type_slug": "true-false",
			"interaction_data": map[string]any{"true_choice": "True", "false_choice": "False"},
			"scoring_data":     map[string]any{"value": v}, "scoring_algorithm": "Equivalence", "feedback": it.neutralFeedback()})
	case "NUMERICAL":
		return it.buildNumeric()
	case "FITB":
		return it.buildFITB()
	case "HOTSPOT":
		return it.buildHotspot()
	case "MATCHING":
		return it.buildMatching()
	case "ORDERING":
		return it.buildOrdering()
	case "ESSAY":
		return it.buildEssay()
	case "FILEUPLOAD":
		return it.buildFileUpload()
	default:
		return it.buildCategorization()
	}
}

// Written items have no scoring_data: CE-SE cannot score them; the teacher
// grades them in SpeedGrader. These payloads are NOT yet checked against
// Canvas Live (recalled from the New Quizzes Items API).
func (it qfItem) buildEssay() map[string]any {
	data := map[string]any{"rce": true, "spell_check": false, "word_count": false, "word_limit_enabled": false}
	if it.WordLimitMin != nil || it.WordLimitMax != nil {
		data["word_limit_enabled"], data["word_count"] = true, true
		if it.WordLimitMin != nil {
			data["word_limit_min"] = *it.WordLimitMin
		}
		if it.WordLimitMax != nil {
			data["word_limit_max"] = *it.WordLimitMax
		}
	}
	return wrap(map[string]any{"title": it.title("ESSAY"), "item_body": it.Prompt, "interaction_type_slug": "essay",
		"interaction_data": data, "scoring_algorithm": "None", "scoring_data": map[string]any{"value": ""}, "feedback": map[string]any{}})
}

// uploadTypes lists the accepted file suffixes as Canvas stores them, such as ".pdf".
func (it qfItem) uploadTypes() []string {
	var formats []string
	for _, f := range it.AcceptedFormats {
		if f = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(f), ".")); f != "" {
			formats = append(formats, "."+f)
		}
	}
	return formats
}

func (it qfItem) buildFileUpload() map[string]any {
	formats := it.uploadTypes()
	// Without max_files the student may upload any number of files.
	data := map[string]any{"files_count": "1", "restrict_count": false}
	if it.MaxFiles != nil {
		data = map[string]any{"files_count": strconv.Itoa(*it.MaxFiles), "restrict_count": true}
	}
	properties := map[string]any{"allowed_types": strings.Join(formats, ","), "restrict_types": len(formats) > 0}
	return wrap(map[string]any{"title": it.title("FILEUPLOAD"), "item_body": it.Prompt, "interaction_type_slug": "file-upload",
		"interaction_data": data, "properties": properties, "scoring_algorithm": "None", "scoring_data": map[string]any{"value": ""}, "feedback": map[string]any{}})
}

// buildHotspot leaves image_url empty; PushQuiz fills it after the image upload.
// Shape from the New Quizzes Items API reference; not yet checked in Canvas Live.
func (it qfItem) buildHotspot() map[string]any {
	coords := make([]map[string]any, len(it.Region.Coordinates))
	for i, c := range it.Region.Coordinates {
		coords[i] = map[string]any{"x": c.X, "y": c.Y}
	}
	return wrap(map[string]any{"title": it.title("HOTSPOT"), "item_body": it.Prompt, "interaction_type_slug": "hot-spot",
		"interaction_data": map[string]any{"image_url": ""}, "properties": map[string]any{},
		"scoring_data":      map[string]any{"value": map[string]any{"type": it.Region.Type, "coordinates": coords}},
		"scoring_algorithm": "HotSpot", "feedback": it.neutralFeedback()})
}

func (it qfItem) buildChoice() map[string]any {
	rat := map[string]string{}
	if it.rationale != nil {
		for _, c := range it.rationale.Choices {
			rat[c.ID] = c.Rationale
		}
	}
	choices := make([]map[string]any, len(it.Choices))
	feedback := map[string]any{}
	var correct, wrong []string
	missed := ""
	for i, c := range it.Choices {
		id := newUUID()
		choices[i] = map[string]any{"id": id, "position": i + 1, "item_body": para(c.Text)}
		key := c.ID
		if key == "" {
			key = string(rune('A' + i))
		}
		if r := rat[key]; r != "" {
			feedback[id] = it.choiceFeedback(c.Correct, r)
			if c.Correct {
				missed += it.missedFeedback(c.Text, r)
			} else {
				wrong = append(wrong, id)
			}
		}
		if c.Correct {
			correct = append(correct, id)
		}
	}
	// Canvas reliably shows only the picked choice's feedback, so each wrong
	// choice also carries the correct answer's explanation.
	for _, id := range wrong {
		feedback[id] = feedback[id].(string) + missed
	}
	entry := map[string]any{"title": it.title(it.Type), "item_body": it.Prompt, "interaction_data": map[string]any{"choices": choices}, "answer_feedback": feedback}
	general := it.neutralFeedback()
	// An MA student who leaves out a correct choice picks no wrong choice, so
	// the question's incorrect feedback still names the correct choices.
	if missed != "" && it.Type == "MA" {
		general["incorrect"] = missed
	}
	if len(general) > 0 {
		entry["feedback"] = general
	}
	if it.Type == "MC" {
		entry["interaction_type_slug"], entry["scoring_data"], entry["scoring_algorithm"] = "choice", map[string]any{"value": correct[0]}, "Equivalence"
	} else {
		entry["interaction_type_slug"], entry["scoring_data"], entry["scoring_algorithm"] = "multi-answer", map[string]any{"value": correct}, "AllOrNothing"
	}
	return wrap(entry)
}

// Numeric needs scoring_algorithm "Numeric" and a value ARRAY of response
// objects; Equivalence rejects the array and the response would not grade.
func (it qfItem) buildNumeric() map[string]any {
	var n json.Number
	_ = json.Unmarshal(it.Answer, &n)
	ans, ev := n.String(), it.Evaluation
	resp := map[string]any{"id": newUUID(), "type": "exactResponse", "value": ans}
	switch ev.Mode {
	case "range":
		resp = map[string]any{"id": newUUID(), "type": "withinARange", "start": ev.Min.String(), "end": ev.Max.String()}
	case "percent_margin", "absolute_margin":
		mt := "percent"
		if ev.Mode == "absolute_margin" {
			mt = "absolute"
		}
		resp = map[string]any{"id": newUUID(), "type": "marginOfError", "value": ans, "margin": ev.Value.String(), "margin_type": mt}
	case "decimal_places", "significant_digits":
		pt := "decimals"
		if ev.Mode == "significant_digits" {
			pt = "significantDigits"
		}
		resp = map[string]any{"id": newUUID(), "type": "preciseResponse", "value": ans, "precision": ev.Value.String(), "precision_type": pt}
	}
	return wrap(map[string]any{"title": it.title("NUM"), "item_body": it.Prompt, "interaction_type_slug": "numeric",
		"interaction_data": map[string]any{}, "scoring_data": map[string]any{"value": []any{resp}},
		"scoring_algorithm": "Numeric", "feedback": it.neutralFeedback()})
}

func (it qfItem) buildFITB() map[string]any {
	groups, _ := it.fitbBlanks() // validated
	mode := strings.ToLower(it.AnswerMode)
	if mode == "" {
		mode = "open_entry"
	}
	body := blankToken.ReplaceAllString(it.Prompt, "`Blank`")
	// edit_distance must be >= 1 (0 is rejected with HTTP 422).
	closeEnough := func(answer string) map[string]any {
		return map[string]any{"value": answer, "blank_text": answer, "ignore_case": !it.CaseSensitive, "edit_distance": 1}
	}
	var interaction map[string]any
	var values []any
	if len(groups) > 1 {
		blanks := []any{}
		for _, g := range groups {
			id := newUUID()
			blanks = append(blanks, map[string]any{"id": id, "answer_type": "openEntry"})
			values = append(values, map[string]any{"id": id, "scoring_data": closeEnough(g[0]), "scoring_algorithm": "TextCloseEnough"})
		}
		interaction = map[string]any{"blanks": blanks, "word_bank_choices": []any{}, "reuse_word_bank_choices": false}
	} else {
		id, answers := newUUID(), groups[0]
		switch mode {
		case "wordbank":
			bank := make([]map[string]any, len(it.Options))
			for i, o := range it.Options {
				bank[i] = map[string]any{"id": newUUID(), "item_body": o}
			}
			sel, _ := fitbSelected(it.Options, answers)
			interaction = map[string]any{"blanks": []any{map[string]any{"id": id, "choices": nil, "answer_type": "wordbank"}}, "word_bank_choices": bank, "reuse_word_bank_choices": true}
			values = []any{map[string]any{"id": id, "scoring_algorithm": "TextEquivalence",
				"scoring_data": map[string]any{"value": answers[0], "choice_id": bank[sel]["id"], "blank_text": answers[0]}}}
		case "dropdown":
			choices := make([]map[string]any, len(it.Options))
			for i, o := range it.Options {
				choices[i] = map[string]any{"id": newUUID(), "position": i + 1, "item_body": o}
			}
			sel, _ := fitbSelected(it.Options, answers)
			interaction = map[string]any{"blanks": []any{map[string]any{"id": id, "choices": choices, "answer_type": "dropdown"}}}
			values = []any{map[string]any{"id": id, "scoring_algorithm": "Equivalence",
				"scoring_data": map[string]any{"value": choices[sel]["id"], "blank_text": answers[0]}}}
		default:
			interaction = map[string]any{"blanks": []any{map[string]any{"id": id, "answer_type": "openEntry"}}, "word_bank_choices": []any{}, "reuse_word_bank_choices": false}
			values = []any{map[string]any{"id": id, "scoring_algorithm": "TextCloseEnough", "scoring_data": closeEnough(answers[0])}}
		}
	}
	return wrap(map[string]any{"title": it.title("FITB"), "item_body": body, "interaction_type_slug": "rich-fill-blank",
		"interaction_data": interaction, "scoring_data": map[string]any{"value": values, "working_item_body": body},
		"scoring_algorithm": "MultipleMethods", "feedback": it.neutralFeedback()})
}

func (it qfItem) buildMatching() map[string]any {
	answers := make([]string, 0, len(it.Pairs)+len(it.Distractors))
	questions := make([]map[string]any, len(it.Pairs))
	value := map[string]string{}
	matches := make([]map[string]string, len(it.Pairs))
	for i, p := range it.Pairs {
		qid := fmt.Sprint(10001 + i)
		answers = append(answers, p.Right)
		questions[i] = map[string]any{"id": qid, "item_body": p.Left}
		value[qid] = p.Right
		matches[i] = map[string]string{"answer_body": p.Right, "question_id": qid, "question_body": p.Left}
	}
	answers = append(answers, it.Distractors...)
	d := it.Distractors
	if d == nil {
		d = []string{}
	}
	return wrap(map[string]any{"title": it.title("MATCH"), "item_body": it.Prompt, "interaction_type_slug": "matching",
		"interaction_data":  map[string]any{"answers": answers, "questions": questions},
		"scoring_data":      map[string]any{"value": value, "edit_data": map[string]any{"matches": matches, "distractors": d}},
		"scoring_algorithm": "DeepEquals", "feedback": it.neutralFeedback()})
}

func (it qfItem) buildOrdering() map[string]any {
	var list []string
	_ = json.Unmarshal(it.Items, &list)
	choices, order := map[string]any{}, make([]string, len(list))
	for i, t := range list {
		id := newUUID()
		choices[id] = map[string]any{"id": id, "item_body": t} // plain text
		order[i] = id
	}
	body := it.Prompt
	if body == "" {
		body = para(it.Header)
	}
	return wrap(map[string]any{"title": it.title("ORDER"), "item_body": body, "interaction_type_slug": "ordering",
		"interaction_data": map[string]any{"choices": choices}, "scoring_data": map[string]any{"value": order},
		"scoring_algorithm": "DeepEquals", "feedback": it.neutralFeedback()})
}

func (it qfItem) buildCategorization() map[string]any {
	var list []struct{ Label, Category string }
	_ = json.Unmarshal(it.Items, &list)
	cats, order, byLabel := map[string]any{}, []string{}, map[string]string{}
	for _, l := range it.Categories {
		id := newUUID()
		cats[id] = map[string]any{"id": id, "item_body": l}
		order = append(order, id)
		byLabel[l] = id
	}
	distractors, members := map[string]any{}, map[string][]string{}
	for _, x := range list {
		id := newUUID()
		distractors[id] = map[string]any{"id": id, "item_body": x.Label}
		members[byLabel[x.Category]] = append(members[byLabel[x.Category]], id)
	}
	for _, d := range it.Distractors { // unsortable extras
		id := newUUID()
		distractors[id] = map[string]any{"id": id, "item_body": d}
	}
	value := make([]any, len(order))
	for i, c := range order {
		m := members[c]
		if m == nil {
			m = []string{}
		}
		value[i] = map[string]any{"id": c, "scoring_data": map[string]any{"value": m}, "scoring_algorithm": "AllOrNothing"}
	}
	return wrap(map[string]any{"title": it.title("CAT"), "item_body": it.Prompt, "interaction_type_slug": "categorization",
		"interaction_data":  map[string]any{"categories": cats, "distractors": distractors, "category_order": order},
		"scoring_data":      map[string]any{"value": value, "score_method": "all_or_nothing"},
		"scoring_algorithm": "Categorization", "feedback": it.neutralFeedback()})
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// quizStep is one quiz entry in Canvas order: a stimulus, or the scored item
// at index item of the prepared items.
type quizStep struct {
	stimulus *qfItem
	item     int
}

// quizSteps lists the quiz entries in order with real stimuli: each STIMULUS
// takes its own position ahead of the questions that follow it.
func (q *QuizForge) quizSteps() []quizStep {
	var out []quizStep
	n := 0
	for i := range q.Items {
		it := &q.Items[i]
		switch {
		case it.Type == "STIMULUS":
			out = append(out, quizStep{stimulus: it, item: -1})
		case qfScoredTypes[it.Type] || it.isWriting():
			out = append(out, quizStep{item: n})
			n++
		}
	}
	return out
}

func (q *QuizForge) hasStimuli() bool {
	for _, it := range q.Items {
		if it.Type == "STIMULUS" {
			return true
		}
	}
	return false
}

// stimulusTitle is the student-facing heading Canvas requires on a stimulus.
func (it qfItem) stimulusTitle() string {
	if t := strings.TrimSpace(it.Title); t != "" {
		return t
	}
	return "Passage"
}

// stimulusOrientation is Canvas's name for the layout: questions to the right
// ("left") or below ("top").
func (it qfItem) stimulusOrientation() string {
	if it.Layout == "below" {
		return "top"
	}
	return "left"
}
