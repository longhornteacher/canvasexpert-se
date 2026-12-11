package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"canvasexpertse/internal/platform"
)

func TestRetireTeammateKeys(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "context", "team.md")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	data := "---\nschema: 1\nteammates:\n  - name: Ms. Turner\n    label: turner\n    canvas_user_id: 17\n    email: teacher@example.test\n    key_expires: 2027-06-01\n  - name: Mr. Diaz\n    canvas_user_id: 18\n---\nNotes remain here.\n"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	keys := map[int64]bool{17: true}
	load := func(id int64) (platform.Credential, error) {
		if !keys[id] {
			return platform.Credential{}, platform.ErrNoCredential
		}
		return platform.Credential{Token: "fixture"}, nil
	}
	remove := func(id int64) error {
		delete(keys, id)
		return nil
	}
	names, err := retireTeammateKeys(root, load, remove)
	if err != nil || !reflect.DeepEqual(names, []string{"Ms. Turner"}) {
		t.Fatalf("names = %v, err = %v", names, err)
	}
	names, err = retireTeammateKeys(root, load, remove)
	if err != nil || len(names) != 0 {
		t.Fatalf("repeat names = %v, err = %v", names, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != data {
		t.Fatalf("team file changed: %v", err)
	}
}

func TestRetireTeammateKeysMissingFileAndErrors(t *testing.T) {
	root := t.TempDir()
	load := func(int64) (platform.Credential, error) { return platform.Credential{}, errors.New("read failed") }
	remove := func(int64) error { t.Fatal("unexpected delete"); return nil }
	names, err := retireTeammateKeys(root, load, remove)
	if err != nil || len(names) != 0 {
		t.Fatalf("missing file: names = %v, err = %v", names, err)
	}

	if err := os.MkdirAll(filepath.Join(root, "context"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "context", "team.md"), []byte("---\nschema: 1\nteammates:\n  - name: Teacher\n    canvas_user_id: 1\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := retireTeammateKeys(root, load, remove); err == nil {
		t.Fatal("expected credential read error")
	}
}

func TestRetireTeammateKeysUsesSharedTeamFile(t *testing.T) {
	root, shared := makeRulesInstall(t), t.TempDir()
	if _, err := SetRulesLocation(root, shared, nil, ""); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(shared, "context", "team.md")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("---\nschema: 1\nteammates:\n  - name: Teacher\n    canvas_user_id: 7\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	load := func(id int64) (platform.Credential, error) {
		if id != 7 {
			t.Fatalf("loaded unexpected ID %d", id)
		}
		return platform.Credential{}, nil
	}
	removed := false
	names, err := retireTeammateKeys(root, load, func(id int64) error {
		removed = id == 7
		return nil
	})
	if err != nil || !removed || !reflect.DeepEqual(names, []string{"Teacher"}) {
		t.Fatalf("names = %v, removed = %v, err = %v", names, removed, err)
	}
}
