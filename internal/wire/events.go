package wire

import (
	"bufio"
	"bytes"
	"fmt"
	"io"

	"github.com/dsrosen6/todomux/internal/todo"
)

// WriteEvent writes e to an event stream: a server-sent event with the
// [todo.Event]'s JSON as its data.
//
//	data: {"kind":"task.updated","collection_id":1,"task_ids":[7]}
func WriteEvent(w io.Writer, e todo.Event) error {
	b, err := Marshal(e)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "data: %s\n\n", b) // JSON has no line breaks
	return err
}

// WriteKeepAlive writes a comment to an event stream, which readers skip.
func WriteKeepAlive(w io.Writer) error {
	_, err := io.WriteString(w, ": keep-alive\n\n")
	return err
}

// An EventReader reads the events [WriteEvent] writes.
type EventReader struct {
	r *bufio.Reader
}

// NewEventReader returns a reader of the event stream r.
func NewEventReader(r io.Reader) *EventReader {
	return &EventReader{bufio.NewReader(r)}
}

// Next waits for the next event, skipping comments. Its error is
// [io.EOF] when the server ended the stream.
func (r *EventReader) Next() (todo.Event, error) {
	for {
		line, err := r.r.ReadBytes('\n')
		if err != nil {
			return todo.Event{}, err
		}
		data, ok := bytes.CutPrefix(line, []byte("data: "))
		if !ok {
			continue // a comment, or the blank line ending an event
		}
		var e todo.Event
		if err := Unmarshal(data, &e); err != nil {
			return todo.Event{}, fmt.Errorf("reading an event: %w", err)
		}
		return e, nil
	}
}
