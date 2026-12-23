package cli_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/httpserver"
	"github.com/dsrosen6/todomux/internal/sqlite"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

const token = "s3cret-token-of-the-server"

// serving is a `todomux serve` in progress.
type serving struct {
	t    *testing.T
	addr string
	// home has its certificate.
	home string
	// stop interrupts it as a signal does, and returns what it did.
	stop func() result
}

var servingOn = regexp.MustCompile(`.* on (.+) \(API`)

// serve starts `todomux serve` with args, returning once it answers.
func (h *harness) serve(args ...string) serving {
	h.t.Helper()
	ctx, cancel := context.WithCancel(h.t.Context())
	stdout, w := io.Pipe()
	var stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		code := cli.Execute(ctx, cli.Environment{
			Args:      append([]string{"serve"}, args...),
			LookupEnv: func(k string) (string, bool) { v, ok := h.env[k]; return v, ok },
			Stdout:    w,
			Stderr:    &stderr,
		}, nil)
		w.Close()
		done <- code
	}()
	line := make([]byte, 1000)
	n, err := stdout.Read(line)
	if err != nil {
		cancel()
		h.t.Fatalf("serve exited %d, stderr %q", <-done, stderr.String())
	}
	s := serving{t: h.t, home: h.home}
	if m := servingOn.FindStringSubmatch(string(line[:n])); m != nil {
		s.addr = m[1]
	}
	stopped := false
	s.stop = func() result {
		stopped = true
		cancel()
		rest, _ := io.ReadAll(stdout)
		return result{<-done, string(line[:n]) + string(rest), stderr.String()}
	}
	h.t.Cleanup(func() {
		if !stopped {
			s.stop()
		}
	})
	return s
}

// client trusts whatever server it reaches: who that is is for package
// httpclient to check.
var client = &http.Client{Transport: &http.Transport{
	TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS13},
}}

// certFile is where the server of a machine with the given home keeps its
// certificate.
func certFile(home string) string {
	return filepath.Join(home, ".local", "share", "todomux", "server.pem")
}

// codeFor is the connection code of a server on this machine with the
// certificate of home. `todomux serve code` gives no such address.
func codeFor(t *testing.T, home, addr, token string) string {
	t.Helper()
	cert, err := httpserver.LoadCertificate(certFile(home))
	if err != nil {
		t.Fatal(err)
	}
	return wire.ConnectionCode{Name: "nas", Addresses: []string{addr}, Fingerprint: wire.FingerprintOf(cert.Leaf), Token: token}.Encode()
}

func (s serving) code() string { return codeFor(s.t, s.home, s.addr, token) }

// do makes a request with the given token.
func (s serving) do(method, path, body, token string) (int, string) {
	s.t.Helper()
	req, err := http.NewRequestWithContext(s.t.Context(), method, "https://"+s.addr+path, strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	wire.SetToken(req.Header, token)
	resp, err := client.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		s.t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

func TestServe(t *testing.T) {
	tests := []struct {
		name  string
		setup func(h *harness)
	}{
		{"token from the file", func(h *harness) {
			h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"), `{"token": "`+token+`"}`)
		}},
		{"token from the environment", func(h *harness) {
			h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"), `{"token": "other"}`)
			h.env["TODOMUX_TOKEN"] = token
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			tt.setup(h)
			db := filepath.Join(t.TempDir(), "served.db")
			s := h.serve("--listen", "127.0.0.1:0", "--db", db)

			if status, body := s.do("GET", wire.VersionPath, "", token); status != http.StatusOK || body != fmt.Sprintf("{\"api\":%d,\"app\":\"dev\"}\n", wire.APIVersion) {
				t.Errorf("version = %d %s", status, body)
			}
			if status, body := s.do("GET", wire.VersionPath, "", "other"); status != http.StatusUnauthorized {
				t.Errorf("with another token = %d %s, want 401", status, body)
			}
			if status, body := s.do("POST", wire.CreateCollection.Path(), `{"name":"Work"}`, token); status != http.StatusOK {
				t.Errorf("creating a collection = %d %s", status, body)
			}

			// An open event stream doesn't hold up stopping.
			req, err := http.NewRequestWithContext(t.Context(), "GET", "https://"+s.addr+wire.EventsPath, nil)
			if err != nil {
				t.Fatal(err)
			}
			wire.SetToken(req.Header, token)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			r := s.stop()
			if want := `level=WARN msg="refused a client whose token is wrong or missing" from=127.0.0.1` + "\n"; r.code != 0 || !strings.HasSuffix(r.stderr, want) || strings.Count(r.stderr, "\n") != 1 {
				t.Errorf("exit %d, log %q; want one line ending %q", r.code, r.stderr, want)
			}
			if strings.Contains(r.stderr, token) || strings.Contains(r.stderr, "other") {
				t.Errorf("the log holds a token: %s", r.stderr)
			}
			if e, err := wire.NewEventReader(resp.Body).Next(); err != io.EOF {
				t.Errorf("after stopping, the stream gave %+v, %v; want io.EOF", e, err)
			}
			if strings.Contains(r.stdout, token) {
				t.Errorf("stdout holds the token: %s", r.stdout)
			}
			if !strings.Contains(r.stdout, db) {
				t.Errorf("stdout = %q, want it to name the database", r.stdout)
			}
			if got := taskCounts(t, h.service(db)); len(got) != 1 {
				t.Errorf("collections in %s = %v, want Work", db, got)
			}
		})
	}
}

func TestServeNeedsToken(t *testing.T) {
	h := newHarness(t)
	r := h.run("serve", "--listen", "127.0.0.1:0")
	wantFailure(t, r, "the server needs a token")
	for _, want := range []string{filepath.Join(h.home, ".config", "todomux", "config.json"), "TODOMUX_TOKEN"} {
		wantFailure(t, r, want)
	}
	if _, err := os.Stat(h.defaultDB()); err == nil {
		t.Error("a server that didn't start made a database")
	}
}

func TestServeBadAddress(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	tests := []struct {
		name, listen, want string
	}{
		{"in use", ln.Addr().String(), ln.Addr().String() + " is already in use"},
		{"no port", "127.0.0.1", "want host:port, such as private:8636"},
		{"every address", ":8637", `--listen ":8637" would listen on every network, public ones included: use private:8637 `},
		{"every IPv4 address", "0.0.0.0:8637", "use private:8637 "},
		{"every IPv6 address", "[::]:8637", "use private:8637 "},
		{"IPv4's form in IPv6", "[::ffff:0.0.0.0]:8637", "use private:8637 "},
		{"with no port", ":", "use private:8636 "},
		{"bad port", "127.0.0.1:todo", "--listen 127.0.0.1:todo: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.env["TODOMUX_TOKEN"] = token
			wantFailure(t, h.run("serve", "--listen", tt.listen), tt.want)
			if _, err := os.Stat(h.defaultDB()); err == nil {
				t.Error("a server that didn't start made a database")
			}
		})
	}
}

func TestServeHasNoTokenFlag(t *testing.T) {
	r := newHarness(t).run("serve", "--token", token)
	wantFailure(t, r, "unknown flag: --token")
}

// TestTokenIsNeverPrinted tries every way the command line prints settings
// or complains about them.
func TestTokenIsNeverPrinted(t *testing.T) {
	const secret = "hunter2"
	tests := []struct {
		name, file, env string
		args            []string
		want            string
	}{
		{"show from file", `{"token": "hunter2"}`, "", []string{"config", "show"}, "set, not shown"},
		{"show from env", `{}`, "hunter2", []string{"config", "show"}, "(env TODOMUX_TOKEN)"},
		{"show unset", `{}`, "", []string{"config", "show"}, "not set"},
		{"bad in file", `{"token": "hunter2 hunter2"}`, "", []string{"config", "show"}, `key "token": want a string of printable`},
		{"bad in env", `{}`, "hunter2\n", []string{"serve"}, `environment variable TODOMUX_TOKEN: key "token": want`},
		{"wrong type", `{"token": ["hunter2"]}`, "", []string{"serve"}, `key "token": want`},
		{"malformed file", `{"token": "hunter2" "hunter2"}`, "", []string{"serve"}, "config file "},
		{"another key is bad", `{"token": "hunter2", "mouse": 3}`, "", []string{"config", "path"}, "mouse: 3 isn't valid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"), tt.file)
			if tt.env != "" {
				h.env["TODOMUX_TOKEN"] = tt.env
			}
			r := h.run(tt.args...)
			out := r.stdout + r.stderr
			if !strings.Contains(out, tt.want) {
				t.Errorf("output = %q, want %q in it", out, tt.want)
			}
			if strings.Contains(out, secret) {
				t.Errorf("output holds the token: %q", out)
			}
		})
	}
}

// TestServeWithABadLine shows that a mistake in a setting doesn't keep the
// server from starting.
func TestServeWithABadLine(t *testing.T) {
	h := newHarness(t)
	h.writeConfig(h.configFile(), `{"token": "a-token-of-my-own", "number_style": "big", "tokn": "hunter2"}`)
	s := h.serve("--listen", "127.0.0.1:0")
	if status, body := s.do("POST", wire.CreateCollection.Path(), `{"name":"Mine"}`, "a-token-of-my-own"); status != http.StatusOK {
		t.Fatalf("creating a collection = %d %s", status, body)
	}
	r := s.stop()
	if r.code != 0 || !strings.HasPrefix(r.stderr, "Warning: ") || strings.Count(r.stderr, "Warning: ") != 2 || strings.Contains(r.stderr, "hunter2") {
		t.Errorf("serve: %+v, want two warnings that show no secret", r)
	}
}

// TestTokenIsNotInTheApp shows that the interactive app is given no way to
// print the token.
func TestTokenIsNotInTheApp(t *testing.T) {
	h := newHarness(t)
	h.env["TODOMUX_TOKEN"] = token
	var printed string
	h.inTUI = func(o cli.TUIOptions) {
		printed = fmt.Sprintf("%v %+v %#v %+v", o.Config, o.Config, o.Config, o.Settings.List())
		_, err := o.Settings.Set("token", "x")
		if err == nil {
			t.Error("the Settings menu changed the token")
		}
		printed += fmt.Sprint(err)
	}
	wantSuccess(t, h.run())
	if strings.Contains(printed, token) {
		t.Errorf("the app's settings print the token: %s", printed)
	}
}

// TestServeIgnoresItsWeekStart shows that the server's own week start
// doesn't reach what it answers: each request brings its client's.
func TestServeIgnoresItsWeekStart(t *testing.T) {
	h := newHarness(t)
	h.env["TODOMUX_TOKEN"] = token
	h.env["TODOMUX_WEEK_START"] = "sunday"
	svc := h.service(h.defaultDB())
	c, err := svc.CreateCollection(t.Context(), "Work")
	if err != nil {
		t.Fatal(err)
	}
	week, err := svc.AddColumn(t.Context(), todo.Column{CollectionID: c.ID, Name: "Week", Type: todo.TypeDate})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetDefault(t.Context(), week.ID, todo.Default{Day: "this week"}); err != nil {
		t.Fatal(err)
	}
	s := h.serve("--listen", "127.0.0.1:0")
	status, body := s.do("POST", wire.CreateTask.Path(),
		fmt.Sprintf(`{"task":{"collection_id":%d,"title":"Plan"},"options":{"zone":"UTC","week_start":"wednesday"}}`, c.ID), token)
	if status != http.StatusOK {
		t.Fatalf("creating a task = %d %s", status, body)
	}
	var task todo.Task
	if err := wire.Unmarshal([]byte(body), &task); err != nil {
		t.Fatal(err)
	}
	if d, ok := task.Values[week.ID].(todo.Date); !ok || d.Time.Weekday().String() != "Wednesday" {
		t.Errorf("this week starts on %v for a client whose weeks start on Wednesday", task.Values[week.ID])
	}
}

// TestServeEmptiesTrash shows that a server removes what has been in the
// Trash too long though no client ever connects.
func TestServeEmptiesTrash(t *testing.T) {
	h := newHarness(t)
	h.env["TODOMUX_TOKEN"] = token
	db := filepath.Join(t.TempDir(), "served.db")
	store, err := sqlite.Open(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	c, err := store.CreateCollection(t.Context(), "Home")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := store.Trash(t.Context(), todo.InTrash(c.ID), now.AddDate(0, 0, -todo.TrashDays-1), false); err != nil {
		t.Fatal(err)
	}
	s := h.serve("--listen", "127.0.0.1:0", "--db", db)
	for {
		trash, err := store.ListTrash(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if len(trash) == 0 {
			break
		}
		if time.Since(now) > 10*time.Second {
			t.Fatalf("the trash still holds %+v", trash)
		}
		time.Sleep(10 * time.Millisecond)
	}
	wantSuccess(t, s.stop())
}
