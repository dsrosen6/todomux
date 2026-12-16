package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// state is the client state kept between runs in the state file. It is
// written by todomux, never by the user.
type state struct {
	// LastCanvas is the name of the canvas open last.
	LastCanvas string `json:"last_canvas,omitempty"`
}

// readState reads the state file. State is only a convenience, so a
// missing, unreadable or damaged file reads as empty state; the next
// write replaces it.
func readState(path string) state {
	var s state
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	return s
}

// updateState applies change to the state file, creating it and its
// directory if needed. The file is replaced atomically.
func updateState(path string, change func(*state)) error {
	s := readState(path)
	change(&s)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("state file %s: %w", path, err)
	}
	f, err := os.CreateTemp(dir, ".state-*.json")
	if err != nil {
		return fmt.Errorf("state file %s: %w", path, err)
	}
	defer os.Remove(f.Name()) // fails harmlessly once renamed
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return fmt.Errorf("state file %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("state file %s: %w", path, err)
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return fmt.Errorf("state file %s: %w", path, err)
	}
	return nil
}
