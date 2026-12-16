package number

import (
	"math"
	"testing"
)

func TestFormat(t *testing.T) {
	tests := []struct {
		in   *float64
		want string
	}{
		{nil, "–"},
		{new(0.0), "0"},
		{new(math.Copysign(0, -1)), "0"},
		{new(-0.001), "0"},
		{new(12.0), "12"},
		{new(1234567.0), "1234567"},
		{new(2.5), "2.5"},
		{new(1.0 / 3), "0.33"},
		{new(2.999), "3"},
		{new(-4.25), "-4.25"},
	}
	for _, tt := range tests {
		got := Format(tt.in)
		if got != tt.want {
			t.Errorf("Format(%v) = %q, want %q", tt.in, got, tt.want)
		}
		// The font draws everything Format produces.
		if _, ok := bigText("", got, ""); !ok {
			t.Errorf("bigText(%q) has a character the font lacks", got)
		}
	}
}
