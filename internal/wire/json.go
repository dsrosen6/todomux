package wire

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Marshal returns the JSON of a request or a reply. Text that isn't valid
// UTF-8 has the bad bytes replaced, so that one such title doesn't make the
// view it is in unreadable.
//
// The form tells everything apart that a [todo.Service] may: a nil list or
// map is left out or null, an empty one is [] or {}, and an unset field of
// a [todo.TaskPatch] is left out while one set to "" is "".
func Marshal(v any) ([]byte, error) {
	return json.Marshal(v, encoding)
}

// Unmarshal reads a reply into v, ignoring members v has no field for.
func Unmarshal(b []byte, v any) error {
	return json.Unmarshal(b, v, decoding)
}

// UnmarshalRequest reads a request into v. A member v has no field for is
// an error: ignoring it could lose part of what the client asked for.
func UnmarshalRequest(b []byte, v any) error {
	return json.Unmarshal(b, v, decoding, json.RejectUnknownMembers(true))
}

// The types json tags can't describe. A function for an interface type is
// also called for a field of a concrete type implementing it, so the forms
// below are made of types that implement neither todo.Value nor todo.Node.
var (
	encoding = json.JoinOptions(
		json.Deterministic(true),
		json.FormatNilSliceAsNull(true),
		json.FormatNilMapAsNull(true),
		jsontext.AllowInvalidUTF8(true),
		json.WithMarshalers(json.JoinMarshalers(
			json.MarshalToFunc(marshalFloat),
			json.MarshalToFunc(marshalDateOperand),
			json.MarshalToFunc(marshalValue),
			json.MarshalToFunc(marshalNode),
		)))
	decoding = json.WithUnmarshalers(json.JoinUnmarshalers(
		json.UnmarshalFromFunc(unmarshalFloat),
		json.UnmarshalFromFunc(unmarshalDateOperand),
		json.UnmarshalFromFunc(unmarshalValue),
		json.UnmarshalFromFunc(unmarshalNode),
	))
)

// Names of the numbers JSON has none for. A service refuses them in what
// clients send, and a sum that overflows is one.
const (
	nan    = "NaN"
	posInf = "Infinity"
	negInf = "-Infinity"
)

func marshalFloat(enc *jsontext.Encoder, f float64) error {
	switch {
	case math.IsNaN(f):
		return enc.WriteToken(jsontext.String(nan))
	case math.IsInf(f, 1):
		return enc.WriteToken(jsontext.String(posInf))
	case math.IsInf(f, -1):
		return enc.WriteToken(jsontext.String(negInf))
	}
	return enc.WriteToken(jsontext.Float(f))
}

func unmarshalFloat(dec *jsontext.Decoder, f *float64) error {
	if dec.PeekKind() != jsontext.KindString {
		v, err := dec.ReadValue()
		if err != nil {
			return err
		}
		return json.Unmarshal(v, f)
	}
	tok, err := dec.ReadToken()
	if err != nil {
		return err
	}
	switch s := tok.String(); s {
	case nan:
		*f = math.NaN()
	case posInf:
		*f = math.Inf(1)
	case negInf:
		*f = math.Inf(-1)
	default:
		return fmt.Errorf("%q is not a number", s)
	}
	return nil
}

// A value is an object whose one member is named after the value's
// [todo.ColumnType], so that it can be read without its column:
//
//	{"text": "oat"}            {"select": 2}
//	{"number": 1.5}            {"multi_select": [1, 3]}
//	{"checkbox": true}         {"status": 4}
//	{"date": "2026-12-15"}     {"date": "2026-12-15T14:30"}
//
// No value at all is null.
func marshalValue(enc *jsontext.Encoder, v todo.Value) error {
	var form any
	switch v := v.(type) { // a pointer, whatever the interface held
	case *todo.Text:
		form = string(*v)
	case *todo.Number:
		form = float64(*v)
	case *todo.Checkbox:
		form = bool(*v)
	case *todo.Date:
		form = v.String()
	case *todo.Select:
		form = todo.OptionID(*v)
	case *todo.Status:
		form = todo.OptionID(*v)
	case *todo.MultiSelect:
		form = []todo.OptionID(*v)
	default:
		return fmt.Errorf("no JSON form for a %T", v)
	}
	return json.MarshalEncode(enc, map[todo.ColumnType]any{v.Type(): form})
}

func unmarshalValue(dec *jsontext.Decoder, v *todo.Value) error {
	if dec.PeekKind() == jsontext.KindNull {
		*v = nil
		return dec.SkipValue()
	}
	const want = `a value must be an object with one member, such as {"text": "oat"}`
	if dec.PeekKind() != jsontext.KindBeginObject {
		return errors.New(want)
	}
	if _, err := dec.ReadToken(); err != nil {
		return err
	}
	if dec.PeekKind() == jsontext.KindEndObject {
		return errors.New(want)
	}
	name, err := dec.ReadToken()
	if err != nil {
		return err
	}
	if err := unmarshalTyped(dec, todo.ColumnType(name.String()), v); err != nil {
		return err
	}
	end, err := dec.ReadToken()
	if err == nil && end.Kind() != jsontext.KindEndObject {
		return errors.New(want)
	}
	return err
}

// unmarshalTyped reads a value's one member, for a column of type typ.
func unmarshalTyped(dec *jsontext.Decoder, typ todo.ColumnType, v *todo.Value) error {
	switch typ {
	case todo.TypeText:
		return read(dec, func(s string) { *v = todo.Text(s) })
	case todo.TypeNumber:
		return read(dec, func(f float64) { *v = todo.Number(f) })
	case todo.TypeCheckbox:
		return read(dec, func(b bool) { *v = todo.Checkbox(b) })
	case todo.TypeSelect:
		return read(dec, func(id todo.OptionID) { *v = todo.Select(id) })
	case todo.TypeStatus:
		return read(dec, func(id todo.OptionID) { *v = todo.Status(id) })
	case todo.TypeMultiSelect:
		return read(dec, func(ids []todo.OptionID) { *v = todo.MultiSelect(ids) })
	case todo.TypeDate:
		var s string
		if err := json.UnmarshalDecode(dec, &s); err != nil {
			return err
		}
		d, err := todo.ParseDate(s)
		*v = d
		return err
	}
	return fmt.Errorf("unknown value type %q", typ)
}

// read reads a T and hands it to set.
func read[T any](dec *jsontext.Decoder, set func(T)) error {
	var t T
	if err := json.UnmarshalDecode(dec, &t); err != nil {
		return err
	}
	set(t)
	return nil
}

// dateOperand is the wire form of a [todo.DateOperand]: a fixed day,
// {"day": "2026-12-15"}, or a relative one,
// {"relative": "past_days", "offset": 7}.
type dateOperand struct {
	Day      string        `json:"day,omitzero"`
	Relative todo.Relative `json:"relative,omitzero"`
	Offset   int           `json:"offset,omitzero"`
}

func marshalDateOperand(enc *jsontext.Encoder, d todo.DateOperand) error {
	form := dateOperand{Relative: d.Relative, Offset: d.Offset}
	if d.Day != (todo.Date{}) {
		form.Day = d.Day.String()
	}
	return json.MarshalEncode(enc, form)
}

func unmarshalDateOperand(dec *jsontext.Decoder, d *todo.DateOperand) error {
	var form dateOperand
	if err := json.UnmarshalDecode(dec, &form); err != nil {
		return err
	}
	*d = todo.DateOperand{Relative: form.Relative, Offset: form.Offset}
	if form.Day == "" {
		return nil
	}
	var err error
	d.Day, err = todo.ParseDate(form.Day)
	return err
}

// node is the wire form of a [todo.Node], with exactly one member:
//
//	{"split": {"dir": "left-right", "ratio": 0.5, "a": …, "b": …}}
//	{"widget": {"view_id": 3, "title_override": "Today"}}
//
// An empty widget may have a trashed_view_id, which must be sent back.
//
// No node at all is null.
type node struct {
	Split  *split  `json:"split,omitzero"`
	Widget *widget `json:"widget,omitzero"`
}

type split struct {
	Dir   todo.Dir  `json:"dir"`
	Ratio float64   `json:"ratio"`
	A     todo.Node `json:"a"`
	B     todo.Node `json:"b"`
}

type widget struct {
	ViewID        todo.ViewID `json:"view_id,omitzero"`
	TitleOverride string      `json:"title_override,omitzero"`
	Trashed       todo.ViewID `json:"trashed_view_id,omitzero"`
}

func marshalNode(enc *jsontext.Encoder, n todo.Node) error {
	switch n := n.(type) { // a pointer, whatever the interface held
	case *todo.Split:
		return json.MarshalEncode(enc, node{Split: new(split(*n))})
	case *todo.WidgetNode:
		return json.MarshalEncode(enc, node{Widget: new(widget(*n))})
	}
	return fmt.Errorf("no JSON form for a %T", n)
}

func unmarshalNode(dec *jsontext.Decoder, n *todo.Node) error {
	if dec.PeekKind() == jsontext.KindNull {
		*n = nil
		return dec.SkipValue()
	}
	var form node
	if err := json.UnmarshalDecode(dec, &form); err != nil {
		return err
	}
	switch {
	case form.Split != nil && form.Widget == nil:
		*n = todo.Split(*form.Split)
	case form.Widget != nil && form.Split == nil:
		*n = todo.WidgetNode(*form.Widget)
	default:
		return errors.New("a layout node must be either a split or a widget")
	}
	return nil
}
