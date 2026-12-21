package daemon

import (
	"reflect"
	"strings"
	"testing"
)

func TestUnit(t *testing.T) {
	got, err := formatUnit(Spec{
		Binary:   "/home/me/my bin/100%/$x/todomux",
		Args:     []string{"serve", "--listen", "[::1]:8636", "--config", `/home/me/it's "50%" of $HOME\/config.json`},
		DataHome: "/home/me/%h data",
	})
	if err != nil {
		t.Fatal(err)
	}
	// The path of the program is the one place systemd leaves a $ alone.
	want := `# Written by todomux serve install, which overwrites changes made here.
# To keep your own, use: systemctl --user edit todomux
[Unit]
Description=todomux server
Documentation=https://github.com/dsrosen6/todomux
StartLimitIntervalSec=0

[Service]
Type=notify
ExecStart="/home/me/my bin/100%%/$x/todomux" serve --listen "[::1]:8636" --config "/home/me/it's \"50%%\" of $$HOME\\/config.json"
Environment="XDG_DATA_HOME=/home/me/%%h data"
UnsetEnvironment=TODOMUX_DB TODOMUX_TOKEN
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
`
	if got != want {
		t.Errorf("unit =\n%s\nwant\n%s", got, want)
	}
}

func TestUnitRoundTrip(t *testing.T) {
	for _, path := range []string{"/plain/a.json", "/a b", "/100%", "/%h", "/$HOME/$$", `/q"uote'`, `/back\slash\n`, "/é ü", "/a;b#c", "/tab-less "} {
		want := Spec{
			Binary:   "/bin 1%/$x/todomux",
			Args:     []string{"serve", "--config", path, "--db", path, ""},
			DataHome: path,
		}
		unit, err := formatUnit(want)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if got, err := parseUnit(unit); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("read back %+v, %v; want %+v", got, err, want)
		}
	}
}

func TestUnitRefuses(t *testing.T) {
	for _, tt := range []struct {
		name string
		s    Spec
	}{
		{"relative binary", Spec{Binary: "todomux"}},
		{"quote in binary", Spec{Binary: `/it's/todomux`}},
		{"new line", Spec{Binary: "/todomux", Args: []string{"serve", "--db", "/a\nExecStop=/evil"}}},
		{"not UTF-8", Spec{Binary: "/todomux", DataHome: "/\xff"}},
	} {
		if unit, err := formatUnit(tt.s); err == nil {
			t.Errorf("%s: no error, unit\n%s", tt.name, unit)
		}
	}
}

func TestParseEditedUnit(t *testing.T) {
	for _, tt := range []struct{ name, unit, want string }{
		{"specifier", "ExecStart=/todomux serve --config %h/c.json", "can't read"},
		{"open quote", `ExecStart=/todomux serve "--config`, "isn't closed"},
		{"something else", "ExecStart=/bin/true", "doesn't run `todomux serve`"},
		{"nothing", "", "doesn't run `todomux serve`"},
	} {
		if _, err := parseUnit(tt.unit); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error = %v, want %q in it", tt.name, err, tt.want)
		}
	}
}
