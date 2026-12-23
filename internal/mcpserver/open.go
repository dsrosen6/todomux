package mcpserver

import (
	"context"
	"fmt"
	"sync"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Tasks are what the tools work on, and what goes with them on this machine.
type Tasks struct {
	Service todo.Service
	// Query returns how dates are read now: the zone of this machine and
	// the first day of the week, which is a setting. If nil, dates are
	// read as with no options.
	Query func() todo.QueryOptions
	// Settings are this machine's. The tools for them only give an error
	// without.
	Settings Settings
}

// Open opens the tasks. Its error is for the assistant to pass on to the
// user, so it says in whole sentences what is wrong and how to put it
// right, and holds no secret. After an error it is called again, but never
// while a call of it is running, nor once it has succeeded.
type Open func(ctx context.Context) (Tasks, error)

// opening opens the tasks for the tools, trying again at each call until it
// works.
type opening struct {
	// ctx bounds the tries. They aren't the calls' own, which may be
	// cancelled while others wait for the same try.
	ctx  context.Context
	open Open
	// tries are those running: one at most.
	tries sync.WaitGroup

	mu sync.Mutex
	// opened is set for good once the tasks are open.
	opened bool
	// current is the try under way, if any.
	current *try
}

// A try is one call of [Open].
type try struct {
	done chan struct{}
	err  error // once done is closed
}

// start tries to open the tasks, unless a try is under way, which it then
// returns. It returns nil if they are open.
func (s *server) start() *try {
	o := &s.opening
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.opened || o.current != nil {
		return o.current
	}
	t := &try{done: make(chan struct{})}
	o.current = t
	o.tries.Go(func() {
		tasks, err := o.open(o.ctx)
		o.mu.Lock()
		defer o.mu.Unlock()
		if err == nil {
			s.use(tasks)
			o.opened = true
		}
		t.err = err
		o.current = nil
		close(t.done)
	})
	return t
}

// ready waits until the tasks are open. If they can't be, its error tells
// the assistant why.
func (s *server) ready(ctx context.Context) error {
	t := s.start()
	if t == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.done:
	}
	if t.err != nil {
		return fmt.Errorf("todomux can't open the user's tasks, so nothing was read or changed. %w\n\n"+
			"Tell the user what is wrong and how to put it right. Each call tries again, so the next one after that works without a restart, unless todomux had to be updated or started in another way.", t.err)
	}
	return nil
}

// use has the tools work on tasks. None runs before that.
func (s *server) use(tasks Tasks) {
	s.svc, s.query, s.config = tasks.Service, tasks.Query, tasks.Settings
	if s.query == nil {
		s.query = func() todo.QueryOptions { return todo.QueryOptions{} }
	}
}
