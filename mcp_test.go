package main

import (
	"bufio"
	"bytes"
	"context"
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
