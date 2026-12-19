package httpclient

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// localZone returns the zone [time.Local] is under its IANA name, which the
// server needs to follow daylight saving changes, or nil if the name can't
// be found.
func localZone() *time.Location {
	return zoneNamed(time.Local.String(), "/etc/localtime")
}

// zoneNamed is localZone for a machine where time.Local is called local and
// link is the system's zone file.
//
// Go names time.Local after the TZ variable, as a zone or a file, and only
// "Local" when it read the system's file. That is a symlink into a
// directory called zoneinfo, /usr/share/zoneinfo on Linux and
// /var/db/timezone/zoneinfo on macOS, where files are named after zones.
func zoneNamed(local, link string) *time.Location {
	switch {
	case local == "Local":
		if target, err := os.Readlink(link); err == nil {
			if loc := zoneOfFile(target); loc != nil {
				return loc
			}
		}
		// The link may lead there through others.
		target, err := filepath.EvalSymlinks(link)
		if err != nil {
			return nil
		}
		return zoneOfFile(target)
	case filepath.IsAbs(local):
		return zoneOfFile(local)
	}
	return load(local)
}

// zoneOfFile returns the zone whose file in a zone database is at path.
func zoneOfFile(path string) *time.Location {
	_, name, ok := strings.Cut(filepath.ToSlash(path), "zoneinfo/")
	if !ok {
		return nil
	}
	// Copies of the database some Linux systems keep beside it.
	name = strings.TrimPrefix(strings.TrimPrefix(name, "posix/"), "right/")
	return load(name)
}

func load(name string) *time.Location {
	if name == "" || name == "Local" {
		return nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil
	}
	return loc
}
