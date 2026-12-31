package daemon

import (
	"encoding/xml"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// plistMark starts every agent todomux writes, and tells it from one somebody
// else wrote.
const plistMark = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<!-- Written by todomux serve install`

// serviceVariable is set for a server that launchd runs: see
// [WithoutSession].
const serviceVariable = "TODOMUX_SERVICE"

// WithoutSession is lookup, but for a server that launchd runs it leaves out
// the variables that would change what the service serves. launchd gives an
// agent the login session's environment, and can only add to it.
func WithoutSession(lookup func(string) (string, bool)) func(string) (string, bool) {
	if v, _ := lookup(serviceVariable); v != "launchd" {
		return lookup
	}
	return func(k string) (string, bool) {
		if k == "TODOMUX_DB" || k == "TODOMUX_TOKEN" {
			return "", false
		}
		return lookup(k)
	}
}

// formatPlist is the launchd agent that runs s and logs to log.
//
// It starts when launchd reads it, which is at login and on installing, and
// again 5 seconds after a failure, for ever, so that an address which comes
// up late, such as a VPN's, is only a matter of time.
func formatPlist(s Spec, log string) (string, error) {
	for _, v := range append([]string{s.Binary, s.DataHome, log}, s.Args...) {
		if !utf8.ValidString(v) || strings.ContainsFunc(v, func(r rune) bool {
			return unicode.IsControl(r) || r == 0xFFFE || r == 0xFFFF // XML has no such characters
		}) {
			return "", fmt.Errorf("%q has characters a launchd service can't hold", v)
		}
	}
	if !filepath.IsAbs(s.Binary) {
		return "", fmt.Errorf("launchd can't run %s: it needs an absolute path", s.Binary)
	}
	str := func(v string) string {
		return "<string>" + strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(v) + "</string>"
	}
	var args strings.Builder
	for _, a := range append([]string{s.Binary}, s.Args...) {
		args.WriteString("\t\t" + str(a) + "\n")
	}
	return plistMark + `, which overwrites changes made here. -->
<plist version="1.0">
<dict>
	<key>Label</key>
	` + str(agentLabel) + `
	<key>ProgramArguments</key>
	<array>
` + args.String() + `	</array>
	<key>EnvironmentVariables</key>
	<dict>
		<key>` + serviceVariable + `</key>
		<string>launchd</string>
		<key>XDG_DATA_HOME</key>
		` + str(s.DataHome) + `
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
	<integer>` + strconv.Itoa(int(agentExit/time.Second)) + `</integer>
	<key>StandardOutPath</key>
	` + str(log) + `
	<key>StandardErrorPath</key>
	` + str(log) + `
</dict>
</plist>
`, nil
}

// A plistValue is any value of a property list. A dictionary's children are
// its keys, each followed by its value.
type plistValue struct {
	XMLName  xml.Name
	Text     string       `xml:",chardata"`
	Children []plistValue `xml:",any"`
}

// get is the value of a dictionary's key, or a value with nothing in it.
func (v plistValue) get(key string) plistValue {
	for i := 0; i+1 < len(v.Children); i += 2 {
		if k := v.Children[i]; k.XMLName.Local == "key" && k.Text == key {
			return v.Children[i+1]
		}
	}
	return plistValue{}
}

// parsePlist reads back an agent formatPlist wrote, which may have been
// edited since.
func parsePlist(b []byte) (Spec, error) {
	var plist plistValue
	if err := xml.Unmarshal(b, &plist); err != nil {
		return Spec{}, err
	}
	if len(plist.Children) != 1 || plist.Children[0].XMLName.Local != "dict" {
		return Spec{}, errors.New("it isn't a property list with one dictionary")
	}
	dict := plist.Children[0]
	var args []string
	for _, a := range dict.get("ProgramArguments").Children {
		args = append(args, a.Text)
	}
	if len(args) < 2 || args[1] != "serve" {
		return Spec{}, errors.New("it doesn't run `todomux serve`")
	}
	return Spec{
		Binary:   args[0],
		Args:     args[1:],
		DataHome: dict.get("EnvironmentVariables").get("XDG_DATA_HOME").Text,
	}, nil
}
