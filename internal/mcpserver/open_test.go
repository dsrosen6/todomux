package mcpserver_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/dsrosen6/todomux/internal/mcpserver"
)

// TestTasksThatCantBeOpened shows that an assistant is told why, by every
// tool, and that the tools work once the reason is gone.
func TestTasksThatCantBeOpened(t *testing.T) {
	svc := localService(t)
	var fixed atomic.Bool
	var opened atomic.Int32
	a := connectTo(t, "", func(context.Context) (mcpserver.Tasks, error) {
		if !fixed.Load() {
			return mcpserver.Tasks{}, errors.New("The disk is out. Put it in.")
		}
		opened.Add(1)
		return mcpserver.Tasks{Service: svc, Settings: newSettings()}, nil
	}, svc)

	listed, err := a.session.ListTools(t.Context(), nil)
	if err != nil || len(listed.Tools) == 0 {
		t.Fatalf("ListTools = %v, %v", listed, err)
	}
	for _, tool := range []string{"list_collections", "list_settings", "list_trash"} {
		if !slices.ContainsFunc(listed.Tools, func(l *mcp.Tool) bool { return l.Name == tool }) {
			t.Fatalf("there is no tool %s", tool)
		}
		a.fails(tool, nil, "The disk is out. Put it in.", "Tell the user")
	}
	fixed.Store(true)
	a.ask("list_collections", nil)
	a.ask("list_settings", nil)
	if n := opened.Load(); n != 1 {
		t.Errorf("the tasks were opened %d times", n)
	}
}

// TestCallsShareATry shows that calls made at the same time open the tasks
// once, and that one of them being cancelled is nothing to the others.
func TestCallsShareATry(t *testing.T) {
	for _, works := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			svc := localService(t)
			var tries atomic.Int32
			end := make(chan struct{})
			a := connectTo(t, "", func(ctx context.Context) (mcpserver.Tasks, error) {
				tries.Add(1)
				select {
				case <-end:
				case <-ctx.Done():
					return mcpserver.Tasks{}, ctx.Err()
				}
				if !works {
					return mcpserver.Tasks{}, errors.New("The disk is out.")
				}
				return mcpserver.Tasks{Service: svc}, nil
			}, svc)

			impatient, cancel := context.WithCancel(t.Context())
			var calls sync.WaitGroup
			calls.Go(func() {
				if r, err := a.session.CallTool(impatient, &mcp.CallToolParams{Name: "list_collections"}); err == nil {
					t.Errorf("the cancelled call = %+v", r)
				}
			})
			synctest.Wait()
			for range 5 {
				calls.Go(func() {
					r, err := a.session.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_collections"})
					if err != nil || r.IsError == works {
						t.Errorf("call = %+v, %v; want it to work: %v", r, err, works)
					}
				})
			}
			synctest.Wait()
			cancel()
			synctest.Wait()
			close(end)
			calls.Wait()
			if n := tries.Load(); n != 1 {
				t.Errorf("the tasks were opened %d times (works: %v), want once", n, works)
			}
		})
	}
}

// TestServeStopsOpening shows that an assistant is answered while the tasks
// are still being opened, and that stopping stops that too, as does the
// assistant's going away.
func TestServeStopsOpening(t *testing.T) {
	t.Run("stopped", func(t *testing.T) {
		testStopsOpening(t, func(stop func(), _ io.Closer) { stop() })
	})
	t.Run("assistant gone", func(t *testing.T) {
		testStopsOpening(t, func(_ func(), in io.Closer) { in.Close() })
	})
}

func testStopsOpening(t *testing.T, end func(stop func(), in io.Closer)) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	opening, ended := make(chan struct{}), false
	out := make(replies, 1)
	in, pw := io.Pipe()
	defer pw.Close()
	served := make(chan error)
	go func() {
		served <- mcpserver.Serve(ctx, func(ctx context.Context) (mcpserver.Tasks, error) {
			close(opening)
			<-ctx.Done()
			ended = true
			return mcpserver.Tasks{}, ctx.Err()
		}, mcpserver.Options{}, in, out)
	}()
	<-opening
	const hello = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}` + "\n"
	if _, err := pw.Write([]byte(hello)); err != nil {
		t.Fatal(err)
	}
	if r := <-out; !strings.Contains(r, `"serverInfo"`) {
		t.Errorf("reply = %s", r)
	}
	end(stop, pw)
	if err := <-served; err != nil || !ended {
		t.Errorf("Serve = %v (opening ended: %v)", err, ended)
	}
}

// replies takes what is written to it, a message at a time.
type replies chan string

func (r replies) Write(p []byte) (int, error) {
	r <- string(p)
	return len(p), nil
}
