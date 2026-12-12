package domain

import "gopkg.in/yaml.v3"

// QuizResult contains only score facts. A failed read is represented as
// quiz_result: unknown alongside quiz_result_reason on the work document.
type QuizResult struct {
	Version        string           `yaml:"version"`
	PointsPossible string           `yaml:"points_possible"`
	Score          string           `yaml:"score"`
	FudgePoints    *string          `yaml:"fudge_points"`
	EarnedTotal    string           `yaml:"earned_total"`
	Items          []QuizResultItem `yaml:"items"`
}
type QuizResultItem struct {
	ItemID         string  `yaml:"item_id"`
	Points         *string `yaml:"points"`
	PointsPossible string  `yaml:"points_possible"`
}
type quizResultFields QuizResult

func (r QuizResult) MarshalYAML() (any, error) {
	if r.Version == "" {
		return "unknown", nil
	}
	return quizResultFields(r), nil
}
func (r *QuizResult) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode && n.Value == "unknown" {
		*r = QuizResult{}
		return nil
	}
	return n.Decode((*quizResultFields)(r))
}
