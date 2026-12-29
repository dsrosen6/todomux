package connection

import "sync/atomic"

// Saves counts the changes that the app has yet to finish saving, so that
// quitting can wait for them all. A change counts from the moment it is asked
// for until what became of it has been handled: see [widget.Env.Saving]. The
// zero value counts none.
type Saves struct {
	running, failed, uncounted atomic.Int64
}

// Add adds n to the changes that aren't finished.
func (s *Saves) Add(n int) { s.running.Add(int64(n)) }

// Running reports whether any change isn't finished.
func (s *Saves) Running() bool { return s.running.Load() > 0 }

// Failed is how many changes have failed so far, for any reason.
func (s *Saves) Failed() int64 { return s.failed.Load() }

// Uncounted is how many changes were made while none was counted. Quitting
// wouldn't have waited for those, so there should be none: the tests of the app
// check it.
func (s *Saves) Uncounted() int64 { return s.uncounted.Load() }

// change notes that a change reaches the service, with done to call with how it
// went.
func (s *Saves) change() (done func(error)) {
	if !s.Running() {
		s.uncounted.Add(1)
	}
	return func(err error) {
		if err != nil {
			s.failed.Add(1)
		}
	}
}
