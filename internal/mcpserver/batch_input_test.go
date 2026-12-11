package mcpserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestBatchInputArgsAreStableAndPrivate(t *testing.T) {
	s := &Server{root: t.TempDir()}
	input := struct {
		Course  string `json:"course"`
		Preview bool   `json:"preview,omitempty"`
	}{Course: "TEST"}
	first, err := s.batchInputArgs(input)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.batchInputArgs(input)
	if err != nil || !reflect.DeepEqual(first, again) {
		t.Fatalf("same input did not reuse arguments: %v %v", again, err)
	}
	data, err := os.ReadFile(first[1])
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(input)
	if err != nil || string(data) != string(want) || first[0] != "--input" {
		t.Fatalf("saved input mismatch: %v", err)
	}
	input.Preview = true
	preview, err := s.batchInputArgs(input)
	if err != nil || preview[1] == first[1] {
		t.Fatalf("preview must have distinct arguments: %v %v", preview, err)
	}
	if filepath.Dir(first[1]) != filepath.Join(s.root, ".cse", "inputs") {
		t.Fatalf("input outside private directory: %s", first[1])
	}
}

func TestBatchInputConcurrentCallsReuseCompleteFile(t *testing.T) {
	s := &Server{root: t.TempDir()}
	const callers = 8
	args := make([][]string, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range args {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			args[i], errs[i] = s.batchInputArgs(struct{ Text string }{"same"})
		}(i)
	}
	wg.Wait()
	for i := range args {
		if errs[i] != nil || !reflect.DeepEqual(args[0], args[i]) {
			t.Fatalf("caller %d: args=%v err=%v", i, args[i], errs[i])
		}
	}
	b, err := os.ReadFile(args[0][1])
	if err != nil || string(b) != `{"Text":"same"}` {
		t.Fatalf("incomplete input: %q, %v", b, err)
	}
}

func TestBatchInputRemovesExpiredFiles(t *testing.T) {
	s := &Server{root: t.TempDir()}
	old, err := s.batchInputArgs(struct{ Value int }{1})
	if err != nil {
		t.Fatal(err)
	}
	earlier := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(old[1], earlier, earlier); err != nil {
		t.Fatal(err)
	}
	if _, err := s.batchInputArgs(struct{ Value int }{2}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old[1]); !os.IsNotExist(err) {
		t.Fatalf("expired input remains: %v", err)
	}
}
