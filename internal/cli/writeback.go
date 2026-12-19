package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// setConfigKey sets one top-level key in the JSON config file at path,
// keeping every other key, and their order, as they are. A missing file is
// created holding only that key. The file is replaced atomically, so a
// failed write leaves it untouched.
//
// This is deliberately not viper's WriteConfig, which writes out the
// merged state and would bake defaults, env vars and flags into the file.
func setConfigKey(path, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("config file %s: %w", path, err)
	}
	return editConfig(path, func(entries []jsonEntry) ([]jsonEntry, bool) { return setEntry(entries, key, raw), true })
}

// removeConfigKey removes one top-level key from the JSON config file at
// path, as setConfigKey sets one. A file without it, or no file, is left
// alone.
func removeConfigKey(path, key string) error {
	return editConfig(path, func(entries []jsonEntry) ([]jsonEntry, bool) {
		n := len(entries)
		entries = slices.DeleteFunc(entries, func(e jsonEntry) bool { return strings.EqualFold(e.key, key) })
		return entries, len(entries) < n
	})
}

// editConfig replaces the config file at path with what edit makes of its
// members, if edit says there is something to write.
func editConfig(path string, edit func([]jsonEntry) ([]jsonEntry, bool)) error {
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("config file %s: %w", path, err)
	}
	var entries []jsonEntry
	if len(bytes.TrimSpace(b)) > 0 {
		if entries, err = readObject(b); err != nil {
			return fmt.Errorf("config file %s: %w", path, err)
		}
	}
	entries, ok := edit(entries)
	if !ok {
		return nil
	}

	out, err := writeObject(entries)
	if err != nil {
		return fmt.Errorf("config file %s: %w", path, err)
	}
	if err := writeFileAtomic(path, out, hasSecret(entries)); err != nil {
		return fmt.Errorf("config file %s: %w", path, err)
	}
	return nil
}

// hasSecret reports whether a config file's entries include a [Secret]
// that is set.
func hasSecret(entries []jsonEntry) bool {
	return slices.ContainsFunc(entries, func(e jsonEntry) bool {
		s, ok := lookupSetting(strings.ToLower(e.key)) // as viper reads keys
		return ok && s.secret && string(e.value) != `""`
	})
}

// makePrivate leaves the config file at path to its owner alone.
func makePrivate(path string) error {
	info, err := os.Stat(path)
	if err == nil && info.Mode().Perm()&^ownerOnly != 0 {
		err = os.Chmod(path, info.Mode().Perm()&ownerOnly)
	}
	if err != nil {
		return fmt.Errorf("config file %s: %w", path, err)
	}
	return nil
}

// ownerOnly are the permissions a file holding a secret may have.
const ownerOnly fs.FileMode = 0o600

// jsonEntry is one member of a JSON object, its value kept as written.
type jsonEntry struct {
	key   string
	value json.RawMessage
}

// readObject reads a JSON object's members in order.
func readObject(b []byte) ([]jsonEntry, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	if tok, err := dec.Token(); err != nil {
		return nil, err
	} else if tok != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	var entries []jsonEntry
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := tok.(string) // object keys are always strings
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		entries = append(entries, jsonEntry{key, value})
	}
	if _, err := dec.Token(); err != nil { // the closing brace
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("unexpected data after the JSON object")
	}
	return entries, nil
}

// setEntry replaces key's value, whatever the case it is written in, as
// viper ignores that, or adds key at the end.
func setEntry(entries []jsonEntry, key string, value json.RawMessage) []jsonEntry {
	for i, e := range entries {
		if strings.EqualFold(e.key, key) {
			entries[i].value = value
			return entries
		}
	}
	return append(entries, jsonEntry{key, value})
}

// writeObject writes members as an indented JSON object.
func writeObject(entries []jsonEntry) ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, e := range entries {
		if i > 0 {
			b.WriteByte(',')
		}
		k, err := json.Marshal(e.key)
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(e.value)
	}
	b.WriteByte('}')
	var out bytes.Buffer
	if err := json.Indent(&out, b.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// writeFileAtomic replaces the file at path with data: it writes a
// temporary file beside it and renames it into place, so readers see the
// old file or the new one, never part of one. Missing directories are
// created. An existing file keeps its permissions, less everyone else's if
// the new one is private. The temporary file is its owner's alone until it
// is complete, so a private file is never readable by others.
func writeFileAtomic(path string, data []byte, private bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	perm := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	if private {
		perm &= ownerOnly
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // fails harmlessly once renamed
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
