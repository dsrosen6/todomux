package cli

import (
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"
)

// fakeTTY answers what is written to it with parts, one a read, each after
// wait, and then says nothing more until it is closed.
type fakeTTY struct {
	parts  []string
	wait   time.Duration
	closed chan struct{}
}

func (f *fakeTTY) Write(b []byte) (int, error) { return len(b), nil }

func (f *fakeTTY) Read(b []byte) (int, error) {
	if len(f.parts) == 0 {
		<-f.closed
		return 0, errors.New("closed")
	}
	time.Sleep(f.wait)
	n := copy(b, f.parts[0])
	f.parts = f.parts[1:]
	return n, nil
}

var _ io.ReadWriter = (*fakeTTY)(nil)

func TestAsksLight(t *testing.T) {
	const (
		white = "\x1b]11;rgb:fafa/fafa/fafa\x07"
		black = "\x1b]11;rgb:1e1e/1e1e/2e2e\x1b\\"
		last  = "\x1b[?62;22c"
	)
	for _, tt := range []struct {
		name  string
		parts []string
		light bool
		took  time.Duration
	}{
		{"light", []string{white + last}, true, 0},
		{"dark", []string{black + last}, false, 0},
		{"in pieces", []string{white[:7], white[7:], last[:4], last[4:]}, true, 0},
		{"after something typed", []string{"ls\r", white, last}, true, 0},
		{"a terminal without a background", []string{last}, false, 0},
		{"one that answers the first question only", []string{white}, true, time.Second},
		{"no answer", nil, false, time.Second},
		{"ctrl+c", []string{"\x03"}, false, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tty := &fakeTTY{parts: tt.parts, wait: 0, closed: make(chan struct{})}
				defer close(tty.closed)
				start := time.Now()
				if got := asksLight(tty, time.Second); got != tt.light {
					t.Errorf("light = %t, want %t", got, tt.light)
				}
				if took := time.Since(start); took != tt.took {
					t.Errorf("it took %v, want %v", took, tt.took)
				}
			})
		})
	}
}
