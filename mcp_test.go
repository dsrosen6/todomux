package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestMain runs todomux itself, in place of the tests, for a test that
// starts this binary with runMain set: the real program, with the race
// detector when the tests have it.
func TestMain(m *testing.M) {
	if os.Getenv(runMain) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

const runMain = "TODOMUX_TEST_RUN_MAIN"

// todomux is the real program, with a home directory of its own and
// nothing of this process's environment.
func todomux(t *testing.T, home string, args ...string) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = home
	cmd.Env = []string{runMain + "=1", "HOME=" + home}
	return cmd
}

// TestMCPOverStdio has an assistant work with the real program, speaking
// the newest protocol and one with the older handshake.
func TestMCPOverStdio(t *testing.T) {
	home := t.TempDir()
	for _, version := range []string{"", "2025-06-18"} {
		cmd := todomux(t, home, "mcp")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, &mcp.ClientSessionOptions{ProtocolVersion: version})
		if err != nil {
			t.Fatalf("speaking %q: %v\n%s", version, err, stderr.String())
		}
		tools, err := session.ListTools(ctx, nil)
		if err != nil || len(tools.Tools) == 0 {
			t.Errorf("speaking %q: ListTools = %v, %v", version, tools, err)
		}
		r, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_collections"})
		if err != nil || r.IsError || !strings.Contains(r.Content[0].(*mcp.TextContent).Text, `"collections"`) {
			t.Errorf("speaking %q: list_collections = %+v, %v", version, r, err)
		}
		// Close ends its input, at which it must end by itself.
		if err := session.Close(); err != nil || !cmd.ProcessState.Success() {
			t.Errorf("speaking %q: ended with %v", version, err)
		}
		if stderr.Len() > 0 {
			t.Errorf("speaking %q: stderr = %s", version, stderr.String())
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "share", "todomux", "todomux.db")); err != nil {
		t.Errorf("it used another database than the home's: %v", err)
	}
}

// TestMCPStdout checks that nothing but MCP messages reaches standard
// output, what an assistant sends being wrong included, and that it stops
// when told to.
func TestMCPStdout(t *testing.T) {
	cmd := todomux(t, t.TempDir(), "mcp")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	kill := time.AfterFunc(time.Minute, func() { _ = cmd.Process.Kill() })
	defer kill.Stop()
	lines := bufio.NewScanner(out)
	lines.Buffer(nil, 1<<20)
	for _, msg := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"read_view","arguments":{"view":"None"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"no_such_tool","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"nonsense"}`,
	} {
		if _, err := io.WriteString(in, msg+"\n"); err != nil {
			t.Fatal(err)
		}
		if !lines.Scan() {
			t.Fatalf("no reply to %s: %v", msg, lines.Err())
		}
		var sent, got struct {
			JSONRPC string `json:"jsonrpc"`
			ID      int    `json:"id"`
		}
		if err := json.Unmarshal([]byte(msg), &sent); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(lines.Bytes(), &got); err != nil || got != sent {
			t.Errorf("reply to %s = %s", msg, lines.Text())
		}
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	for lines.Scan() {
		t.Errorf("after it was told to stop: %s", lines.Text())
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("told to stop, it ended with %v", err)
	}
}

// TestMCPSettings has an assistant read and change the settings of the
// machine it runs on.
func TestMCPSettings(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, ".config", "todomux", "config.json")
	write := func(s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"token": "hunter2", "done_linger": 45, "keys": {"app.quit": ["Q"]}}`)
	cmd := todomux(t, home, "mcp")
	cmd.Env = append(cmd.Env, "TODOMUX_TIME_FORMAT=12h")
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	call := func(tool, args string, want ...string) {
		t.Helper()
		r, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: jsontext.Value(args)})
		if err != nil {
			t.Fatal(err)
		}
		text := r.Content[0].(*mcp.TextContent).Text
		for _, w := range want {
			if !strings.Contains(text, w) {
				t.Errorf("%s %s = %s, want %s in it", tool, args, text, w)
			}
		}
		if strings.Contains(text, "hunter2") || strings.Contains(text, `"setting":"keys"`) || strings.Contains(text, `"setting":"db"`) {
			t.Errorf("%s %s gives what it mustn't: %s", tool, args, text)
		}
	}
	call("list_settings", `{}`,
		`{"setting":"week_start","name":"Week starts on","value":"monday","values":["monday","sunday"]}`,
		`"setting":"mouse","name":"Mouse","value":true,"values":[true,false]`,
		`"value":45,"values":[0,1,2,3,5,10]`,
		`"value":"12h","values":["24h","12h"],"set_by":"TODOMUX_TIME_FORMAT"`)
	call("edit_settings", `{"settings":[{"setting":"mouse","value":false},{"setting":"done_linger","value":3},{"setting":"time_format","value":"24h"},
		{"setting":"done_linger","value":7},{"setting":"token","value":"x"},{"setting":"db","value":"x"},{"setting":"server","value":"x"},{"setting":"keys","value":"x"}]}`,
		`"edited":[{"setting":"mouse","name":"Mouse","value":false},{"setting":"done_linger","name":"Checked tasks linger (seconds)","value":3}]`,
		`time_format is set by TODOMUX_TIME_FORMAT`, `want one of 0, 1, 2, 3, 5, 10`, `called \"token\"`, `called \"db\"`, `called \"server\"`, `called \"keys\"`)
	got, err := os.ReadFile(file)
	if want := "{\n  \"token\": \"hunter2\",\n  \"done_linger\": 3,\n  \"keys\": {\n    \"app.quit\": [\n      \"Q\"\n    ]\n  },\n  \"mouse\": false\n}\n"; err != nil || string(got) != want {
		t.Errorf("config file = %s, %v; want %s", got, err, want)
	}

	// What is changed elsewhere counts at once, here for what dates mean.
	call("create_collection", `{"name":"Trips","columns":[{"name":"Due","type":"date"}]}`)
	for _, day := range []string{"monday", "sunday"} {
		write(`{"week_start": "` + day + `"}`)
		start := time.Now()
		for strings.ToLower(start.Weekday().String()) != day {
			start = start.AddDate(0, 0, -1)
		}
		call("add_tasks", `{"collection":"Trips","tasks":[{"title":"Boat","values":{"Due":"this week"}}]}`, start.Format(time.DateOnly))
	}

	// A bad line costs only itself, is told, and can be put right.
	write(`{"week_start": "sunday", "number_style": "big", "mouse": false}`)
	call("list_settings", `{}`, `"value":"sunday"`, `"name":"Mouse","value":false`, `"note":"todomux works, but ignores`, `number_style: \"big\" isn't valid (solid, thin or plain), using solid`)
	call("edit_settings", `{"settings":[{"setting":"date_format","value":"us"}]}`, `"edited"`, `"note":"todomux works`)
	call("edit_settings", `{"settings":[{"setting":"number_style","value":"solid"}]}`, `"value":"solid"}]}`)
	call("list_settings", `{}`, `"name":"Mouse","value":false`, `"value":"us"`)

	// A file that can't be used leaves them as they were.
	write(`{"mouse": true, "token": ""} {}`)
	call("list_settings", `{}`, `"name":"Mouse","value":false`, `"note":"Something is wrong with the config file`)
	write(`{"week_start": `)
	call("edit_settings", `{"settings":[{"setting":"mouse","value":true}]}`, `"failed"`, `config file`)
}
