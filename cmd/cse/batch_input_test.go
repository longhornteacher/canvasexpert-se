package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrintDirectReportExitsForIncompleteRows(t *testing.T) {
	for _, status := range []string{"changed", "held", "uncertain"} {
		t.Run(status, func(t *testing.T) {
			report := struct {
				Counts map[string]int `json:"counts"`
			}{Counts: map[string]int{status: 1}}
			var out bytes.Buffer
			code := printDirectReport(&out, report, report.Counts)
			want := 0
			if status != "changed" {
				want = 3
			}
			var decoded struct {
				Counts map[string]int `json:"counts"`
			}
			if code != want || json.Unmarshal(out.Bytes(), &decoded) != nil || decoded.Counts[status] != 1 {
				t.Fatalf("code=%d output=%q", code, out.String())
			}
		})
	}
}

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
