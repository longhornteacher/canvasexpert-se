package platform

import (
	"os"
	"path/filepath"
)

// LocalDir is the per-machine, unsynced folder for non-secret state such as the
// program link. LOCALAPPDATA never roams.
func LocalDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		var err error
		if base, err = os.UserConfigDir(); err != nil {
			return "", err
		}
	}
	return filepath.Join(base, "CanvasExpert-SE"), nil
}

// LinkProgram records where this machine's cse executable lives so the cse.cmd
// of a workspace without its own engine folder can find it.
func LinkProgram() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if exe, err = filepath.Abs(exe); err != nil {
		return "", err
	}
	dir, err := LocalDir()
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err = os.WriteFile(filepath.Join(dir, "program.txt"), []byte(exe+"\r\n"), 0o600); err != nil {
		return "", err
	}
	return exe, nil
}

// BundledEngineDir is where the single-folder package keeps the Engine inside
// the workspace.
const BundledEngineDir = "engine"

