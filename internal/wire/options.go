package wire

import (
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // zones by name, on machines without a zone database

	"github.com/dsrosen6/todomux/internal/todo"
)

// Options is the wire form of [todo.QueryOptions]:
//
//	{"zone": "America/New_York", "week_start": "monday"}
type Options struct {
	// Zone is the client's time zone: an IANA name, or where it has none
	// an offset from UTC such as "-05:00", which can't follow daylight
	// saving changes. Left out, it is the service's own zone.
	Zone string `json:"zone,omitzero"`
	// WeekStart is a day of the week in English, such as "monday". It is
	// required: [time.Weekday]'s zero value is Sunday, so a client that
	// forgot it would otherwise get a wrong answer instead of an error.
	WeekStart string `json:"week_start"`
}

const offsetLayout = "-07:00"

// OptionsOf returns the wire form of o. A zone that isn't in the zone
// database under its own name goes as its offset at now. [time.Local] is
// such a zone: a client that knows its machine's zone by name should give
// that instead.
func OptionsOf(o todo.QueryOptions, now time.Time) Options {
	return Options{Zone: zoneName(o.Zone, now), WeekStart: strings.ToLower(o.WeekStart.String())}
}

func zoneName(loc *time.Location, now time.Time) string {
	if loc == nil {
		return ""
	}
	_, offset := now.In(loc).Zone()
	// A fixed zone may be called anything, such as "EST" in Sydney, so a
	// name counts only if it gives the same time.
	if named, err := loadZone(loc.String()); err == nil {
		if _, o := now.In(named).Zone(); o == offset {
			return loc.String()
		}
	}
	return now.In(loc).Format(offsetLayout)
}

// QueryOptions returns the options o stands for. A zone or week start that
// can't be read is [todo.ErrInvalid].
func (o Options) QueryOptions() (todo.QueryOptions, error) {
	var q todo.QueryOptions
	ok := false
	for d := time.Sunday; d <= time.Saturday; d++ {
		if strings.EqualFold(d.String(), o.WeekStart) {
			q.WeekStart, ok = d, true
		}
	}
	if !ok {
		return todo.QueryOptions{}, fmt.Errorf("week_start %q: want a day of the week such as monday: %w", o.WeekStart, todo.ErrInvalid)
	}
	if o.Zone == "" { // LoadLocation would give UTC
		return q, nil
	}
	var err error
	if q.Zone, err = loadZone(o.Zone); err != nil {
		return todo.QueryOptions{}, fmt.Errorf("time zone %q: want an IANA name such as Europe/Paris, or an offset such as +02:00: %w", o.Zone, todo.ErrInvalid)
	}
	return q, nil
}

// loadZone returns the zone with the given name, or offset from UTC.
func loadZone(name string) (*time.Location, error) {
	switch strings.ToLower(name) {
	case "", "local", "localtime":
		// Whatever zone the machine reading it is in.
		return nil, fmt.Errorf("%q is no particular zone", name)
	}
	if name[0] == '+' || name[0] == '-' {
		t, err := time.Parse(offsetLayout, name)
		if err != nil {
			return nil, err
		}
		_, offset := t.Zone()
		return time.FixedZone(name, offset), nil
	}
	return time.LoadLocation(name)
}
