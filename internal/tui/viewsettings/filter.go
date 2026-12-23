package viewsettings

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/picker"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// The Filter section lists the view's conditions, with the AND/OR toggle
// once there are two. `a` adds a condition and `enter` edits one, each
// through a short series of choices that takes over the form: the column,
// then the operator, then the operand (typed, or ticked option labels).
// `esc` steps back. Columns, by name and type, and labels can be searched. `d` deletes a condition. A condition has no name to change,
// and none can be moved, as their order makes no difference. Every change saves
// at once.

// filterStep is a step of adding or editing a condition.
type filterStep int

const (
	pickColumn filterStep = iota
	pickOperator
	typeOperand
	pickLabels
)

// filterDraft is a condition being added or edited.
type filterDraft struct {
	// index is the condition being edited, or -1 for a new one.
	index int
	step  filterStep
	cond  todo.Condition
	// typed is the operand as last typed, in the typeOperand step.
	typed string
	// back is the form's cursor to return to.
	back int
	// search is of the columns or labels the step lists.
	search search.List
}

// goTo goes to step s, with nothing searched for.
func (d *filterDraft) goTo(s filterStep) { d.step, d.search = s, search.List{} }

// searchable reports whether the open step lists what can be searched, with
// nothing else open.
func (m *Model) searchable() bool {
	if m.draft == nil || m.edit != nil || m.pick != nil {
		return false
	}
	return m.draft.step == pickColumn || m.draft.step == pickLabels && len(m.labelChoices()) > 0
}

// draftContexts is the keymap stack while a condition is being added or
// edited, with no text field open.
func (m *Model) draftContexts() []keymap.Context {
	stack := contexts
	switch m.draft.step {
	case pickColumn:
		stack = filterColumnContexts
	case pickOperator:
		stack = picker.Contexts
	case pickLabels:
		if !m.searchable() {
			return []keymap.Context{keymap.Picker, keymap.List}
		}
		stack = filterLabelContexts
	}
	if m.draft.search.Typing() {
		return append([]keymap.Context{keymap.Searching}, stack...)
	}
	return stack
}

// things names what is listed, columns or labels, for a search that finds none.
func (m *Model) things() string {
	switch {
	case m.draft.step == pickColumn:
		return "columns"
	case m.draft.cond.Op.Categorical():
		return "categories"
	case m.draftType() == todo.TypeStatus:
		return "statuses"
	}
	return "options"
}

// found are the columns or labels listed, as a search reads them.
func (m *Model) found() []search.Row {
	rows := m.active()
	out := make([]search.Row, len(rows))
	for i, r := range rows {
		out[i].Texts = r.found
		if len(r.found) > 0 {
			out[i].Key = r.found[0]
		}
	}
	return out
}

// settle puts the cursor on a column or label that shows.
func (m *Model) settle() {
	if m.searchable() {
		m.cursor = m.draft.search.Settle(m.found(), m.cursor)
	}
}

// draftView renders the open step: what is chosen so far, the search line if
// there is one, and the choices, scrolled under both.
func (m *Model) draftView(width, maxHeight int) string {
	sections := m.draftSections()
	head, choices := sections[0], sections[1]
	lines := []string{m.line(head[0], false, width), ""}
	if m.searchable() {
		lines[1] = m.draft.search.Line(m.env.KeyFor(keymap.FilterItems, m.draftContexts()), width)
		var left []row
		cursor := 0
		for _, i := range m.draft.search.Shown(m.found()) {
			if i == m.cursor {
				cursor = len(left)
			}
			left = append(left, choices[i])
		}
		label := choices[0].label
		if choices = left; len(choices) == 0 {
			choices = []row{{value: widget.Faint.Render(search.NoneMatch(m.things()))}}
		}
		choices[0].label = label
		return m.drawChoices(lines, choices, cursor, width, maxHeight)
	}
	return m.drawChoices(lines, choices, m.cursor, width, maxHeight)
}

// drawChoices renders choices under head, with the cursor on the cursor-th of
// those that take actions.
func (m *Model) drawChoices(head []string, choices []row, cursor, width, maxHeight int) string {
	var lines []string
	var stops []int
	at := 0
	for _, r := range choices {
		on := r.act != nil && len(stops) == cursor
		if on {
			at = len(lines)
		}
		if r.act != nil {
			stops = append(stops, len(lines))
		}
		lines = append(lines, m.line(r, on, width))
	}
	first := m.viewport.Place(at, len(lines), max(1, maxHeight-len(head)), len(head))
	m.viewport.SetStops(stops)
	shown := m.viewport.Scroll().Shown
	return widget.Block(append(head, lines[first:first+shown]...), width, len(head)+shown)
}

// filter is the Filter section.
func (m *Model) filter() []row {
	f := m.view.Filter
	var rows []row
	if len(f.Conditions) > 1 {
		join := row{value: "Match all conditions (AND)", hints: []keymap.Action{keymap.ToggleItem, keymap.AddItem}}
		if f.Join == todo.Or {
			join.value = "Match any condition (OR)"
		}
		join.act = func(a keymap.Action) (tea.Cmd, bool) {
			switch a {
			case keymap.Select, keymap.ToggleItem, keymap.PrevChoice, keymap.NextChoice:
				return m.toggleJoin(), true
			case keymap.AddItem:
				return m.startFilter(-1), true
			}
			return nil, false
		}
		rows = append(rows, join)
	}
	for i, c := range f.Conditions {
		r := row{value: m.describe(c), hints: []keymap.Action{keymap.Select, keymap.DeleteItem, keymap.AddItem}, enter: "edit"}
		r.act = func(a keymap.Action) (tea.Cmd, bool) {
			switch a {
			case keymap.Select:
				if c.Group != nil {
					return widget.ErrorCmd(errors.New("Nested groups can't be edited here")), true
				}
				return m.startFilter(i), true
			case keymap.DeleteItem:
				return m.deleteCondition(i), true
			case keymap.AddItem:
				return m.startFilter(-1), true
			}
			return nil, false
		}
		rows = append(rows, r)
	}
	add := row{value: "+ New condition…", hints: []keymap.Action{keymap.Select}, enter: "new condition"}
	add.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select && a != keymap.AddItem {
			return nil, false
		}
		return m.startFilter(-1), true
	}
	rows = append(rows, add)
	rows[0].label = "Filter"
	return rows
}

// describe renders a condition, such as `Title contains "milk"`. A
// condition on a column the view no longer has is marked.
func (m *Model) describe(c todo.Condition) string {
	if c.Group != nil {
		return fmt.Sprintf("(group of %d)", len(c.Group.Conditions))
	}
	col, ok := m.findColumn(c.Column)
	if !ok {
		return widget.Faint.Render("(column not in this view) " + string(c.Op))
	}
	s := col.Name + " " + c.Op.Label(col.Type)
	if operand := m.operand(c, col.Type); operand != "" {
		s += " " + operand
	}
	return s
}

// operand renders c's operand for a column of type t, "" for none.
func (m *Model) operand(c todo.Condition, t todo.ColumnType) string {
	if !c.Op.TakesOperand() {
		return ""
	}
	switch t {
	case todo.TypeText:
		return strconv.Quote(c.Text)
	case todo.TypeNumber:
		return strconv.FormatFloat(c.Number, 'f', -1, 64)
	case todo.TypeDate:
		if c.Date.Relative != "" {
			return c.Date.String()
		}
		return m.env.Dates.Show(c.Date.Day)
	case todo.TypeSelect, todo.TypeMultiSelect, todo.TypeStatus:
		return strings.Join(c.Labels, ", ")
	}
	return ""
}

// toggleJoin switches the filter between AND and OR.
func (m *Model) toggleJoin() tea.Cmd {
	v := m.view
	v.Filter.Join = todo.Or
	if m.view.Filter.Join == todo.Or {
		v.Filter.Join = todo.And
	}
	return m.save(v)
}

// deleteCondition removes condition i.
func (m *Model) deleteCondition(i int) tea.Cmd {
	v := m.view
	v.Filter.Conditions = slices.Delete(slices.Clone(v.Filter.Conditions), i, i+1)
	return m.save(v)
}

// startFilter starts adding a condition (i < 0) or editing condition i,
// at the column step with the cursor on its column.
func (m *Model) startFilter(i int) tea.Cmd {
	d := &filterDraft{index: i, back: m.cursor}
	if i >= 0 {
		d.cond = m.view.Filter.Conditions[i]
	}
	m.edit = nil
	m.draft = d
	m.cursor = max(0, slices.IndexFunc(m.columnChoices(), func(c todo.ColumnID) bool { return c == d.cond.Column }))
	return nil
}

// columnChoices are the columns a condition can test: Title, then the
// view's columns.
func (m *Model) columnChoices() []todo.ColumnID {
	out := []todo.ColumnID{todo.TitleColumnID}
	for _, c := range m.columns {
		out = append(out, c.ID)
	}
	return out
}

// draftType is the type of the draft's column.
func (m *Model) draftType() todo.ColumnType {
	col, _ := m.findColumn(m.draft.cond.Column)
	return col.Type
}

// draftSections are the rows shown instead of the form while a condition
// is being added or edited: what is chosen so far, then the choices.
func (m *Model) draftSections() [][]row {
	d := m.draft
	title := "New condition"
	if d.index >= 0 {
		title = "Edit condition"
	}
	sofar := ""
	if d.step > pickColumn {
		col, _ := m.findColumn(d.cond.Column)
		sofar = col.Name
		if d.step > pickOperator {
			sofar += " " + d.cond.Op.Label(col.Type)
		}
	}
	head := []row{{label: "Filter", value: title + widget.Faint.Render(": "+sofar+"…")}}
	var choices []row
	switch d.step {
	case pickColumn:
		choices = m.filterColumnRows()
	case pickOperator:
		choices = m.operatorRows()
	case typeOperand:
		choices = m.operandRows()
	case pickLabels:
		choices = m.labelRows()
	}
	return [][]row{head, choices}
}

func (m *Model) filterColumnRows() []row {
	var rows []row
	for _, id := range m.columnChoices() {
		col, _ := m.findColumn(id)
		r := row{value: col.Name + widget.Faint.Render(" · "+col.Type.String()), hints: []keymap.Action{keymap.Select}, found: []string{col.Name, col.Type.String()}}
		r.act = func(a keymap.Action) (tea.Cmd, bool) {
			if a != keymap.Select {
				return nil, false
			}
			d := m.draft
			if id != d.cond.Column {
				d.cond = todo.Condition{Column: id}
			}
			d.goTo(pickOperator)
			m.cursor = max(0, slices.Index(todo.Operators(col.Type), d.cond.Op))
			return nil, true
		}
		rows = append(rows, r)
	}
	rows[0].label = "Column"
	return rows
}

func (m *Model) operatorRows() []row {
	t := m.draftType()
	var rows []row
	for _, op := range todo.Operators(t) {
		r := row{value: op.Label(t), hints: []keymap.Action{keymap.Select}}
		r.act = func(a keymap.Action) (tea.Cmd, bool) {
			if a != keymap.Select {
				return nil, false
			}
			return m.chooseOperator(op, t), true
		}
		rows = append(rows, r)
	}
	if len(rows) > 0 {
		rows[0].label = "Operator"
	}
	return rows
}

// chooseOperator sets the draft's operator and moves on to its operand,
// or saves the condition when it takes none.
func (m *Model) chooseOperator(op todo.Operator, t todo.ColumnType) tea.Cmd {
	d := m.draft
	if d.cond.Op.Categorical() != op.Categorical() {
		d.cond.Labels = nil // statuses and categories don't mix
	}
	d.cond.Op = op
	if !op.TakesOperand() {
		return m.commitFilter()
	}
	m.cursor = 0
	switch t {
	case todo.TypeSelect, todo.TypeMultiSelect, todo.TypeStatus:
		d.goTo(pickLabels)
		if len(d.cond.Labels) > 0 {
			m.cursor = max(0, slices.IndexFunc(m.labelChoices(), func(l string) bool { return strings.EqualFold(l, d.cond.Labels[0]) }))
		}
		return nil
	}
	d.goTo(typeOperand)
	d.typed = ""
	// Editing a condition on the same column starts from its operand.
	if d.index >= 0 && d.index < len(m.view.Filter.Conditions) {
		orig := m.view.Filter.Conditions[d.index]
		// A date range ("this week") only suits "is within", and a
		// single day only the other date operators.
		fits := t != todo.TypeDate || (orig.Op == todo.OpWithin) == (op == todo.OpWithin)
		if orig.Column == d.cond.Column && orig.Op.TakesOperand() && fits {
			d.typed = m.operand(orig, t)
			if t == todo.TypeText {
				d.typed = orig.Text // unquoted
			}
		}
	}
	m.openOperand()
	return nil
}

// openOperand opens the text field for the draft's operand.
func (m *Model) openOperand() {
	m.edit = &editor{field: textfield.New(m.draft.typed), done: m.typedOperand}
}

func (m *Model) operandRows() []row {
	t := m.draftType()
	r := row{label: "Value", value: m.draft.typed, hints: []keymap.Action{keymap.Select}}
	r.act = func(a keymap.Action) (tea.Cmd, bool) {
		if a != keymap.Select {
			return nil, false
		}
		m.openOperand()
		return nil, true
	}
	rows := []row{r}
	if t == todo.TypeDate {
		// Shown below the field, so it stays in view while typing.
		examples := []string{"e.g. " + m.env.Dates.Example(false) + ", today, 3 days ago", "or tomorrow, yesterday, 2 days from now"}
		if m.draft.cond.Op == todo.OpWithin {
			examples = []string{"e.g. this week, last month, past 7 days", "or next week, this month, next 30 days"}
		}
		for _, e := range examples {
			rows = append(rows, row{value: widget.Faint.Render(e)})
		}
	}
	return rows
}

// typedOperand reads the typed operand by the column's type and saves the
// condition. Text that doesn't read keeps the field open with an error;
// empty text just keeps it open.
func (m *Model) typedOperand(text string) tea.Cmd {
	d := m.draft
	if text == "" {
		return nil
	}
	d.typed = text
	switch m.draftType() {
	case todo.TypeText:
		d.cond.Text = text // matched as typed: no trim
	case todo.TypeNumber:
		n, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil {
			return widget.ErrorCmd(fmt.Errorf("%q isn't a number", text))
		}
		if n == 0 {
			n = 0 // "-0" shows as 0 before it is saved too
		}
		d.cond.Number = n
	case todo.TypeDate:
		date, err := m.dateOperand(text, d.cond.Op == todo.OpWithin)
		if err != nil {
			return widget.ErrorCmd(err)
		}
		d.cond.Date = date
	}
	m.edit = nil
	return m.commitFilter()
}

// dateOperand reads a typed Date operand: a relative date in words, such
// as "today" or "this week", or else a fixed date in the configured
// format. within says the operator is "is within", which takes a range
// and only a range.
func (m *Model) dateOperand(text string, within bool) (todo.DateOperand, error) {
	if rel, ok := todo.ParseRelative(text); ok {
		switch {
		case within && !rel.IsRange():
			return todo.DateOperand{}, fmt.Errorf("%q is one day: is within takes a range such as this week or past 7 days", rel)
		case !within && rel.IsRange():
			return todo.DateOperand{}, fmt.Errorf("%q is a range: only is within takes one", rel)
		}
		return rel, nil
	}
	if within {
		return todo.DateOperand{}, fmt.Errorf("%q isn't a range: try this, last or next week or month, or past or next N days", text)
	}
	day, err := m.env.Dates.Parse(strings.TrimSpace(text))
	if err != nil {
		return todo.DateOperand{}, err
	}
	return todo.DateOperand{Day: day.DateOnly()}, nil
}

// labelChoices are the option labels of the draft's column, in order
// (for a Status, its statuses, or its categories' names when the
// operator tests categories), then any label the condition has that no
// option does.
func (m *Model) labelChoices() []string {
	var out []string
	add := func(l string) {
		if !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, l) }) {
			out = append(out, l)
		}
	}
	col, _ := m.findColumn(m.draft.cond.Column)
	switch {
	case m.draft.cond.Op.Categorical():
		for _, k := range col.Categories {
			add(k.Name)
		}
	case col.Type == todo.TypeStatus:
		for _, s := range col.Statuses() {
			add(s.Label)
		}
	default:
		for _, o := range col.Options {
			add(o.Label)
		}
	}
	for _, l := range m.draft.cond.Labels {
		add(l)
	}
	return out
}

func (m *Model) labelRows() []row {
	d := m.draft
	choices := m.labelChoices()
	heading, none := "Options", "This column has no options"
	switch {
	case d.cond.Op.Categorical():
		heading = "Categories"
	case m.draftType() == todo.TypeStatus:
		heading, none = "Statuses", "This column has no statuses"
	}
	if len(choices) == 0 {
		return []row{{label: heading, value: widget.Faint.Render(none)}}
	}
	var rows []row
	for _, l := range choices {
		ticked := slices.ContainsFunc(d.cond.Labels, func(c string) bool { return strings.EqualFold(c, l) })
		r := row{value: "[ ] " + l, hints: []keymap.Action{keymap.ToggleItem, keymap.Select}, found: []string{l}}
		if ticked {
			r.value = "[x] " + l
		}
		r.act = func(a keymap.Action) (tea.Cmd, bool) {
			switch a {
			case keymap.ToggleItem:
				m.toggleLabel(l)
				return nil, true
			case keymap.Select:
				if len(d.cond.Labels) == 0 {
					m.toggleLabel(l)
				}
				return m.commitFilter(), true
			}
			return nil, false
		}
		rows = append(rows, r)
	}
	rows[0].label = heading
	return rows
}

// toggleLabel ticks or unticks a label of the draft, keeping the ticked
// labels in the order of the choices.
func (m *Model) toggleLabel(l string) {
	d := m.draft
	if i := slices.IndexFunc(d.cond.Labels, func(c string) bool { return strings.EqualFold(c, l) }); i >= 0 {
		d.cond.Labels = slices.Delete(slices.Clone(d.cond.Labels), i, i+1)
		return
	}
	var labels []string
	for _, c := range m.labelChoices() {
		if strings.EqualFold(c, l) || slices.ContainsFunc(d.cond.Labels, func(t string) bool { return strings.EqualFold(t, c) }) {
			labels = append(labels, c)
		}
	}
	d.cond.Labels = labels
}

// commitFilter saves the draft's condition into the filter and returns to
// the form. Only the operand its operator uses is kept.
func (m *Model) commitFilter() tea.Cmd {
	d := m.draft
	c := todo.Condition{Column: d.cond.Column, Op: d.cond.Op}
	if c.Op.TakesOperand() {
		switch m.draftType() {
		case todo.TypeText:
			c.Text = d.cond.Text
		case todo.TypeNumber:
			c.Number = d.cond.Number
		case todo.TypeDate:
			c.Date = d.cond.Date
		case todo.TypeSelect, todo.TypeMultiSelect, todo.TypeStatus:
			c.Labels = d.cond.Labels
		}
	}
	v := m.view
	v.Filter.Conditions = slices.Clone(v.Filter.Conditions)
	if d.index < 0 || d.index >= len(v.Filter.Conditions) {
		v.Filter.Conditions = append(v.Filter.Conditions, c)
	} else {
		v.Filter.Conditions[d.index] = c
	}
	m.draft, m.cursor = nil, d.back
	return m.save(v)
}

// filterBack steps the draft back one step, leaving it from the first.
func (m *Model) filterBack() {
	d := m.draft
	m.edit = nil
	switch d.step {
	case pickColumn:
		m.draft, m.cursor = nil, d.back
	case pickOperator:
		d.goTo(pickColumn)
		m.cursor = max(0, slices.IndexFunc(m.columnChoices(), func(c todo.ColumnID) bool { return c == d.cond.Column }))
	default:
		d.goTo(pickOperator)
		m.cursor = max(0, slices.Index(todo.Operators(m.draftType()), d.cond.Op))
	}
}
