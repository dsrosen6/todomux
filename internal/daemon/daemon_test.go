package daemon

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBinary(t *testing.T) {
	dir := t.TempDir()
	tmp := filepath.Join(dir, "tmp")
	versioned := writeFile(t, filepath.Join(dir, "Cellar", "todomux", "1.0", "todomux"), "x")
	other := writeFile(t, filepath.Join(dir, "other", "todomux"), "x")
	inTmp := writeFile(t, filepath.Join(tmp, "todomux"), "x")
	goRun := writeFile(t, filepath.Join(dir, "go-build123", "b001", "exe", "todomux"), "x")
	cached := writeFile(t, filepath.Join(dir, "cache", strings.Repeat("0a", 32)+"-d", "todomux"), "x")
	link := filepath.Join(dir, "bin", "todomux")
	tmpLink := filepath.Join(tmp, "link")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, l := range []string{link, tmpLink} {
		if err := os.Symlink(versioned, l); err != nil {
			t.Fatal(err)
		}
	}
	// The PATH's todomux, for a file of its own.
	onPath := filepath.Join(dir, "homebrew", "bin")
	brewed := writeFile(t, filepath.Join(dir, "homebrew", "Cellar", "todomux", "2.0", "bin", "todomux"), "x")
	if err := os.MkdirAll(onPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(brewed, filepath.Join(onPath, "todomux")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", onPath)
	tests := []struct {
		name, invoked, exe string
		want               string // "" for an error
	}{
		{"as called", versioned, versioned, versioned},
		{"lasting symlink kept", link, versioned, link},
		{"as called, by Homebrew's versioned path", brewed, brewed, filepath.Join(onPath, "todomux")},
		{"symlink in a temporary directory", tmpLink, versioned, versioned},
		{"called by another program's path", other, versioned, versioned},
		{"called by a name that isn't found", "no-such-todomux", versioned, versioned},
		{"temporary directory", inTmp, inTmp, ""},
		{"go run", goRun, goRun, ""},
		{"go run from the build cache", cached, cached, ""},
		{"gone", link, filepath.Join(dir, "gone"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &Host{Invoked: tt.invoked, Executable: tt.exe, TempDirs: []string{tmp}}
			got, err := h.Binary()
			if got != tt.want || (err == nil) != (tt.want != "") {
				t.Errorf("Binary = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestReplaced(t *testing.T) {
	dir := t.TempDir()
	running := writeFile(t, filepath.Join(dir, "running"), "build 1")
	h := &Host{ExePath: func(int) string { return running }}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(running, link); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, path string
		want       bool
	}{
		{"same file", running, false},
		{"symlink to it", link, false},
		{"same build copied", writeFile(t, filepath.Join(dir, "copy"), "build 1"), false},
		{"same size", writeFile(t, filepath.Join(dir, "two"), "build 2"), true},
		{"another size", writeFile(t, filepath.Join(dir, "ten"), "build 10"), true},
	} {
		if got, err := h.Replaced(t.Context(), 1, tt.path); err != nil || got != tt.want {
			t.Errorf("%s: Replaced = %v, %v; want %v", tt.name, got, err, tt.want)
		}
	}
	if _, err := h.Replaced(t.Context(), 1, filepath.Join(dir, "gone")); err == nil {
		t.Error("no error for a missing file")
	}
}

func TestReady(t *testing.T) {
	// A socket's path is limited to about 100 bytes, less than some
	// systems' test directories take.
	dir, err := os.MkdirTemp("", "ready")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "s")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := Ready(func(string) (string, bool) { return path, true }); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 100)
	if n, err := conn.Read(b); err != nil || string(b[:n]) != "READY=1" {
		t.Errorf("got %q, %v", b[:n], err)
	}
	if err := Ready(func(string) (string, bool) { return "", false }); err != nil {
		t.Errorf("outside systemd: %v", err)
	}
}

// TestRealMachineRefusesTests shows that a test can't reach the real
// service manager, even through the real Host.
func TestRealMachineRefusesTests(t *testing.T) {
	h := ThisMachine()
	for _, name := range []string{"systemctl", "ps", "true"} {
		if _, err := h.Run(t.Context(), Command{Name: name, Args: []string{"--version"}}); err == nil || !strings.Contains(err.Error(), "a test ran "+name+" on the real machine") {
			t.Errorf("running %s: %v", name, err)
		}
	}
}
