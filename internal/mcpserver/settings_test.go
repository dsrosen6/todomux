package mcpserver_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/mcpserver"
)

// memorySettings stand in for the config file, whose rules are tested in
// package cli.
type memorySettings struct {
	list    []mcpserver.Setting
	ignored []string
	problem error
	saved   []string
}

func newSettings() *memorySettings {
	return &memorySettings{list: []mcpserver.Setting{
		{Key: "week_start", Name: "Week starts on", Value: "monday", Values: []any{"monday", "sunday"}, SetBy: "TODOMUX_WEEK_START"},
		{Key: "mouse", Name: "Mouse", Value: true, Values: []any{true, false}},
		{Key: "date_format", Name: "Date format", Value: "iso", Values: []any{"iso", "us", "eu"}},
		{Key: "done_linger", Name: "Checked tasks linger (seconds)", Value: 45, Values: []any{0, 1, 2}},
	}}
}

func (m *memorySettings) List() ([]mcpserver.Setting, []string, error) {
	return slices.Clone(m.list), m.ignored, m.problem
}

func (m *memorySettings) Set(key, value string) error {
	i := slices.IndexFunc(m.list, func(s mcpserver.Setting) bool { return s.Key == key })
	st := &m.list[i]
	j := slices.IndexFunc(st.Values, func(v any) bool { return fmt.Sprint(v) == value })
	switch {
	case st.SetBy != "":
		return fmt.Errorf("%s is set by %s", key, st.SetBy)
	case j < 0:
		return fmt.Errorf("%s: no %s", key, value)
	}
	st.Value = st.Values[j]
	m.saved = append(m.saved, key+"="+value)
	return nil
}

func TestSettings(t *testing.T) {
	m := newSettings()
	a := connectWith(t, localService(t), "", m)
	listed := a.ask("list_settings", nil)
	wantJSON(t, "listed", listed, object{"settings": []object{
		{"setting": "week_start", "name": "Week starts on", "value": "monday", "values": []any{"monday", "sunday"}, "set_by": "TODOMUX_WEEK_START"},
		{"setting": "mouse", "name": "Mouse", "value": true, "values": []any{true, false}},
		{"setting": "date_format", "name": "Date format", "value": "iso", "values": []any{"iso", "us", "eu"}},
		{"setting": "done_linger", "name": "Checked tasks linger (seconds)", "value": 45, "values": []any{0, 1, 2}},
	}})

	// What was listed can be sent back, and changes nothing.
	for _, r := range list(a.ask("edit_settings", listed), "edited") {
		if r["unchanged"] != true {
			t.Errorf("sent back = %v, want it unchanged", r)
		}
	}
	if len(m.saved) > 0 {
		t.Errorf("sending the list back saved %q", m.saved)
	}

	got := a.ask("edit_settings", object{"settings": []object{
		{"setting": "mouse", "value": false},
		{"setting": "date format", "value": "us"},
		{"setting": "DONE_LINGER", "value": 1},
		{"setting": "week_start", "value": "sunday"},
		{"setting": "date_format", "value": "long"},
		{"setting": "token", "value": "x"},
	}})
	wantJSON(t, "edited", got["edited"], []object{
		{"setting": "mouse", "name": "Mouse", "value": false},
		{"setting": "date_format", "name": "Date format", "value": "us"},
		{"setting": "done_linger", "name": "Checked tasks linger (seconds)", "value": 1},
	})
	wantJSON(t, "failed", got["failed"], []object{
		{"item": "week_start", "error": "week_start is set by TODOMUX_WEEK_START"},
		{"item": "date_format", "error": "date_format: no long"},
		{"item": "token", "error": `there is no setting you can change called "token"; there is "week_start", "mouse", "date_format", "done_linger"`},
	})
	if want := []string{"mouse=false", "date_format=us", "done_linger=1"}; !slices.Equal(m.saved, want) {
		t.Errorf("saved %q, want %q", m.saved, want)
	}
	a.fails("edit_settings", object{"settings": []object{{"setting": "mouse", "value": nil}}}, "value")
	a.fails("edit_settings", object{"settings": []object{}}, "settings")
}

// TestSettingsWithProblem shows that an assistant hears of a config file
// that can't be used, and can put it right.
func TestSettingsWithProblem(t *testing.T) {
	m := newSettings()
	m.problem = errors.New("config file /x: date_format is odd")
	a := connectWith(t, localService(t), "", m)
	for _, r := range []object{
		a.ask("list_settings", nil),
		a.ask("edit_settings", object{"settings": []object{{"setting": "date_format", "value": "iso"}}}),
	} {
		if note, _ := r["note"].(string); note == "" || len(list(r, "settings"))+len(list(r, "edited")) == 0 {
			t.Errorf("reply = %v, want a note of the problem", r)
		}
	}
	// The value in use is written all the same: the file may have another.
	if want := []string{"date_format=iso"}; !slices.Equal(m.saved, want) {
		t.Errorf("saved %q, want %q", m.saved, want)
	}
}

// TestSettingsWithIgnoredLines shows that an assistant hears what todomux
// ignores, without being told that it won't start, and that the value used
// instead can be saved in place of the bad one.
func TestSettingsWithIgnoredLines(t *testing.T) {
	m := newSettings()
	m.ignored = []string{`date_format: "long" isn't valid, using iso`, "colour: not a setting todomux knows"}
	m.list[2].Ignored = true
	a := connectWith(t, localService(t), "", m)
	listed := a.ask("list_settings", nil)
	edited := a.ask("edit_settings", object{"settings": []object{{"setting": "date_format", "value": "iso"}, {"setting": "mouse", "value": true}}})
	for _, r := range []object{listed, edited} {
		note, _ := r["note"].(string)
		if strings.Contains(note, "won't start") || !strings.Contains(note, m.ignored[0]) || !strings.Contains(note, m.ignored[1]) {
			t.Errorf("note = %q, want both problems and that todomux works", note)
		}
	}
	if got := list(listed, "settings"); len(got) != len(m.list) {
		t.Errorf("settings = %v, want them all", got)
	}
	// The other setting's value is in the file already, so it isn't written.
	if want := []string{"date_format=iso"}; !slices.Equal(m.saved, want) {
		t.Errorf("saved %q, want %q", m.saved, want)
	}
}

func TestNoSettings(t *testing.T) {
	a := connect(t, localService(t), "")
	a.fails("list_settings", nil, "no settings here")
	a.fails("edit_settings", object{"settings": []object{{"setting": "mouse", "value": false}}}, "no settings here")
}
