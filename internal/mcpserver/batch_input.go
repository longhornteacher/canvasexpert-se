package mcpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"canvasexpertse/internal/workspace"
)

func (s *Server) longBatchCommand(ctx context.Context, command string, input any) (TextOutput, error) {
	args, err := s.batchInputArgs(input)
	if err != nil {
		return TextOutput{}, err
	}
	return s.longCommand(ctx, append([]string{command}, args...)...)
}

// batchInputArgs stores a canonical input outside the command line so retries
// join the same long-running command.
func (s *Server) batchInputArgs(input any) ([]string, error) {
	data, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("encode batch input: %w", err)
	}
	dir, err := workspace.ConstrainPath(s.root, filepath.Join(".cse", "inputs"))
	if err != nil {
		return nil, err
	}
	unlock, err := workspace.LockLocalFile(s.root, dir)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("prepare batch inputs: %w", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read batch inputs: %w", err)
	}
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || len(name) != 69 || !strings.HasSuffix(name, ".json") {
			continue
		}
		if _, err := hex.DecodeString(name[:64]); err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("inspect batch input: %w", err)
		}
		if info.ModTime().Before(cutoff) {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				return nil, fmt.Errorf("remove old batch input: %w", err)
			}
		}
	}
	sum := sha256.Sum256(data)
	path := filepath.Join(dir, hex.EncodeToString(sum[:])+".json")
	if old, err := os.ReadFile(path); err == nil {
		if !bytes.Equal(old, data) {
			return nil, fmt.Errorf("saved batch input does not match its content hash")
		}
		return []string{"--input", path}, nil
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read saved batch input: %w", err)
	}
	f, err := os.CreateTemp(dir, ".input-*")
	if err != nil {
		return nil, fmt.Errorf("create batch input: %w", err)
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return nil, fmt.Errorf("write batch input: %w", err)
	}
	if err = f.Close(); err != nil {
		return nil, fmt.Errorf("close batch input: %w", err)
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return nil, fmt.Errorf("save batch input: %w", err)
	}
	return []string{"--input", path}, nil
}
