package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadBatchInput(t *testing.T) {
	type input struct {
		Course string `json:"course"`
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, []byte(`{"course":"TEST"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var got input
	preview, err := readBatchInput([]string{"--input", path, "--preview"}, strings.NewReader(""), &got)
	if err != nil || !preview || got.Course != "TEST" {
		t.Fatalf("file: preview=%v input=%+v err=%v", preview, got, err)
	}
	got = input{}
	preview, err = readBatchInput([]string{"--input", "-"}, strings.NewReader(`{"course":"OTHER"}`), &got)
	if err != nil || preview || got.Course != "OTHER" {
		t.Fatalf("stdin: preview=%v input=%+v err=%v", preview, got, err)
	}
	for _, args := range [][]string{{}, {"--input", "-", "extra"}} {
		if _, err := readBatchInput(args, strings.NewReader(`{}`), &got); err == nil {
			t.Fatalf("accepted invalid arguments: %v", args)
		}
	}
	if _, err := readBatchInput([]string{"--input", "-"}, strings.NewReader(`{} {}`), &got); err == nil {
		t.Fatal("accepted multiple JSON documents")
	}
}
