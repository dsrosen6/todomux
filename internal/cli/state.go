package cli

import (
	"encoding/json"
	"fmt"
	"os"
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
	if err := writeFileAtomic(path, append(b, '\n'), false, nil); err != nil {
		return fmt.Errorf("state file %s: %w", path, err)
	}
	return nil
}
