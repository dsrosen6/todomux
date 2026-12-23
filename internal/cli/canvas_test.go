package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/todo"
)

func createCanvases(t *testing.T, svc todo.Service, names ...string) {
	t.Helper()
	for _, n := range names {
		if _, err := svc.SaveCanvas(t.Context(), todo.Canvas{Name: n, Root: todo.WidgetNode{}}); err != nil {
			t.Fatalf("SaveCanvas(%q): %v", n, err)
		}
	}
}

// defaultState is the state file path when no XDG variable overrides it.
func (h *harness) defaultState() string {
	return filepath.Join(h.home, ".local", "state", "todomux", "state.json")
}

func TestCanvasFlag(t *testing.T) {
	h := newHarness(t)
	createCanvases(t, h.service(h.defaultDB()), "Main", "Work")

	// The name is matched ignoring case, and the TUI gets the canvas's
	// own spelling.
	wantSuccess(t, h.run("--canvas", "wORK"))
	if !h.tuiRan || h.tuiOpts.Canvas != "Work" {
		t.Errorf("TUI ran %v with canvas %q, want Work", h.tuiRan, h.tuiOpts.Canvas)
	}
}

func TestCanvasFlagUnknown(t *testing.T) {
	h := newHarness(t)
	createCanvases(t, h.service(h.defaultDB()), "Main", "Work")
	wantFailure(t, h.run("--canvas", "Home"), `no canvas named "Home"; canvases: Main, Work`)
	if h.tuiRan {
		t.Error("the TUI ran for an unknown canvas")
	}
}

// The names of canvases come in the order the user gave them.
func TestCanvasNamesInOrder(t *testing.T) {
	h := newHarness(t)
	svc := h.service(h.defaultDB())
	createCanvases(t, svc, "Main", "Work", "Home")
	canvases := must[[]todo.Canvas](t)(svc.ListCanvases(t.Context()))
	if err := svc.MoveCanvas(t.Context(), canvases[1].ID, canvases[0].ID); err != nil {
		t.Fatal(err)
	}
	wantFailure(t, h.run("--canvas", "Nope"), `no canvas named "Nope"; canvases: Work, Main, Home`)

	r := h.run("__complete", "--canvas", "")
	directive := cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveKeepOrder
	if want := fmt.Sprintf("Work\nMain\nHome\n:%d\n", directive); r.stdout != want {
		t.Errorf("completions = %q, want %q", r.stdout, want)
	}
}

func TestCanvasFlagWithNoCanvases(t *testing.T) {
	h := newHarness(t)
	wantFailure(t, h.run("--canvas", "Main"), "no canvases yet")
	if h.tuiRan {
		t.Error("the TUI ran for an unknown canvas")
	}
}

func TestLastCanvasIsReopened(t *testing.T) {
	h := newHarness(t)
	createCanvases(t, h.service(h.defaultDB()), "Main", "Work")

	// The first launch has no state: the TUI opens its first canvas.
	h.inTUI = func(opts cli.TUIOptions) {
		if err := opts.RememberCanvas("Work"); err != nil {
			t.Errorf("RememberCanvas: %v", err)
		}
	}
	wantSuccess(t, h.run())
	if h.tuiOpts.Canvas != "" {
		t.Errorf("first launch opened %q, want no canvas named", h.tuiOpts.Canvas)
	}
	if _, err := os.Stat(h.defaultState()); err != nil {
		t.Fatalf("the state file wasn't written: %v", err)
	}

	h.inTUI = nil
	wantSuccess(t, h.run())
	if h.tuiOpts.Canvas != "Work" {
		t.Errorf("second launch opened %q, want the last-used Work", h.tuiOpts.Canvas)
	}

	// --canvas wins over the state file.
	wantSuccess(t, h.run("--canvas", "main"))
	if h.tuiOpts.Canvas != "Main" {
		t.Errorf("launch with --canvas opened %q, want Main", h.tuiOpts.Canvas)
	}
}

func TestStateFileRespectsXDG(t *testing.T) {
	h := newHarness(t)
	dir := filepath.Join(h.home, "xdg-state")
	h.env["XDG_STATE_HOME"] = dir
	h.inTUI = func(opts cli.TUIOptions) {
		if err := opts.RememberCanvas("Main"); err != nil {
			t.Errorf("RememberCanvas: %v", err)
		}
	}
	wantSuccess(t, h.run())
	if _, err := os.Stat(filepath.Join(dir, "todomux", "state.json")); err != nil {
		t.Errorf("the state file isn't under XDG_STATE_HOME: %v", err)
	}
}

func TestDamagedStateFileIsIgnored(t *testing.T) {
	h := newHarness(t)
	h.writeConfig(h.defaultState(), "{not json")
	h.inTUI = func(opts cli.TUIOptions) {
		if err := opts.RememberCanvas("Main"); err != nil {
			t.Errorf("RememberCanvas: %v", err)
		}
	}
	wantSuccess(t, h.run())
	if h.tuiOpts.Canvas != "" {
		t.Errorf("opened %q from a damaged state file, want no canvas named", h.tuiOpts.Canvas)
	}
	h.inTUI = nil
	wantSuccess(t, h.run())
	if h.tuiOpts.Canvas != "Main" {
		t.Errorf("after rewriting the state file, opened %q, want Main", h.tuiOpts.Canvas)
	}
}
