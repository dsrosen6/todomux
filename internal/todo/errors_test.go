package todo_test

import (
	"errors"
	"io"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestErrorKinds(t *testing.T) {
	kinds := []error{todo.ErrNotFound, todo.ErrInvalid, todo.ErrConflict}
	for i, err := range []error{
		todo.NotFoundf("task %d: %w", 5, io.EOF),
		todo.Invalidf("task %d: %w", 5, io.EOF),
		todo.Conflictf("task %d: %w", 5, io.EOF),
	} {
		if err.Error() != "task 5: EOF" {
			t.Errorf("message = %q, want it without its kind", err)
		}
		if !errors.Is(err, io.EOF) {
			t.Errorf("%v doesn't wrap its cause", err)
		}
		for j, kind := range kinds {
			if errors.Is(err, kind) != (i == j) {
				t.Errorf("errors.Is(%v, %v) = %t", err, kind, i != j)
			}
		}
	}
}
