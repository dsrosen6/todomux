package cli

import (
	"bytes"
	"io"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

// answerTime is how long a terminal gets to say what its background is. Any
// terminal answers one of the questions at once, so it is only used up by
// something that isn't quite one, or at the far end of a very slow
// connection.
const answerTime = time.Second

// lightBackground reports whether the background of the terminal this
// process runs in is light. It is false when the terminal doesn't say.
func lightBackground() bool {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	defer tty.Close()
	// Changing the terminal, or reading from it, would stop a process in the
	// background.
	if !inForeground(tty.Fd()) {
		return false
	}
	// Otherwise the answer would be shown, and held back until enter.
	state, err := term.MakeRaw(tty.Fd())
	if err != nil {
		return false
	}
	defer func() { _ = term.Restore(tty.Fd(), state) }()
	return asksLight(tty, answerTime)
}

// asksLight asks the terminal at tty for its background color, reading no
// more than its answer.
func asksLight(tty io.ReadWriter, limit time.Duration) bool {
	// Not every terminal knows the first question, but they all know the
	// second, and answer in order.
	if _, err := io.WriteString(tty, ansi.RequestBackgroundColor+ansi.RequestPrimaryDeviceAttributes); err != nil {
		return false
	}
	read := make(chan []byte)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		defer close(read)
		for {
			b := make([]byte, 256)
			n, err := tty.Read(b)
			if err != nil {
				return
			}
			select {
			case read <- b[:n]:
			case <-stop:
				return
			}
		}
	}()
	timeout := time.After(limit)
	var got []byte
	for {
		select {
		case b, ok := <-read:
			got = append(got, b...)
			light, done := readBackground(got)
			if done || !ok || bytes.ContainsRune(b, 0x03) { // ctrl+c, which is only a character now
				return light
			}
		case <-timeout:
			light, _ := readBackground(got)
			return light
		}
	}
}

// readBackground finds in what a terminal has sent whether its background is
// light, and whether it has answered the last question.
func readBackground(got []byte) (light, done bool) {
	p := ansi.GetParser()
	defer ansi.PutParser(p)
	var state byte
	for len(got) > 0 {
		seq, _, n, next := ansi.DecodeSequence(got, state, p)
		if next != ansi.NormalState {
			return light, false // there is more to come of it
		}
		got, state = got[n:], next
		switch {
		case ansi.HasOscPrefix(seq) && p.Command() == 11:
			if _, spec, ok := bytes.Cut(p.Data(), []byte(";")); ok {
				light = !tea.BackgroundColorMsg{Color: ansi.XParseColor(string(spec))}.IsDark()
			}
		case ansi.HasCsiPrefix(seq) && p.Command() == ansi.Command('?', 0, 'c'):
			return light, true
		}
	}
	return light, false
}
