package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestInstallScript runs install.sh with a curl and a uname of the test's
// own, so that it reaches no network and any system can be pretended.
func TestInstallScript(t *testing.T) {
	const latest = "https://github.com/dsrosen6/todomux/releases/latest/download/"
	const v1 = "https://github.com/dsrosen6/todomux/releases/download/v0.1.0/"
	tests := []struct {
		name string
		// system is what uname says, "Linux x86_64" unless it is set.
		system string
		env    []string
		// broken changes the files served, by address.
		broken func(files map[string][]byte)
		// where todomux ends up, under the home directory, or empty if
		// nothing is installed, and which it is.
		where, installs string
		// says is in what it prints.
		says string
	}{
		{name: "Linux", where: ".local/bin", installs: "latest linux_amd64", says: "Installed latest linux_amd64 in HOME/.local/bin.\n\nHOME/.local/bin is not on your PATH."},
		{name: "Linux on arm64", system: "Linux aarch64", where: ".local/bin", installs: "latest linux_arm64"},
		{name: "macOS", system: "Darwin arm64", where: ".local/bin", installs: "latest darwin_arm64"},
		{name: "macOS on amd64", system: "Darwin x86_64", where: ".local/bin", installs: "latest darwin_amd64"},
		{name: "a directory", env: []string{"TODOMUX_INSTALL_DIR=HOME/my bin"}, where: "my bin", installs: "latest linux_amd64", says: `export PATH="HOME/my bin:$PATH"`},
		{name: "a version", env: []string{"TODOMUX_VERSION=v0.1.0"}, where: ".local/bin", installs: "v0.1.0 linux_amd64"},
		{name: "a version without its v", env: []string{"TODOMUX_VERSION=0.1.0"}, where: ".local/bin", installs: "v0.1.0 linux_amd64"},
		{name: "no such version", env: []string{"TODOMUX_VERSION=v9.9.9"}, says: "couldn't download https://github.com/dsrosen6/todomux/releases/download/v9.9.9/checksums.txt, so nothing was installed"},
		{name: "another system", system: "FreeBSD amd64", says: "todomux has no build for FreeBSD, so nothing was installed"},
		{name: "another architecture", system: "Linux riscv64", says: "todomux has no build for Linux on riscv64, so nothing was installed"},
		{name: "wrong checksum", broken: func(files map[string][]byte) {
			files[latest+"todomux_linux_amd64.tar.gz"] = files[v1+"todomux_linux_amd64.tar.gz"]
		}, says: "doesn't match the release's checksum, so nothing was installed"},
		{name: "no archive", broken: func(files map[string][]byte) { files[latest+"checksums.txt"] = nil }, says: "that release has no todomux_linux_amd64.tar.gz, so nothing was installed"},
	}
	script, err := filepath.Abs("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home, bin, served := t.TempDir(), t.TempDir(), t.TempDir()
			files := map[string][]byte{}
			for from, version := range map[string]string{latest: "latest", v1: "v0.1.0"} {
				for _, system := range []string{"linux_amd64", "linux_arm64", "darwin_amd64", "darwin_arm64"} {
					name := "todomux_" + system + ".tar.gz"
					files[from+name] = scriptArchive(t, "#!/bin/sh\necho "+version+" "+system+"\n")
					files[from+"checksums.txt"] = fmt.Appendf(files[from+"checksums.txt"], "%x  %s\n", sha256.Sum256(files[from+name]), name)
				}
			}
			if tt.broken != nil {
				tt.broken(files)
			}
			write := func(path, content string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for address, b := range files {
				write(filepath.Join(served, strings.TrimPrefix(address, "https://")), string(b))
			}
			system := tt.system
			if system == "" {
				system = "Linux x86_64"
			}
			kernel, machine, _ := strings.Cut(system, " ")
			write(filepath.Join(bin, "uname"), fmt.Sprintf("#!/bin/sh\ncase $1 in -s) echo %s;; -m) echo %s;; esac\n", kernel, machine))
			write(filepath.Join(bin, "curl"), "#!/bin/sh\n[ \"$1 $2\" = '-fsSL -o' ] || exit 2\ncat \"$SERVED/${4#https://}\" >\"$3\" 2>/dev/null || exit 22\n")

			env := []string{"HOME=" + home, "SERVED=" + served, "PATH=" + bin + ":" + os.Getenv("PATH")}
			for _, e := range tt.env {
				env = append(env, strings.ReplaceAll(e, "HOME", home))
			}
			run := func() (string, error) {
				cmd := exec.Command("sh", script)
				cmd.Env = env
				out, err := cmd.CombinedOutput()
				return strings.ReplaceAll(string(out), home, "HOME"), err
			}

			// The second time it replaces the file, which a running todomux
			// has open, and never writes into it.
			var before os.FileInfo
			for range 2 {
				out, err := run()
				if (err == nil) != (tt.where != "") || !strings.Contains(out, tt.says) {
					t.Fatalf("%v, printed %q, want %q in it", err, out, tt.says)
				}
				if tt.where == "" {
					if left, err := os.ReadDir(home); err != nil || len(left) > 0 {
						t.Errorf("left %v, %v", left, err)
					}
					return
				}
				dir := filepath.Join(home, tt.where)
				if got, err := exec.Command(filepath.Join(dir, "todomux")).Output(); err != nil || string(got) != tt.installs+"\n" {
					t.Errorf("installed %q, %v; want %q", got, err, tt.installs)
				}
				if left, err := os.ReadDir(dir); err != nil || len(left) != 1 {
					t.Errorf("in %s: %v, %v", dir, left, err)
				}
				after, err := os.Stat(filepath.Join(dir, "todomux"))
				if err != nil {
					t.Fatal(err)
				}
				if before != nil && os.SameFile(before, after) {
					t.Error("the file was written into, not replaced")
				}
				before = after
				env[2] = "PATH=" + bin + ":" + dir + ":" + os.Getenv("PATH")
				tt.says = "Installed " + tt.installs + " in HOME/" + tt.where + ".\n"
			}
			if out, _ := run(); strings.Contains(out, "PATH") {
				t.Errorf("with the directory on the PATH it printed %q", out)
			}
		})
	}
}

// scriptArchive is a release's archive with script as its todomux.
func scriptArchive(t *testing.T, script string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for _, f := range [][2]string{{"LICENSE", "a license"}, {"README.md", "read me"}, {"todomux", script}} {
		if err := w.WriteHeader(&tar.Header{Name: f[0], Mode: 0o755, Size: int64(len(f[1]))}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(f[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
