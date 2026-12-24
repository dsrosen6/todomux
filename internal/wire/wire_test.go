package wire_test

import (
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

// roundTrip returns v after a trip over the wire, and its JSON.
func roundTrip[T any](t *testing.T, v T) (T, string) {
	t.Helper()
	b, err := wire.Marshal(v)
	if err != nil {
		t.Fatalf("Marshal(%+v): %v", v, err)
	}
	var got T
	if err := wire.UnmarshalRequest(b, &got); err != nil {
		t.Fatalf("UnmarshalRequest(%s): %v", b, err)
	}
	return got, string(b)
}

// goName matches an object member named as Go names fields.
var goName = regexp.MustCompile(`"[A-Z]\w*":`)

// wantSame fails unless v comes back from the wire deeply equal, with
// every member named by a json tag.
func wantSame[T any](t *testing.T, v T) {
	t.Helper()
	got, text := roundTrip(t, v)
	if !reflect.DeepEqual(got, v) {
		t.Errorf("round trip of %T:\n got %#v\nwant %#v\nJSON %s", v, got, v, text)
	}
	if m := goName.FindString(text); m != "" {
		t.Errorf("%T's JSON has the member %s: its field needs a json tag\nJSON %s", v, m, text)
	}
}

// fill sets every field of v, and of what it holds, to something other
// than its zero value. Groups of filter conditions stop nesting at depth 0.
func fill(t *testing.T, v reflect.Value, depth int) {
	t.Helper()
	switch v.Type() {
	case reflect.TypeFor[time.Time]():
		v.Set(reflect.ValueOf(time.Date(2026, 12, 18, 9, 30, 15, 123456789, time.UTC)))
		return
	case reflect.TypeFor[todo.Date]():
		v.Set(reflect.ValueOf(todo.NewDateTime(2026, 12, 18, 9, 30)))
		return
	case reflect.TypeFor[todo.Value]():
		v.Set(reflect.ValueOf(todo.MultiSelect{2, 1}))
		return
	case reflect.TypeFor[todo.Node]():
		v.Set(reflect.ValueOf(todo.Split{Dir: todo.TopBottom, Ratio: 0.25,
			A: todo.WidgetNode{ViewID: 3, TitleOverride: "Today"},
			B: todo.Split{Dir: todo.LeftRight, Ratio: 1.0 / 3, A: todo.WidgetNode{Trashed: 5, TitleOverride: "Gone"}, B: todo.WidgetNode{ViewID: 4}}}))
		return
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString("a \"b\"\n<é>")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int64:
		v.SetInt(math.MaxInt64 - 1) // more than a float64 holds exactly
	case reflect.Float64:
		v.SetFloat(0.1)
	case reflect.Pointer:
		if depth > 0 {
			v.Set(reflect.New(v.Type().Elem()))
			fill(t, v.Elem(), depth-1)
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		fill(t, v.Index(0), depth)
		fill(t, v.Index(1), depth)
	case reflect.Map:
		key, elem := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		fill(t, key, depth)
		fill(t, elem, depth)
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(key, elem)
	case reflect.Struct:
		for i := range v.NumField() {
			fill(t, v.Field(i), depth)
		}
	default:
		t.Fatalf("fill doesn't know %s", v.Type())
	}
}

func filled[T any](t *testing.T) T {
	t.Helper()
	var v T
	fill(t, reflect.ValueOf(&v).Elem(), 2)
	return v
}

// TestEveryField shows that no field of what crosses the wire is lost,
// including one added later.
func TestEveryField(t *testing.T) {
	wantSame(t, filled[todo.Collection](t))
	wantSame(t, filled[todo.Column](t))
	wantSame(t, filled[todo.Task](t))
	wantSame(t, filled[todo.TaskPatch](t))
	wantSame(t, filled[todo.TaskRun](t))
	wantSame(t, filled[todo.Default](t))
	wantSame(t, filled[todo.View](t))
	wantSame(t, filled[todo.ViewResult](t))
	wantSame(t, filled[todo.TaskQuery](t))
	wantSame(t, filled[todo.Canvas](t))
	wantSame(t, filled[todo.Event](t))
	wantSame(t, filled[todo.TrashEntry](t))
	wantSame(t, filled[wire.TrashRequest](t))
	wantSame(t, filled[wire.UpdateTaskRequest](t))
	wantSame(t, filled[wire.FindTasksRequest](t))
	wantSame(t, filled[wire.RenameBuiltInRequest](t))
}

func TestZeroValues(t *testing.T) {
	wantSame(t, todo.Collection{})
	wantSame(t, todo.Column{})
	wantSame(t, todo.Task{})
	wantSame(t, todo.TaskPatch{})
	wantSame(t, todo.Default{})
	wantSame(t, todo.View{})
	wantSame(t, todo.ViewResult{})
	wantSame(t, todo.TaskQuery{})
	wantSame(t, todo.Canvas{})
	wantSame(t, todo.Event{})
	wantSame(t, todo.TrashEntry{})
	wantSame(t, []todo.Collection(nil))
	wantSame(t, []todo.Collection{})
}

func TestNilAndEmptyDiffer(t *testing.T) {
	// In CreateTask a nil value means "start empty" and a missing one
	// "start with the default".
	wantSame(t, todo.Task{Values: map[todo.ColumnID]todo.Value{}})
	wantSame(t, todo.Task{Values: map[todo.ColumnID]todo.Value{1: nil, 2: todo.Text("x")}})
	wantSame(t, todo.TaskPatch{Title: new(""), Body: new("")})
	wantSame(t, todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{}, Clear: []todo.ColumnID{}})
	wantSame(t, todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{3: nil}, Clear: []todo.ColumnID{4}})
	wantSame(t, todo.Column{Options: []todo.Option{}, Categories: []todo.Category{{Statuses: []todo.Option{}}}})
	wantSame(t, todo.ViewResult{Tasks: []todo.Task{}, Number: new(0.0)})
	// A group whose conditions have all gone with their columns.
	wantSame(t, todo.View{Filter: todo.Filter{Conditions: []todo.Condition{{Group: &todo.Filter{}}}}})
}

func TestValues(t *testing.T) {
	tests := []struct {
		v    todo.Value
		want string
	}{
		{nil, `null`},
		{todo.Text("oat\nmilk"), `{"text":"oat\nmilk"}`},
		{todo.Text(""), `{"text":""}`},
		{todo.Number(1.5), `{"number":1.5}`},
		{todo.Number(0), `{"number":0}`},
		{todo.Number(math.Copysign(0, -1)), `{"number":-0}`},
		{todo.Number(math.MaxFloat64), `{"number":1.7976931348623157e+308}`},
		{todo.Number(math.Inf(1)), `{"number":"Infinity"}`},
		{todo.Number(math.Inf(-1)), `{"number":"-Infinity"}`},
		{todo.Checkbox(true), `{"checkbox":true}`},
		{todo.Checkbox(false), `{"checkbox":false}`},
		{todo.NewDate(2026, 12, 15), `{"date":"2026-12-15"}`},
		{todo.NewDateTime(2026, 12, 15, 0, 0), `{"date":"2026-12-15T00:00"}`},
		{todo.Date{}, `{"date":"0001-01-01"}`},
		{todo.Select(2), `{"select":2}`},
		{todo.Status(4), `{"status":4}`},
		{todo.MultiSelect{3, 1}, `{"multi_select":[3,1]}`},
		{todo.MultiSelect{}, `{"multi_select":[]}`},
		{todo.MultiSelect(nil), `{"multi_select":null}`},
	}
	for _, tt := range tests {
		task := todo.Task{Values: map[todo.ColumnID]todo.Value{7: tt.v}}
		got, text := roundTrip(t, task)
		if !reflect.DeepEqual(got, task) {
			t.Errorf("round trip of %#v = %#v", tt.v, got.Values[7])
		}
		if !strings.Contains(text, `{"7":`+tt.want+`}`) {
			t.Errorf("JSON of %#v = %s, want it to hold %s", tt.v, text, tt.want)
		}
	}
	got, _ := roundTrip(t, todo.Default{Value: todo.Number(math.NaN())})
	if n, ok := got.Value.(todo.Number); !ok || !math.IsNaN(float64(n)) {
		t.Errorf("round trip of NaN = %#v", got.Value)
	}
}

func TestLayoutJSON(t *testing.T) {
	_, text := roundTrip(t, todo.Canvas{ID: 1, Name: "Main", Root: todo.Split{Dir: todo.LeftRight, Ratio: 0.5,
		A: todo.WidgetNode{ViewID: 3}, B: todo.WidgetNode{}}})
	want := `{"id":1,"name":"Main","root":{"split":{"dir":"left-right","ratio":0.5,"a":{"widget":{"view_id":3}},"b":{"widget":{}}}}}`
	if text != want {
		t.Errorf("canvas JSON =\n%s\nwant\n%s", text, want)
	}
	// A service refuses a split with no children, so it must arrive as one.
	wantSame(t, todo.Canvas{Root: todo.Split{}})
}

func TestFilterJSON(t *testing.T) {
	f := todo.Filter{Join: todo.Or, Conditions: []todo.Condition{
		{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "milk"},
		{Column: 4, Op: todo.OpIs, Date: todo.DateOperand{Relative: todo.RelDay}},
		{Column: 4, Op: todo.OpBefore, Date: todo.DateOperand{Day: todo.NewDate(2026, 12, 15)}},
		{Group: &todo.Filter{Join: todo.And, Conditions: []todo.Condition{{Column: 5, Op: todo.OpAnyOf, Labels: []string{"Urgent"}}}}},
	}}
	wantSame(t, todo.View{Filter: f})
	wantSame(t, todo.View{Filter: todo.Filter{Join: todo.And}})
	_, text := roundTrip(t, f)
	want := `{"join":"or","conditions":[{"column":-2,"op":"contains","text":"milk"},` +
		`{"column":4,"op":"is","date":{"relative":"today"}},` +
		`{"column":4,"op":"before","date":{"day":"2026-12-15"}},` +
		`{"group":{"join":"and","conditions":[{"column":5,"op":"any_of","labels":["Urgent"]}]}}]}`
	if text != want {
		t.Errorf("filter JSON =\n%s\nwant\n%s", text, want)
	}
}

func TestInvalidUTF8IsReplaced(t *testing.T) {
	got, _ := roundTrip(t, todo.Task{Title: "a\xffb"})
	if got.Title != "a\uFFFDb" {
		t.Errorf("title = %q, want the bad byte replaced", got.Title)
	}
}

func TestMalformed(t *testing.T) {
	for _, tt := range []struct {
		into any
		json string
	}{
		{new(todo.Task), `{"values":{"1":"oat"}}`},
		{new(todo.Task), `{"values":{"1":{}}}`},
		{new(todo.Task), `{"values":{"1":{"text":"a","number":1}}}`},
		{new(todo.Task), `{"values":{"1":{"colour":"red"}}}`},
		{new(todo.Task), `{"values":{"1":{"number":"many"}}}`},
		{new(todo.Task), `{"values":{"1":{"date":"tomorrow"}}}`},
		{new(todo.Task), `{"values":{"x":null}}`},
		{new(todo.Canvas), `{"root":{}}`},
		{new(todo.Canvas), `{"root":{"split":{"a":null,"b":null},"widget":{}}}`},
		{new(todo.Task), `{"title":"a","colour":"red"}`},
		{new(todo.Task), `{"title":"a"} {}`},
		{new(todo.Task), `{"title":`},
	} {
		if err := wire.UnmarshalRequest([]byte(tt.json), tt.into); err == nil {
			t.Errorf("UnmarshalRequest(%s) = %+v, want an error", tt.json, tt.into)
		}
	}
	var task todo.Task
	if err := wire.Unmarshal([]byte(`{"title":"a","colour":"red"}`), &task); err != nil || task.Title != "a" {
		t.Errorf("a reply with an unknown member gave %+v, %v; want it ignored", task, err)
	}
}

func TestErrors(t *testing.T) {
	for _, sentinel := range []error{todo.ErrNotFound, todo.ErrInvalid, todo.ErrConflict, todo.ErrLocked} {
		orig := fmt.Errorf("view %q: %w", "Today", sentinel)
		sent := wire.ErrorOf(orig)
		body, err := wire.MarshalError(sent)
		if err != nil {
			t.Fatal(err)
		}
		got := fmt.Errorf("saving: %w", wire.UnmarshalError(sent.Status(), body))
		if want := "saving: " + orig.Error(); got.Error() != want {
			t.Errorf("error over the wire = %q, want %q", got, want)
		}
		for _, other := range []error{todo.ErrNotFound, todo.ErrInvalid, todo.ErrConflict, todo.ErrLocked, wire.ErrUnauthorized} {
			if errors.Is(got, other) != (other == sentinel) {
				t.Errorf("errors.Is(%q, %q) = %v", got, other, other != sentinel)
			}
		}
	}

	e := wire.ErrorOf(errors.New("disk /secret/path is full"))
	if e.Status() != http.StatusInternalServerError || strings.Contains(e.Message, "secret") {
		t.Errorf("an unexpected error went out as %d %q", e.Status(), e.Message)
	}
	if e := wire.UnmarshalError(http.StatusBadGateway, []byte("<html>")); e.Error() != "unexpected reply: 502 Bad Gateway" || e.Unwrap() != nil {
		t.Errorf("a reply from something else = %q wrapping %v", e, e.Unwrap())
	}
}

func TestOptions(t *testing.T) {
	zone := func(name string) *time.Location {
		loc, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		return loc
	}
	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		in   todo.QueryOptions
		want wire.Options
	}{
		{"none", todo.QueryOptions{}, wire.Options{WeekStart: "sunday"}},
		{"named", todo.QueryOptions{Zone: zone("America/New_York"), WeekStart: time.Monday}, wire.Options{Zone: "America/New_York", WeekStart: "monday"}},
		{"UTC", todo.QueryOptions{Zone: time.UTC}, wire.Options{Zone: "UTC", WeekStart: "sunday"}},
		{"unnamed", todo.QueryOptions{Zone: time.FixedZone("", 5*3600+1800)}, wire.Options{Zone: "+05:30", WeekStart: "sunday"}},
		{"unknown name", todo.QueryOptions{Zone: time.FixedZone("Mars", -3*3600)}, wire.Options{Zone: "-03:00", WeekStart: "sunday"}},
		{"misleading name", todo.QueryOptions{Zone: time.FixedZone("EST", 10*3600)}, wire.Options{Zone: "+10:00", WeekStart: "sunday"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := wire.OptionsOf(tt.in, now)
			if got != tt.want {
				t.Fatalf("OptionsOf = %+v, want %+v", got, tt.want)
			}
			back, err := got.QueryOptions()
			if err != nil {
				t.Fatal(err)
			}
			if back.WeekStart != tt.in.WeekStart {
				t.Errorf("week start = %v, want %v", back.WeekStart, tt.in.WeekStart)
			}
			if (back.Zone == nil) != (tt.in.Zone == nil) {
				t.Fatalf("zone = %v, want %v", back.Zone, tt.in.Zone)
			}
			if back.Zone != nil {
				const clock = "2006-01-02 15:04 -0700"
				if got, want := now.In(back.Zone).Format(clock), now.In(tt.in.Zone).Format(clock); got != want {
					t.Errorf("in the zone it is %s, want %s", got, want)
				}
			}
		})
	}

	// Local names whatever zone the reader is in, so it never goes.
	if got := wire.OptionsOf(todo.QueryOptions{Zone: time.Local}, now).Zone; strings.EqualFold(got, "Local") {
		t.Errorf("time.Local went as %q", got)
	}
	for _, o := range []wire.Options{
		{Zone: "Local", WeekStart: "monday"},
		{Zone: "local", WeekStart: "monday"},
		{Zone: "localtime", WeekStart: "monday"},
		{Zone: "Mars/Olympus", WeekStart: "monday"},
		{Zone: "../../etc/passwd", WeekStart: "monday"},
		{Zone: "+5", WeekStart: "monday"},
		{Zone: "+99:00", WeekStart: "monday"},
		{Zone: "UTC"},
		{Zone: "UTC", WeekStart: "someday"},
	} {
		if q, err := o.QueryOptions(); !errors.Is(err, todo.ErrInvalid) {
			t.Errorf("%+v.QueryOptions() = %+v, %v; want ErrInvalid", o, q, err)
		}
	}
}

func TestEventStream(t *testing.T) {
	want := []todo.Event{
		{Kind: todo.TaskUpdated, CollectionID: 1, TaskIDs: []todo.TaskID{7, 8}},
		{Kind: todo.Resync},
		{Kind: todo.CanvasDeleted, CanvasID: 2},
	}
	var b strings.Builder
	for _, e := range want {
		if err := errors.Join(wire.WriteKeepAlive(&b), wire.WriteEvent(&b, e)); err != nil {
			t.Fatal(err)
		}
	}
	r := wire.NewEventReader(strings.NewReader(b.String()))
	for _, w := range want {
		if got, err := r.Next(); err != nil || !reflect.DeepEqual(got, w) {
			t.Errorf("Next = %+v, %v; want %+v", got, err, w)
		}
	}
	if e, err := r.Next(); err != io.EOF {
		t.Errorf("Next at the end = %+v, %v; want io.EOF", e, err)
	}
}

func TestToken(t *testing.T) {
	h := http.Header{}
	if got := wire.Token(h); got != "" {
		t.Errorf("Token with none = %q", got)
	}
	wire.SetToken(h, "s3cret")
	if got := wire.Token(h); got != "s3cret" {
		t.Errorf("Token = %q, want s3cret", got)
	}
	h.Set("Authorization", "Basic s3cret")
	if got := wire.Token(h); got != "" {
		t.Errorf("Token of another scheme = %q, want none", got)
	}
}
