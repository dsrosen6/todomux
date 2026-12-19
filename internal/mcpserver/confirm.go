package mcpserver

import (
	"crypto/rand"
	"errors"
	"fmt"
	"reflect"
	"sync"
)

// confirmations are the codes of two-step changes: those that can't be
// undone, or that take the values of many tasks with them. The first call
// of such a tool changes nothing. It returns what would be lost, with
// counts, and a code; the same call with that code makes the change.
//
// A code stands for exactly what its reply described: the tool, and what
// [confirmations.ask] was given. It works once, only in the process that
// gave it, and not if the description would now be another. So no single
// call can do both steps, and nothing goes that the assistant wasn't told
// of.
type confirmations struct {
	mu      sync.Mutex
	pending map[string]described
}

// described is what a code stands for.
type described struct {
	tool string
	what any
}

// ask returns a new code for doing what, a plain value describing what
// would be lost, with tool.
func (c *confirmations) ask(tool string, what any) string {
	code := rand.Text()[:10]
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending == nil {
		c.pending = map[string]described{}
	}
	c.pending[code] = described{tool, what}
	return code
}

// take uses up code. It is an error unless the code was given for tool and
// for what, as it is now.
func (c *confirmations) take(code, tool string, what any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.pending[code]
	delete(c.pending, code)
	const again = "Nothing was deleted or changed. Call again without a code to see what it would do now, and get a new one"
	switch {
	case !ok:
		return fmt.Errorf("that code isn't valid: it was used already, or comes from another session. %s", again)
	case d.tool != tool:
		return fmt.Errorf("that code is for %s. %s", d.tool, again)
	case !reflect.DeepEqual(d.what, what):
		return errors.New("that code was for something else: this call names other things, or they have changed since. " + again)
	}
	return nil
}
