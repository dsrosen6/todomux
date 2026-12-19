package httpclient

import (
	"os"
	"path/filepath"
	"testing"
)

func TestZoneNamed(t *testing.T) {
	dir := t.TempDir()
	// link makes a link called name to target.
	link := func(name, target string) string {
		path := filepath.Join(dir, name)
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// A zone file reached through a link whose own target names no zone.
	zones := filepath.Join(dir, "db", "zoneinfo", "Asia")
	if err := os.MkdirAll(zones, 0o755); err != nil {
		t.Fatal(err)
	}
	tokyo := filepath.Join(zones, "Tokyo")
	if err := os.WriteFile(tokyo, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	link("current", tokyo)
	copied := filepath.Join(dir, "localtime")
	if err := os.WriteFile(copied, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	none := filepath.Join(dir, "none")
	tests := []struct {
		name, local, link, want string
	}{
		{"Linux", "Local", link("linux", "/usr/share/zoneinfo/America/New_York"), "America/New_York"},
		{"Linux, relative", "Local", link("relative", "../usr/share/zoneinfo/America/Argentina/Ushuaia"), "America/Argentina/Ushuaia"},
		{"macOS", "Local", link("macos", "/var/db/timezone/zoneinfo/Europe/Paris"), "Europe/Paris"},
		{"posix copy", "Local", link("posix", "/usr/share/zoneinfo/posix/Europe/Paris"), "Europe/Paris"},
		{"UTC", "Local", link("utc", "/usr/share/zoneinfo/Etc/UTC"), "Etc/UTC"},
		{"link to a link", "Local", link("chain", "current"), "Asia/Tokyo"},
		{"not a link", "Local", copied, ""},
		{"no file", "Local", none, ""},
		{"link elsewhere", "Local", link("elsewhere", "/etc/my-zone"), ""},
		{"unknown zone", "Local", link("unknown", "/usr/share/zoneinfo/Mars/Olympus"), ""},
		{"TZ", "Europe/Paris", none, "Europe/Paris"},
		{"TZ empty", "UTC", none, "UTC"},
		{"TZ file", "/usr/share/zoneinfo/Europe/Paris", none, "Europe/Paris"},
		{"TZ custom file", "/home/me/zone", none, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ""
			if loc := zoneNamed(tt.local, tt.link); loc != nil {
				got = loc.String()
			}
			if got != tt.want {
				t.Errorf("zone = %q, want %q", got, tt.want)
			}
		})
	}
}
