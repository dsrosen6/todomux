package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// Settings are the client settings of the machine the server runs on: those
// in the app's Settings menu, under the same rules.
type Settings interface {
	// List returns the settings as they are now, in the menu's order, and
	// what is ignored of the config file and the environment, if anything,
	// each in a line. An error is why none of the file can be used; the
	// settings returned are then the last good ones.
	List() (all []Setting, ignored []string, err error)
	// Set saves value, as one of the setting's values reads, in the
	// config file. The setting doesn't change if saving fails.
	Set(key, value string) error
}

// A Setting is one client setting.
type Setting struct {
	// Key is its name in the config file, and Name the menu's.
	Key, Name string
	// Value is a string, a bool or an int, and Values are those it may be
	// set to.
	Value  any
	Values []any
	// SetBy names the environment variable or flag that sets it, and
	// that only the user can change.
	SetBy string
	// Ignored is set when it was given another value, which can't be used:
	// Value is then what is used instead.
	Ignored bool
}

func (s *server) addSettingTools() {
	addTool(s, tool{
		name: "list_settings", title: "List settings", effect: reads,
		description: "Lists the settings of todomux on this machine, those in its Settings menu, such as the day the week starts on, how dates are shown, the color theme, and how tables and big numbers are drawn: " +
			"each with its value and the values it can have. One with set_by is set outside the config file, by the environment variable or flag named, and only the user can change it there. " +
			"Other machines have their own settings. How a single view looks is the view's: list_views.",
	}, s.listSettings)
	addTool(s, tool{
		name: "edit_settings", title: "Edit settings", effect: replaces,
		description: `Changes settings of todomux on this machine, in its config file. An app open there follows within a second or two. ` +
			`Example: {"settings":[{"setting":"date_format","value":"us"},{"setting":"mouse","value":false}]}. list_settings gives the settings and the values each can have. ` +
			`Key bindings, the user's own colors on top of a theme, and the server todomux uses, aren't settings you can change. ` + severalNote,
		refine: func(sc *jsonschema.Schema) {
			several(sc.Properties["settings"]).Items.Properties["value"] = &jsonschema.Schema{
				Types: []string{"string", "boolean", "integer"}, Description: "the new value, one of those list_settings gives for it",
			}
		},
	}, s.editSettings)
}

// A settingResult is a setting as tools give it, which a [settingEdit]
// takes back.
type settingResult struct {
	Setting   string `json:"setting"`
	Name      string `json:"name"`
	Value     any    `json:"value"`
	Values    []any  `json:"values,omitempty"`
	SetBy     string `json:"set_by,omitzero"`
	Unchanged bool   `json:"unchanged,omitzero"`
}

// settings returns the settings as they are now, what is wrong with the
// config file, if anything, in words for the assistant, and whether none of
// the file can be used for that.
func (s *server) settings() (all []Setting, problem string, broken bool, err error) {
	if s.opts.Settings == nil {
		return nil, "", false, errors.New("there are no settings here")
	}
	all, ignored, bad := s.opts.Settings.List()
	switch {
	case bad != nil:
		problem = fmt.Sprintf("Something is wrong with the config file, so an open app goes on with the settings it had, and todomux won't start until the user has put it right: %v", bad)
	case len(ignored) > 0:
		problem = "todomux works, but ignores what it can't use in its config file or an environment variable, as the app tells the user when it starts: " + strings.Join(ignored, "; ")
	}
	return all, problem, bad != nil, nil
}

func (s *server) listSettings(context.Context, noArgs) (any, error) {
	all, problem, _, err := s.settings()
	if err != nil {
		return nil, err
	}
	out := make([]settingResult, len(all))
	for i, st := range all {
		out[i] = settingResult{Setting: st.Key, Name: st.Name, Value: st.Value, Values: st.Values, SetBy: st.SetBy}
	}
	return struct {
		Settings []settingResult `json:"settings"`
		Note     string          `json:"note,omitzero"`
	}{out, problem}, nil
}

type settingEdit struct {
	Setting string `json:"setting" jsonschema:"which setting, as list_settings gives it"`
	Value   any    `json:"value"`

	// What else list_settings gives.
	Name   string `json:"name,omitzero" jsonschema:"as list_settings gives it; not needed"`
	Values []any  `json:"values,omitzero" jsonschema:"as list_settings gives them; not needed"`
	SetBy  string `json:"set_by,omitzero" jsonschema:"as list_settings gives it; not needed"`
}

type editSettingsArgs struct {
	Settings []settingEdit `json:"settings"`
}

func (s *server) editSettings(ctx context.Context, in editSettingsArgs) (any, error) {
	if _, _, _, err := s.settings(); err != nil {
		return nil, err
	}
	b, err := each(ctx, "edited", in.Settings, func(e settingEdit) any { return e.Setting }, func(e settingEdit) (any, error) {
		all, _, broken, err := s.settings()
		if err != nil {
			return nil, err
		}
		st, err := settingCalled(e.Setting, all)
		if err != nil {
			return nil, err
		}
		// The file may hold another value than the one in use, and this may
		// be what puts it right.
		value := fmt.Sprint(e.Value)
		out := settingResult{Setting: st.Key, Name: st.Name, Value: st.Value}
		if value == fmt.Sprint(st.Value) && !broken && !st.Ignored {
			out.Unchanged = true
			return out, nil
		}
		if err := s.opts.Settings.Set(st.Key, value); err != nil {
			return nil, err
		}
		for _, v := range st.Values {
			if fmt.Sprint(v) == value {
				out.Value = v
			}
		}
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	if _, problem, _, _ := s.settings(); problem != "" {
		b.warn(problem)
	}
	return b, nil
}

// settingCalled returns the setting called name, in the config file or in
// the menu.
func settingCalled(name string, all []Setting) (Setting, error) {
	for _, st := range all {
		if strings.EqualFold(strings.TrimSpace(name), st.Name) {
			return st, nil
		}
	}
	return byName("setting", " you can change", name, all, func(st Setting) string { return st.Key })
}
