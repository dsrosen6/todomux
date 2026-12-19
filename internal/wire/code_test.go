package wire_test

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/wire"
)

func code() wire.ConnectionCode {
	return wire.ConnectionCode{
		Name:        "nas",
		Addresses:   []string{"192.168.1.5:8636", "100.101.102.103:8636"},
		Fingerprint: sha256.Sum256([]byte("key")),
		Token:       "hunter2",
	}
}

func TestConnectionCodeRoundTrip(t *testing.T) {
	odd := wire.ConnectionCode{Addresses: []string{"[fd7a::1]:1"}, Token: strings.Repeat(`~!"%`, 100)}
	for _, want := range []wire.ConnectionCode{code(), odd} {
		text := want.Encode()
		// As copied from a terminal that broke the line.
		for _, s := range []string{text, " " + text[:5] + "\r\n  " + text[5:20] + "\u00a0\t" + text[20:] + "\n"} {
			got, err := wire.ParseConnectionCode(s)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("ParseConnectionCode(%q) = %+v, %v; want %+v", s, got, err, want)
			}
		}
	}
}

// TestConnectionCodeChangesAddress is what editing the address of a server
// already connected to comes down to.
func TestConnectionCodeChangesAddress(t *testing.T) {
	c, err := wire.ParseConnectionCode(code().Encode())
	if err != nil {
		t.Fatal(err)
	}
	c.Addresses = []string{"nas.lan:9000"}
	got, err := wire.ParseConnectionCode(c.Encode())
	want := code()
	want.Addresses = []string{"nas.lan:9000"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("after the change = %+v, %v; want %+v", got, err, want)
	}
}

// TestDamagedConnectionCode cuts a code short at every length and changes
// every character of it.
func TestDamagedConnectionCode(t *testing.T) {
	text := code().Encode()
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	check := func(what, s string) {
		t.Helper()
		if got, err := wire.ParseConnectionCode(s); err == nil {
			t.Errorf("%s: read as %+v, want an error", what, got)
		} else if strings.Contains(err.Error(), "hunter2") || len(s) > 20 && strings.Contains(err.Error(), s[10:20]) {
			t.Errorf("%s: the error repeats the code: %v", what, err)
		}
	}
	for i := range text {
		check(fmt.Sprintf("cut to %d", i), text[:i])
		check(fmt.Sprintf("without character %d", i), text[:i]+text[i+1:])
		if i >= len("todomux_") {
			next := alphabet[(strings.IndexByte(alphabet, text[i])+1)%len(alphabet)]
			check(fmt.Sprintf("character %d mistyped", i), text[:i]+string(next)+text[i+1:])
		}
		if i > 0 && text[i] != text[i-1] {
			check(fmt.Sprintf("characters %d and %d swapped", i-1, i), text[:i-1]+string(text[i])+string(text[i-1])+text[i+1:])
		}
	}
	check("doubled", text+text)
	check("more after it", text+"AAAA")
}

// TestUnfitConnectionCode has codes that were made wrong rather than
// copied wrong.
func TestUnfitConnectionCode(t *testing.T) {
	change := func(fn func(*wire.ConnectionCode)) string {
		c := code()
		fn(&c)
		return c.Encode()
	}
	sealed := func(b ...byte) string {
		sum := sha256.Sum256(b)
		return "todomux_" + base64.RawURLEncoding.EncodeToString(append(b, sum[:4]...))
	}
	tests := []struct{ name, in, want string }{
		{"empty", "", "starts with todomux_"},
		{"an address", "nas:8636", "starts with todomux_"},
		{"newer", sealed(2, 0, 0), "from a newer todomux: update this one"},
		{"too short", sealed(1, 0, 0), "isn't complete"},
		{"huge length", sealed(append(append([]byte{1}, make([]byte, 32)...), 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 1)...), "isn't complete"},
		{"no address", change(func(c *wire.ConnectionCode) { c.Addresses = nil }), "isn't complete"},
		{"bad address", change(func(c *wire.ConnectionCode) { c.Addresses = []string{"nas"} }), "isn't complete"},
		{"no token", change(func(c *wire.ConnectionCode) { c.Token = "" }), "isn't complete"},
		{"token no header can hold", change(func(c *wire.ConnectionCode) { c.Token = "a\r\nb" }), "isn't complete"},
		{"name that would upset a terminal", change(func(c *wire.ConnectionCode) { c.Name = "\x1b[2J" }), "isn't complete"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := wire.ParseConnectionCode(tt.in)
			if err == nil || !strings.Contains(err.Error(), tt.want) || !reflect.DeepEqual(got, wire.ConnectionCode{}) {
				t.Errorf("= %+v, %v; want nothing and %q", got, err, tt.want)
			}
		})
	}
}

func TestConnectionCodeIsNotPrinted(t *testing.T) {
	c := code()
	json, err := wire.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{fmt.Sprint(c), fmt.Sprintf("%v %+v %#v %s %q %+v", c, c, c, c, c, &c), fmt.Sprintf("%+v", struct{ C wire.ConnectionCode }{c}), string(json)} {
		if strings.Contains(s, c.Token) || !strings.Contains(s, "192.168.1.5:8636") {
			t.Errorf("printed as %s, want the addresses and no token", s)
		}
	}
	if got, want := c.String(), "nas (192.168.1.5:8636, 100.101.102.103:8636)"; got != want {
		t.Errorf("String = %s, want %s", got, want)
	}
}

func TestParseAddress(t *testing.T) {
	tests := []struct{ in, want, err string }{
		{"192.168.1.5:8636", "192.168.1.5:8636", ""},
		{" nas.lan:8636 ", "nas.lan:8636", ""},
		{"[FD7A:0::1]:8636", "[fd7a::1]:8636", ""},
		{"nas", "", "want a host and port"},
		{":8636", "", "want a host and port"},
		{"", "", "want a host and port"},
		{"http://nas:8636", "", "want a host and port"},
		{"me@nas:8636", "", "want a host and port"},
		{"nas:8636/api", "", "want a port"},
		{"nas:", "", "want a port"},
		{"nas:0", "", "want a port"},
		{"nas:86360", "", "want a port"},
		{"[fe80::1%eth0]:8636", "", "zone"},
	}
	for _, tt := range tests {
		got, err := wire.ParseAddress(tt.in)
		if got != tt.want || (err == nil) != (tt.err == "") || err != nil && !strings.Contains(err.Error(), tt.err) {
			t.Errorf("ParseAddress(%q) = %q, %v; want %q, %q", tt.in, got, err, tt.want, tt.err)
		}
	}
}
