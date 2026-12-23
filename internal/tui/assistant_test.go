package tui_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/tui"
)

const assistantTitle = "Connect an assistant"

var assistantSetup = tui.AssistantSetup{
	Intro: "An assistant can read and change your tasks. These settings give it the tasks on this machine, in /home/me/.local/share/todomux/todomux.db.",
	Parts: []tui.SetupPart{
		{
			Name:  "Claude Desktop",
			Steps: "Choose Edit Config and paste this into ~/.config/Claude/claude_desktop_config.json. Then start Claude Desktop again.",
			Copy:  "{\n  \"mcpServers\": {\n    \"todomux\": {\n      \"command\": \"/usr/bin/todomux\",\n      \"args\": [\n        \"mcp\"\n      ]\n    }\n  }\n}",
			What:  "the Claude Desktop settings",
		},
		{
			Name:  "Claude Code",
			Steps: "Run this once in a shell.",
			Copy:  "claude mcp add --scope user --transport stdio todomux -- /usr/bin/todomux mcp --db /home/me/a-long-directory/todomux.db",
			What:  "the Claude Code command",
		},
	},
}

func withAssistant(s tui.AssistantSetup, err error) []tui.Option {
	return []tui.Option{tui.WithAssistant(func() (tui.AssistantSetup, error) { return s, err })}
}

// openAssistant opens the dialog from the command palette.
func (h *harness) openAssistant() {
	h.t.Helper()
	h.press(":")
	h.typeText("connect an assistant")
	h.press("enter")
}

func TestGoldenAssistant(t *testing.T) {
	goldenWith(t, "assistant", withAssistant(assistantSetup, nil), nil, (*harness).openAssistant)
}

func TestAssistant(t *testing.T) {
	test(t, func(t *testing.T) {
		h := start(t, localtest.New(t), 80, 24, withAssistant(assistantSetup, nil)...)
		h.openAssistant()
		h.wantModal(assistantTitle, "› Claude Desktop", "Claude Code")
		h.wantFooter("y copy for Claude Desktop · down next · esc close · ? help")
		h.press("y")
		h.wantCopied(assistantSetup.Parts[0].Copy, "Copied the Claude Desktop settings")

		// What is copied is whole, though it is drawn over several lines.
		h.press("j")
		h.wantModal(assistantTitle, "› Claude Code", "Run this once in a shell.")
		h.wantFooter("y copy for Claude Code · down next · esc close · ? help")
		h.press("enter")
		h.wantCopied(assistantSetup.Parts[1].Copy, "Copied the Claude Code command")
		h.press("j") // the last one
		h.wantModal(assistantTitle, "› Claude Code")

		h.press("home")
		h.wantModal(assistantTitle, "An assistant can read")
		h.press("esc")
		h.noScreen(assistantTitle)
	})
}

// Lines break at spaces only, so that paths stay whole where they fit.
func TestAssistantWrapsAtSpaces(t *testing.T) {
	const path = "/home/me/my-to-do-lists/on-this-very-machine/tasks.db"
	setup := tui.AssistantSetup{Intro: "The tasks on this machine, in " + path + ".", Parts: []tui.SetupPart{{
		Name: "Claude Code", Steps: "Look in the file that is at " + path + " first.",
		Copy: "{\n    \"args\": \"mcp " + path + "\"\n}\nclaude mcp add --transport stdio -- todomux mcp --db " + path,
	}}}
	test(t, func(t *testing.T) {
		h := start(t, localtest.New(t), 80, 30, withAssistant(setup, nil)...)
		h.openAssistant()
		if got := h.modal(assistantTitle); strings.Count(got, path) != 4 {
			t.Errorf("window = %s, want %s whole four times", got, path)
		}
		h = start(t, localtest.New(t), 80, 30, withAssistant(tui.AssistantSetup{}, errors.New("there is nothing to be used at "+path))...)
		h.openAssistant()
		h.wantModal(assistantTitle, path)
	})
}

// On a small terminal, the whole text can still be scrolled through.
func TestAssistantSmall(t *testing.T) {
	test(t, func(t *testing.T) {
		h := start(t, localtest.New(t), 44, 14, withAssistant(assistantSetup, nil)...)
		h.openAssistant()
		seen := h.modal(assistantTitle)
		for range 10 {
			h.press("pgdown")
			seen += h.modal(assistantTitle)
		}
		for _, want := range []string{"An assistant can", "Claude Desktop", `"command"`, "Claude Code", "a-long-directory"} {
			if !strings.Contains(seen, want) {
				t.Errorf("scrolling never shows %q:\n%s", want, seen)
			}
		}
		h.press("k", "j")
		h.wantModal(assistantTitle, "› Claude Code")
	})
}

func TestAssistantUnavailable(t *testing.T) {
	test(t, func(t *testing.T) {
		h := start(t, localtest.New(t), 80, 24, withAssistant(tui.AssistantSetup{}, errors.New("this todomux is a temporary file"))...)
		h.openAssistant()
		h.wantModal(assistantTitle, "This todomux is a temporary file")
		h.press("y")
		if h.clipboard != "" {
			t.Errorf("copied %q, want nothing", h.clipboard)
		}
		h.press("esc")
		h.noScreen(assistantTitle)

		h = start(t, localtest.New(t), 80, 24)
		h.openAssistant()
		h.noScreen(assistantTitle)
		h.wantFooter("No assistant can be connected here")
	})
}
