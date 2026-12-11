package workspace

import (
	"errors"
	"fmt"
	"os"

	"canvasexpertse/internal/platform"
	"gopkg.in/yaml.v3"
)

// RetireTeammateKeys removes legacy teammate credentials from this PC only.
// Remove this migration and its platform helpers in a later major release.
func RetireTeammateKeys(root string) ([]string, error) {
	return retireTeammateKeys(root, platform.LoadTeammateCredential, platform.DeleteTeammateCredential)
}

func retireTeammateKeys(root string, load func(int64) (platform.Credential, error), deleteKey func(int64) error) ([]string, error) {
	path, err := ResolveTeacherPath(root, "context/team.md")
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	header, _, _, err := documentHeader(data)
	if err != nil {
		return nil, err
	}
	var team struct {
		Teammates []struct {
			Name         string `yaml:"name"`
			CanvasUserID int64  `yaml:"canvas_user_id"`
		} `yaml:"teammates"`
	}
	if err := yaml.Unmarshal(header, &team); err != nil {
		return nil, err
	}
	var deleted []string
	for _, teammate := range team.Teammates {
		_, err := load(teammate.CanvasUserID)
		if errors.Is(err, platform.ErrNoCredential) {
			continue
		}
		if err != nil {
			return deleted, fmt.Errorf("read saved teammate key: %w", err)
		}
		if err := deleteKey(teammate.CanvasUserID); err != nil {
			return deleted, fmt.Errorf("delete saved teammate key: %w", err)
		}
		deleted = append(deleted, teammate.Name)
	}
	return deleted, nil
}
