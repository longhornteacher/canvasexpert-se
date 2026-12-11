package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateRecognisesQuizForgeByContent(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "context"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "context", "courses.md"), []byte("---\nschema: 1\ninstance: https://canvas.example\ncourses: []\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "quiz.json")
	content := `{"title":"Synthetic","items":[{"id":"q1","type":"ESSAY","prompt":"Explain your reasoning.","points":5}]}`
	validate := func(text string) (int, string) {
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		var out, progress bytes.Buffer
		code := run(context.Background(), []string{"--workspace", root, "validate", "quiz.json"}, &out, &progress)
		return code, out.String() + progress.String()
	}
	if code, out := validate(content); code != 0 || !strings.Contains(out, "Valid QuizForge quiz: quiz.json") || !strings.Contains(out, "Items: 1") {
		t.Fatalf("valid quiz: %d %s", code, out)
	}
	if code, out := validate(strings.Replace(content, `"title":"Synthetic"`, `"title":"Synthetic","metadata":{"canvas":{"allowed_atempts":2}}`, 1)); code == 0 || !strings.Contains(out, "allowed_atempts") {
		t.Fatalf("setting typo passed: %d %s", code, out)
	}
	if code, out := validate(strings.Replace(content, `"points":5`, `"points":5,"guessed_key":true`, 1)); code != 0 || !strings.Contains(out, "Warning:") || !strings.Contains(out, "guessed_key") {
		t.Fatalf("unknown item key warning missing: %d %s", code, out)
	}
	if code, _ := validate(`{"title":"Invalid","items":[]}`); code == 0 {
		t.Fatal("accepted quiz without items")
	}
}

func TestPullDispatchChecksTargetsAndGroup(t *testing.T) {
	cmd, args, err := pullDispatch([]string{"page", "ELA7", "my-page", "--group", "4"})
	if err != nil || cmd != "pull:page" || strings.Join(args, " ") != "ELA7 my-page --group 4" {
		t.Fatalf("%q %v %v", cmd, args, err)
	}
	for _, bad := range [][]string{
		{"rubric", "ELA7", "0"},
		{"group_set", "ELA7", "x"},
		{"quiz", "ELA7", "5", "--group", "2"},
		{"page", "ELA7", "p", "--group", "-1"},
		{"nope", "ELA7", "1"},
		{"page", "ELA7"},
	} {
		if _, _, err := pullDispatch(bad); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
}
