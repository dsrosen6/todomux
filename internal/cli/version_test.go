package cli_test

import (
	"runtime/debug"
	"testing"

	"github.com/dsrosen6/todomux/internal/cli"
)

func TestVersionFrom(t *testing.T) {
	info := func(v string) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Path: "github.com/dsrosen6/todomux", Version: v}}
	}
	tests := []struct {
		name     string
		override string
		info     *debug.BuildInfo
		ok       bool
		want     string
	}{
		{"go install of a tag", "", info("v0.1.0"), true, "v0.1.0"},
		{"go install of a pre-release tag", "", info("v0.2.0-rc.1"), true, "v0.2.0-rc.1"},
		{"ldflags win", "v9.9.9", info("v0.1.0"), true, "v9.9.9"},
		{"ldflags without build info", "v9.9.9", nil, false, "v9.9.9"},
		{"build outside version control", "", info("(devel)"), true, "dev"},
		{"empty module version", "", info(""), true, "dev"},
		{"no build info", "", nil, false, "dev"},
		{"go build in a checkout", "", info("v0.0.0-20261220214545-876fa6c688bf"), true, "dev"},
		{"go build with changes", "", info("v0.0.0-20261220214545-876fa6c688bf+dirty"), true, "dev"},
		{"go build at a tag with changes", "", info("v0.1.0+dirty"), true, "dev"},
		{"go build at a pre-release tag with changes", "", info("v0.2.0-rc.1+dirty"), true, "dev"},
		{"go build after a tag", "", info("v0.1.1-0.20261220214545-876fa6c688bf"), true, "dev"},
		{"go build after a pre-release tag", "", info("v0.2.0-rc.1.0.20261220214545-876fa6c688bf"), true, "dev"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cli.VersionFrom(tt.override, tt.info, tt.ok); got != tt.want {
				t.Errorf("VersionFrom(%q, %v, %v) = %q, want %q", tt.override, tt.info, tt.ok, got, tt.want)
			}
		})
	}
}
