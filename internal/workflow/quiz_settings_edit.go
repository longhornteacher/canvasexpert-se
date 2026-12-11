package workflow

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"canvasexpertse/internal/domain"
)

func maskedAccessCode(s string) bool {
	return s != "" && strings.Trim(s, "*•") == ""
}

// quizSettingsWant turns changes.settings (authoring spelling) into the New
// Quizzes quiz_settings values to set, keyed by path ("multiple_attempts.
// max_attempts"). Only the requested settings appear.
func quizSettingsWant(settings map[string]any) map[string]any {
	want := map[string]any{}
	for key, v := range settings {
		switch key {
		case "access_code":
			// Only presence is observable in a pulled draft. The caller adds
			// the private value directly to the outgoing PATCH.
			continue
		case "allow_multiple_attempts":
			want["multiple_attempts.multiple_attempts_enabled"] = v
		case "allowed_attempts":
			n, _ := domain.QuizWholeNumber(v)
			switch {
			case v == "unlimited" || n == -1:
				want["multiple_attempts.multiple_attempts_enabled"], want["multiple_attempts.attempt_limit"] = true, false
			case n == 1:
				want["multiple_attempts.multiple_attempts_enabled"] = false
			default:
				want["multiple_attempts.multiple_attempts_enabled"], want["multiple_attempts.attempt_limit"], want["multiple_attempts.max_attempts"] = true, true, n
			}
		case "score_to_keep":
			want["multiple_attempts.score_to_keep"] = v
		case "build_on_last_attempt":
			want["multiple_attempts.build_on_last_attempt"] = v
		case "attempt_cooldown":
			n, _ := domain.QuizWholeNumber(v)
			want["multiple_attempts.cooling_period"] = n > 0
			if n > 0 {
				want["multiple_attempts.cooling_period_seconds"] = n * 60
			}
		case "time_limit_minutes":
			n, _ := domain.QuizWholeNumber(v)
			want["has_time_limit"] = n > 0
			if n > 0 {
				want["session_time_limit_in_seconds"] = n * 60
			}
		case "one_at_a_time":
			want["one_at_a_time_type"] = map[bool]string{true: "question", false: "none"}[v.(bool)]
		default: // shuffle_answers, shuffle_questions, allow_backtracking, calculator_type
			want[key] = v
		}
	}
	return want
}

// settingAt reads one quiz_settings value by path.
func settingAt(settings map[string]any, path string) (any, bool) {
	var cur any = settings
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = m[part]; !ok {
			return nil, false
		}
	}
	return cur, true
}

// sameSetting compares settings across JSON (float64) and YAML (int) numbers.
func sameSetting(a, b any) bool {
	x, okA := domain.QuizWholeNumber(a)
	y, okB := domain.QuizWholeNumber(b)
	if okA && okB {
		return x == y
	}
	return reflect.DeepEqual(a, b)
}

// quizSettingsPatch compares the requested settings with the pulled and live
// quiz_settings. A setting already at its requested value is skipped; one
// that moved in Canvas since the pull holds the whole settings change. The
// patch carries each changed top-level setting, with multiple_attempts sent
// whole (the live object with the changes laid over it).
func quizSettingsPatch(observed, live any, settings map[string]any) (map[string]any, string) {
	base, _ := observed.(map[string]any)
	now, ok := live.(map[string]any)
	if !ok {
		return nil, "Canvas did not return this quiz's settings; pull the quiz again."
	}
	if base == nil {
		return nil, "This draft was pulled before settings edits were supported; pull the quiz again and reapply the settings."
	}
	want := quizSettingsWant(settings)
	paths := make([]string, 0, len(want))
	for path := range want {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	patch := map[string]any{}
	for _, path := range paths {
		current, present := settingAt(now, path)
		if present && sameSetting(current, want[path]) {
			continue
		}
		old, wasPresent := settingAt(base, path)
		if present != wasPresent || !sameSetting(current, old) {
			return nil, fmt.Sprintf("quiz setting %s changed in Canvas since the pull; pull again and reapply this edit. The unsent draft is preserved.", path)
		}
		top, sub, nested := strings.Cut(path, ".")
		if !nested {
			patch[top] = want[path]
			continue
		}
		obj, _ := patch[top].(map[string]any)
		if obj == nil {
			obj = map[string]any{}
			if liveObj, ok := now[top].(map[string]any); ok {
				for k, v := range liveObj {
					obj[k] = v
				}
			}
			patch[top] = obj
		}
		obj[sub] = want[path]
	}
	// Later paths may share an object with skipped ones; lay every requested
	// value over it so the object sent is the full intended state.
	for _, path := range paths {
		if top, sub, nested := strings.Cut(path, "."); nested {
			if obj, ok := patch[top].(map[string]any); ok {
				obj[sub] = want[path]
			}
		}
	}
	return patch, ""
}

// quizSettingsLanded reports the requested settings the live quiz_settings do
// not show, by path.
func quizSettingsLanded(live any, settings map[string]any) []string {
	now, _ := live.(map[string]any)
	var missing []string
	for path, want := range quizSettingsWant(settings) {
		if got, ok := settingAt(now, path); !ok || !sameSetting(got, want) {
			missing = append(missing, path)
		}
	}
	sort.Strings(missing)
	return missing
}
