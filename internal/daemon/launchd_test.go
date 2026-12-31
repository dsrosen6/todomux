package daemon

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestPlist(t *testing.T) {
	got, err := formatPlist(Spec{
		Binary:   "/Users/me/my bin/todomux",
		Args:     []string{"serve", "--config", "/Users/me/a&b.json"},
		DataHome: "/Users/me/.local/share",
	}, "/Users/me/Library/Logs/todomux.log")
	if err != nil {
		t.Fatal(err)
	}
	want := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<!-- Written by todomux serve install, which overwrites changes made here. -->
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>com.github.dsrosen6.todomux</string>
	<key>ProgramArguments</key>
	<array>
		<string>/Users/me/my bin/todomux</string>
		<string>serve</string>
		<string>--config</string>
		<string>/Users/me/a&amp;b.json</string>
	</array>
	<key>EnvironmentVariables</key>
	<dict>
		<key>TODOMUX_SERVICE</key>
		<string>launchd</string>
		<key>XDG_DATA_HOME</key>
		<string>/Users/me/.local/share</string>
	</dict>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<dict>
		<key>SuccessfulExit</key>
		<false/>
	</dict>
	<key>ThrottleInterval</key>
	<integer>5</integer>
	<key>ExitTimeOut</key>
	<integer>30</integer>
	<key>StandardOutPath</key>
	<string>/Users/me/Library/Logs/todomux.log</string>
	<key>StandardErrorPath</key>
	<string>/Users/me/Library/Logs/todomux.log</string>
</dict>
</plist>
`
	if got != want {
		t.Errorf("plist =\n%s\nwant\n%s", got, want)
	}
}

func TestPlistRoundTrip(t *testing.T) {
	for _, v := range []string{"/plain", "/a b", " /ends in a space ", `/"double" and 'single'`, "/a&b", "/&amp;", "/<string>", "/a>b", "]]>", "/é ü 日本 😀", "/$HOME/~", ""} {
		want := Spec{Binary: "/bin" + v + "/todomux", Args: []string{"serve", "--config", v, "--db", v}, DataHome: v}
		plist, err := formatPlist(want, "/log")
		if err != nil {
			t.Errorf("%q: %v", v, err)
			continue
		}
		if got, err := parsePlist([]byte(plist)); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("read back %+v, %v; want %+v", got, err, want)
		}
	}
}

func TestPlistRefuses(t *testing.T) {
	for _, s := range []Spec{
		{Binary: "todomux"},
		{Binary: "/todomux", Args: []string{"serve", "--db", "/a\nb"}},
		{Binary: "/todomux", DataHome: "/\xff"},
		{Binary: "/todomux", DataHome: "/\uffff"},
	} {
		if plist, err := formatPlist(s, "/log"); err == nil {
			t.Errorf("%+v: no error, plist\n%s", s, plist)
		}
	}
	for _, text := range []string{"", "<plist>", "<plist/>", "<plist><dict/></plist>",
		"<plist><dict><key>ProgramArguments</key><array><string>/bin/true</string></array></dict></plist>"} {
		if s, err := parsePlist([]byte(text)); err == nil {
			t.Errorf("parsePlist(%q) = %+v, want an error", text, s)
		}
	}
}

func TestListener(t *testing.T) {
	const all, one, six = "p10\nf7\nn*:8636\n", "p20\nf7\nn127.0.0.1:8636\n", "p30\nf7\nn[::1]:8636\n"
	for _, tt := range []struct {
		name, out, addr string
		want            int
	}{
		{"nothing", "", "127.0.0.1:8636", 0},
		{"on every address", all, "127.0.0.1:8636", 10},
		{"one address goes first", all + one, "127.0.0.1:8636", 20},
		{"in any order", one + all, "127.0.0.1:8636", 20},
		{"another address", six + all, "127.0.0.1:8636", 10},
		{"only another address", six, "127.0.0.1:8636", 0},
		{"IPv6", six + one, "[::1]:8636", 30},
		{"a name, its own first", one + "p99\nf7\nn192.168.1.5:8636\n", "nas:8636", 99},
	} {
		if got := listener(tt.out, tt.addr, 99); got != tt.want {
			t.Errorf("%s: listener = %d, want %d", tt.name, got, tt.want)
		}
	}
}

func TestParseElapsed(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"00:07":       7 * time.Second,
		"02:03:04":    2*time.Hour + 3*time.Minute + 4*time.Second,
		"12-01:00:00": 12*24*time.Hour + time.Hour,
	} {
		if got, err := parseElapsed(in); err != nil || got != want {
			t.Errorf("parseElapsed(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "7", "a:b", "x-00:01"} {
		if got, err := parseElapsed(in); err == nil {
			t.Errorf("parseElapsed(%q) = %v, want an error", in, got)
		}
	}
}

func TestWithoutSession(t *testing.T) {
	env := map[string]string{"HOME": "/h", "TODOMUX_DB": "db", "TODOMUX_TOKEN": "t"}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	if v, _ := WithoutSession(lookup)("TODOMUX_DB"); v != "db" {
		t.Errorf("by hand, TODOMUX_DB = %q, want it left", v)
	}
	env["TODOMUX_SERVICE"] = "launchd"
	for k, want := range map[string]bool{"HOME": true, "TODOMUX_DB": false, "TODOMUX_TOKEN": false} {
		if _, ok := WithoutSession(lookup)(k); ok != want {
			t.Errorf("as the service, %s is set: %v, want %v", k, ok, want)
		}
	}
}

// TestLaunchdStopStuck gives up on a service that launchd can't get rid of,
// without starting or deleting anything.
func TestLaunchdStopStuck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &Host{UID: 501, Run: func(_ context.Context, c Command) ([]byte, error) {
			switch c.Args[0] {
			case "print":
				return []byte("x = {\n\tpid = 7\n}\n"), nil
			case "bootout":
				return nil, errors.New("Boot-out failed: 36: Operation now in progress")
			}
			t.Errorf("ran %v", c)
			return nil, nil
		}}
		if err := NewLaunchd(h, t.TempDir()).Restart(t.Context()); err == nil || !strings.Contains(err.Error(), "stopping the service: Boot-out failed: 36") {
			t.Errorf("Restart = %v", err)
		}
	})
}

// TestReplacedCantTell is about a Mac that doesn't say what a process runs.
func TestReplacedCantTell(t *testing.T) {
	path := writeFile(t, t.TempDir()+"/todomux", "x")
	h := &Host{OS: "darwin", Run: func(_ context.Context, c Command) ([]byte, error) {
		if c.Name == lsof {
			return []byte("p7\n"), nil
		}
		return []byte("12\n"), nil
	}}
	if got, err := h.Replaced(t.Context(), 7, path); err == nil {
		t.Errorf("Replaced = %v, want an error", got)
	}
}
