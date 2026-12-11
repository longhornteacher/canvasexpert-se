package domain

import (
	"fmt"
	"regexp"
	"strings"
)

// NewQuizEditDocument changes content, item points and quiz settings,
// never answers or student results.
// Maps preserve the distinction between absent, null and empty observed fields.
type NewQuizEditDocument struct {
	Schema       int                 `yaml:"schema"`
	Kind         string              `yaml:"kind"`
	Course       string              `yaml:"course"`
	Instance     string              `yaml:"instance"`
	CourseID     int64               `yaml:"course_id"`
	AssignmentID int64               `yaml:"assignment_id"`
	Observed     NewQuizEditSnapshot `yaml:"observed"`
	Changes      map[string]any      `yaml:"changes"`
	Items        []NewQuizEditItem   `yaml:"items"`
	Outcome      ActionOutcome       `yaml:"outcome,omitempty"`
}

type NewQuizEditSnapshot struct {
	Instance     string         `yaml:"instance"`
	CourseID     int64          `yaml:"course_id"`
	AssignmentID int64          `yaml:"assignment_id"`
	Fields       map[string]any `yaml:"fields"`
}

type NewQuizEditItem struct {
	ItemID              string                  `yaml:"item_id"`
	EntryID             string                  `yaml:"entry_id"`
	Position            int                     `yaml:"position"`
	EntryType           string                  `yaml:"entry_type"`
	InteractionTypeSlug string                  `yaml:"interaction_type_slug"`
	Editable            bool                    `yaml:"editable"`
	Reason              string                  `yaml:"reason,omitempty"`
	Observed            NewQuizItemEditSnapshot `yaml:"observed"`
	Changes             map[string]any          `yaml:"changes"`
	Outcome             ActionOutcome           `yaml:"outcome,omitempty"`
}

type NewQuizItemEditSnapshot struct {
	ItemID              string         `yaml:"item_id"`
	EntryID             string         `yaml:"entry_id"`
	EntryType           string         `yaml:"entry_type"`
	InteractionTypeSlug string         `yaml:"interaction_type_slug"`
	Fields              map[string]any `yaml:"fields"`
}

var quizEditID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func (d *NewQuizEditDocument) Validate() error {
	if d.Schema != 1 || d.Kind != "new-quiz-edit" || !validNickname(d.Course) {
		return fmt.Errorf("expected schema: 1, kind: new-quiz-edit and a safe course nickname")
	}
	b := d.Observed
	if !validInstance(d.Instance) || d.CourseID <= 0 || d.AssignmentID <= 0 || d.Instance != b.Instance || d.CourseID != b.CourseID || d.AssignmentID != b.AssignmentID {
		return fmt.Errorf("New Quiz identity differs from the pulled baseline")
	}
	if err := validateQuizTextChanges(d.Changes, false); err != nil {
		return err
	}
	if err := validateOutcome(d.Outcome); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, it := range d.Items {
		b := it.Observed
		if !quizEditID.MatchString(it.ItemID) || seen[it.ItemID] || it.ItemID != b.ItemID || it.EntryID != b.EntryID || it.EntryType != b.EntryType || it.InteractionTypeSlug != b.InteractionTypeSlug {
			return fmt.Errorf("item identity differs from the pulled baseline or is repeated: %q", it.ItemID)
		}
		seen[it.ItemID] = true
		if err := validateQuizTextChanges(it.Changes, true); err != nil {
			return fmt.Errorf("item %s: %w", it.ItemID, err)
		}
		if err := validateOutcome(it.Outcome); err != nil {
			return err
		}
	}
	return nil
}

// QuizSettingKeys are the New Quiz settings new-quiz-edit can change, spelled
// as in quiz authoring's metadata.canvas.
var QuizSettingKeys = map[string]string{
	"require_student_access_code": "bool", "access_code": "code",
	"allow_multiple_attempts": "bool", "allowed_attempts": "attempts", "score_to_keep": "keep",
	"attempt_cooldown": "minutes", "build_on_last_attempt": "bool", "time_limit_minutes": "minutes",
	"shuffle_answers": "bool", "shuffle_questions": "bool", "one_at_a_time": "bool",
	"allow_backtracking": "bool", "calculator_type": "calculator",
}

// QuizWholeNumber reads a YAML or JSON number that is a whole number.
func QuizWholeNumber(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case uint64:
		return int64(n), n <= 1<<62
	case float64:
		return int64(n), n == float64(int64(n))
	}
	return 0, false
}

func validateQuizSettingsChanges(value any) error {
	settings, ok := value.(map[string]any)
	if !ok || len(settings) == 0 {
		return fmt.Errorf("settings must be a mapping of quiz settings to change")
	}
	for key, v := range settings {
		kind, known := QuizSettingKeys[key]
		if !known {
			return fmt.Errorf("unsupported New Quiz setting %q; supported: require_student_access_code, access_code, allow_multiple_attempts, allowed_attempts, score_to_keep, attempt_cooldown, build_on_last_attempt, time_limit_minutes, shuffle_answers, shuffle_questions, one_at_a_time, allow_backtracking, calculator_type", key)
		}
		switch kind {
		case "code":
			if _, ok := v.(string); !ok {
				return fmt.Errorf("settings.access_code must be a string")
			}
		case "bool":
			if _, ok := v.(bool); !ok {
				return fmt.Errorf("settings.%s must be true or false", key)
			}
		case "attempts":
			if text, ok := v.(string); ok && text == "unlimited" {
				continue
			}
			if n, ok := QuizWholeNumber(v); !ok || n != -1 && n < 1 || n > 1000 {
				return fmt.Errorf("settings.allowed_attempts must be a positive whole number, -1 or \"unlimited\"")
			}
		case "keep":
			if v != "highest" && v != "latest" && v != "average" && v != "first" {
				return fmt.Errorf("settings.score_to_keep must be highest, latest, average or first")
			}
		case "minutes":
			if n, ok := QuizWholeNumber(v); !ok || n < 0 || n > 60*24*30 {
				return fmt.Errorf("settings.%s must be a whole number of minutes, 0 to turn it off", key)
			}
		case "calculator":
			if v != "none" && v != "basic" && v != "scientific" {
				return fmt.Errorf("settings.calculator_type must be none, basic or scientific")
			}
		}
	}
	if settings["allow_multiple_attempts"] == false {
		for _, key := range []string{"score_to_keep", "attempt_cooldown", "build_on_last_attempt"} {
			if _, set := settings[key]; set {
				return fmt.Errorf("settings.%s needs multiple attempts; leave it out when allow_multiple_attempts is false", key)
			}
		}
		if n, ok := QuizWholeNumber(settings["allowed_attempts"]); ok && n != 1 || settings["allowed_attempts"] == "unlimited" {
			return fmt.Errorf("allow_multiple_attempts: false contradicts allowed_attempts other than 1")
		}
	}
	if settings["allow_multiple_attempts"] == true {
		if n, ok := QuizWholeNumber(settings["allowed_attempts"]); ok && n == 1 {
			return fmt.Errorf("allow_multiple_attempts: true contradicts allowed_attempts: 1")
		}
	}
	return nil
}

func validateQuizTextChanges(changes map[string]any, item bool) error {
	for key, value := range changes {
		if item && key == "points_possible" {
			if points, err := ParseDecimal(fmt.Sprint(value)); err != nil || points.Sign() < 0 {
				return fmt.Errorf("points_possible must be a non-negative decimal")
			}
			continue
		}
		if !item && key == "settings" {
			if err := validateQuizSettingsChanges(value); err != nil {
				return err
			}
			continue
		}
		if item && key == "feedback" {
			feedback, ok := value.(map[string]any)
			if !ok {
				return fmt.Errorf("feedback changes must be a mapping of neutral, correct or incorrect strings")
			}
			for k, v := range feedback {
				if k != "neutral" && k != "correct" && k != "incorrect" {
					return fmt.Errorf("unsupported feedback change %q", k)
				}
				if _, ok := v.(string); !ok {
					return fmt.Errorf("feedback.%s must be a string; use an empty string to clear", k)
				}
			}
			continue
		}
		if item && key == "answer_feedback" {
			feedback, ok := value.(map[string]any)
			if !ok {
				return fmt.Errorf("answer_feedback changes must map pulled choice IDs to strings")
			}
			for k, v := range feedback {
				if !quizEditID.MatchString(k) {
					return fmt.Errorf("answer_feedback key %q is not a choice ID", k)
				}
				if _, ok := v.(string); !ok {
					return fmt.Errorf("answer_feedback.%s must be a string", k)
				}
			}
			continue
		}
		if key != "title" && !(item && key == "item_body") && !(!item && key == "instructions") {
			return fmt.Errorf("unsupported New Quiz content change %q", key)
		}
		text, ok := value.(string)
		if !ok || key == "title" && strings.TrimSpace(text) == "" {
			return fmt.Errorf("%s must be a string (title cannot be empty); null is not an edit", key)
		}
	}
	return nil
}
