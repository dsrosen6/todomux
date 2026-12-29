package demo

import (
	"fmt"

	"github.com/dsrosen6/todomux/internal/todo"
)

// when is an optional day relative to today.
type when struct {
	set  bool
	days int
}

// in is the day n days from today: in(0) is today, in(-2) two days ago.
func in(n int) when { return when{set: true, days: n} }

// dateOf is the date w names, with no time of day, or an empty value.
func (s *seeder) dateOf(w when) todo.Value {
	if !w.set {
		return nil
	}
	return s.day(w.days)
}

// inbox is the collection a first launch makes, with a few loose tasks
// and its Checklist view, checked with its Done box.
func (s *seeder) inbox() {
	c := s.collection("Inbox")
	done := s.done(c.ID)
	for _, t := range []struct {
		title   string
		checked bool
	}{
		{"Call the dentist to move Thursday's appointment", false},
		{"Renew passport: check the photo rules first, the old one was rejected", false},
		{"Reply to Jo about the cabin weekend", false},
		{"Back up the laptop before the OS update", true},
		{"Look into standing desks under $400", false},
		{"Cancel the streaming subscription nobody uses", true},
		{"Pick up the dry cleaning", false},
		{"Send Grandma the photos from the birthday dinner", false},
	} {
		s.task(c.ID, t.title, map[todo.ColumnID]todo.Value{done.ID: todo.Checkbox(t.checked)})
	}
	s.view(todo.View{Name: "Inbox", Type: todo.ViewChecklist, Collection: c.ID})
}

// workItem is one task of the Work collection.
type workItem struct {
	title  string
	status string // "" takes the collection default, To do
	// priority "" takes the collection default, Medium.
	priority     string
	tags         []string
	due          when
	meet         when // the Scheduled date, at hour:minute
	hour, minute int
	estimate     float64
	billable     bool
	owner        string
	body         string
}

// work is the big collection: enough tasks that its lists overflow, and
// every column type, so its "All work" Table scrolls sideways, with Task
// and Status pinned.
func (s *seeder) work() {
	c := s.collection("Work")
	s.renameBuiltIn(c.ID, todo.TitleColumnID, "Task")
	s.deleteColumn(s.done(c.ID).ID) // Status says when a task is done
	cats := todo.DefaultCategories()
	cats[1].Statuses = append(cats[1].Statuses, colored("In review", todo.ColorPurple))
	status := s.column(c.ID, todo.Column{Name: "Status", Type: todo.TypeStatus, Categories: cats})
	priority := s.column(c.ID, todo.Column{Name: "Priority", Type: todo.TypeSelect,
		Options: []todo.Option{colored("Urgent", todo.ColorRed), colored("High", todo.ColorOrange), colored("Medium", todo.ColorYellow), colored("Low", todo.ColorGray)}})
	tags := s.column(c.ID, todo.Column{Name: "Tags", Type: todo.TypeMultiSelect,
		Options: options("Backend", "Frontend", "Docs", "Ops", "Design", "Bug", "Meeting")})
	due := s.column(c.ID, todo.Column{Name: "Due", Type: todo.TypeDate, Overdue: true})
	scheduled := s.column(c.ID, todo.Column{Name: "Scheduled", Type: todo.TypeDate, HasTime: true})
	estimate := s.column(c.ID, todo.Column{Name: "Estimate", Type: todo.TypeNumber})
	billable := s.column(c.ID, todo.Column{Name: "Billable", Type: todo.TypeCheckbox})
	owner := s.column(c.ID, todo.Column{Name: "Owner", Type: todo.TypeText})
	s.setDefault(status, todo.Default{Value: s.status(status, "To do")})
	s.setDefault(priority, todo.Default{Value: s.sel(priority, "Medium")})

	tasks := map[string]todo.Task{}
	for _, w := range workItems {
		values := map[todo.ColumnID]todo.Value{
			due.ID:      s.dateOf(w.due),
			estimate.ID: nil,
			billable.ID: todo.Checkbox(w.billable),
			owner.ID:    todo.Text(w.owner),
		}
		if w.status != "" {
			values[status.ID] = s.status(status, w.status)
		}
		if w.priority != "" {
			values[priority.ID] = s.sel(priority, w.priority)
		}
		if len(w.tags) > 0 {
			values[tags.ID] = s.multi(tags, w.tags...)
		}
		if w.meet.set {
			values[scheduled.ID] = s.at(w.meet.days, w.hour, w.minute)
		}
		if w.estimate != 0 {
			values[estimate.ID] = todo.Number(w.estimate)
		}
		tasks[w.title] = s.taskWithBody(c.ID, w.title, w.body, values)
	}
	// The text new tasks' bodies start with, set after the seeded tasks
	// so that only tasks added in the demo get it.
	s.setBodyDefault(c.ID, "Context:\n\nDone when:")

	// Edits after creation, so Updated differs from Created.
	for _, u := range []struct{ title, to string }{
		{"Rotate the staging database credentials", "Done"},
		{"Review Priya's pagination PR", "Done"},
		{"Draft the Q1 roadmap one-pager", "Doing"},
		{"Migrate the billing cron jobs to the scheduler", "In review"},
	} {
		s.update(tasks[u.title], todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{status.ID: s.status(status, u.to)}})
	}

	complete := s.category(status, todo.CategoryComplete)
	s.setCheck(c.ID, todo.Check{Column: status.ID, Category: complete})
	open := todo.Condition{Column: status.ID, Op: todo.OpNotInCategory, Labels: []string{todo.CategoryComplete}}
	// Open work sits in a narrow widget: its titles wrap in full.
	s.view(todo.View{
		Name: "Open work", Type: todo.ViewChecklist, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{open}},
		Sorts:  []todo.Sort{{Column: priority.ID}, {Column: due.ID}},
		Check:  todo.Check{Column: status.ID, Category: complete},
	}.WithWrap(todo.TitleColumnID, todo.WrapFull))
	all := todo.View{
		Name: "All work", Type: todo.ViewTable, Collection: c.ID,
		Columns: append(show(status, priority, due, scheduled, estimate, billable, owner, tags),
			body, todo.ColumnEntry{Column: todo.CreatedColumnID}, todo.ColumnEntry{Column: todo.UpdatedColumnID}),
		Pin:   status.ID,
		Check: todo.Check{Column: status.ID, Category: complete},
	}
	// The body (Notes) wraps up to three lines, line breaks and all, and
	// Tags in full.
	s.view(all.WithWidth(todo.BodyColumnID, 40).WithWrap(todo.BodyColumnID, 3).WithWrap(tags.ID, todo.WrapFull))
	s.view(todo.View{
		Name: "Due this week", Type: todo.ViewTable, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{{Column: due.ID, Op: todo.OpWithin,
			Date: todo.DateOperand{Relative: todo.RelWeek}}}},
		Sorts:   []todo.Sort{{Column: due.ID}, {Column: priority.ID}},
		Columns: append(show(due, status, priority, owner, estimate), hide(tags, scheduled, billable)...),
		Check:   todo.Check{Column: status.ID, Status: s.opt(status, "Done")},
	})
	s.view(todo.View{
		Name: "Overdue", Type: todo.ViewChecklist, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{open,
			{Column: due.ID, Op: todo.OpBefore, Date: todo.DateOperand{Relative: todo.RelDay}}}},
		Sorts: []todo.Sort{{Column: due.ID}},
		Check: todo.Check{Column: status.ID, Status: s.opt(status, "Done")},
	})
	s.view(todo.View{
		Name: "Recently changed", Type: todo.ViewTable, Collection: c.ID,
		Sorts: []todo.Sort{{Column: todo.UpdatedColumnID, Desc: true}},
		Columns: append(show(status), append(hide(priority, tags, due, scheduled, estimate, billable, owner),
			todo.ColumnEntry{Column: todo.UpdatedColumnID}, todo.ColumnEntry{Column: todo.CreatedColumnID})...),
		Check: todo.Check{Column: status.ID, Category: complete},
	})
	s.view(todo.View{
		Name: "Hours left", Type: todo.ViewNumber, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{open}},
		Number: todo.NumberSettings{Aggregate: todo.AggSum, Column: estimate.ID, Title: "Hours left", Suffix: " h"},
	})
	s.view(todo.View{
		Name: "Done this week", Type: todo.ViewNumber, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{
			{Column: status.ID, Op: todo.OpAnyOf, Labels: []string{"Done"}},
			{Column: todo.UpdatedColumnID, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelPastDays, Offset: 7}},
		}},
		Number: todo.NumberSettings{Aggregate: todo.AggCount, Title: "Done in the past 7 days"},
	})
	// On no canvas: marked unused in Work's Collection settings.
	s.view(todo.View{
		Name: "Billable", Type: todo.ViewTable, Collection: c.ID,
		Filter:  todo.Filter{Conditions: []todo.Condition{{Column: billable.ID, Op: todo.OpChecked}}},
		Sorts:   []todo.Sort{{Column: owner.ID}},
		Columns: append(show(owner, estimate, status), hide(priority, tags, due, scheduled, billable)...),
		Check:   todo.Check{Column: status.ID, Category: complete},
	})
	s.view(todo.View{
		Name: "Meetings", Type: todo.ViewChecklist, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{{Column: tags.ID, Op: todo.OpAnyOf, Labels: []string{"Meeting"}}}},
		Sorts:  []todo.Sort{{Column: scheduled.ID}},
		Check:  todo.Check{Column: status.ID, Category: complete},
	})
	s.view(todo.View{
		Name: "Unassigned", Type: todo.ViewChecklist, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{open, {Column: owner.ID, Op: todo.OpEmpty}}},
		Sorts:  []todo.Sort{{Column: priority.ID}},
		Check:  todo.Check{Column: status.ID, Category: complete},
	})
}

var workItems = []workItem{
	{title: "Fix login redirect loop on Safari when third-party cookies are blocked", status: "Doing", priority: "Urgent",
		tags: []string{"Frontend", "Bug"}, due: in(0), estimate: 3, billable: true, owner: "Sam",
		body: "Repro:\n1. Open a private window and log in.\n2. Press back right after the SSO token refresh.\n3. The page bounces between /login and /home until the tab is closed.\n\n" +
			"Safari only so far: Chrome and Firefox with third-party cookies blocked are fine. The HAR file is on the support ticket; " +
			"the loop starts when the refresh response sets the cookie on the old domain."},
	{title: "Write release notes for 2.4", status: "Doing", priority: "High", tags: []string{"Docs"},
		due: in(1), estimate: 2, owner: "Maya"},
	{title: "Rotate the staging database credentials", priority: "High", tags: []string{"Ops"},
		due: in(-1), estimate: 1, owner: "Lee"},
	{title: "Review Priya's pagination PR", status: "In review", tags: []string{"Backend"}, due: in(0), estimate: 1, owner: "Alex",
		body: "The PR: https://example.com/api/pull/412. Check that the last page (the empty one) has no next link."},
	{title: "Draft the Q1 roadmap one-pager", tags: []string{"Docs"}, due: in(4), estimate: 4, owner: "Alex",
		body: "Three themes at most. Lead with the reliability work; sales keeps asking about SSO."},
	{title: "Migrate the billing cron jobs to the scheduler", status: "Doing", priority: "High", tags: []string{"Backend", "Ops"},
		due: in(2), estimate: 6, billable: true, owner: "Lee",
		body: "Keep the old crontab disabled, not deleted, until a full month has run on the scheduler."},
	{title: "Weekly sync with design", tags: []string{"Meeting", "Design"}, meet: in(1), hour: 10, minute: 0, estimate: 1},
	{title: "1:1 with Maya", tags: []string{"Meeting"}, meet: in(2), hour: 14, minute: 30, estimate: 0.5},
	{title: "Quarterly planning", priority: "High", tags: []string{"Meeting"}, meet: in(8), hour: 9, minute: 30,
		due: in(8), estimate: 3, body: "Bring the incident numbers and the hiring plan."},
	{title: "Investigate the 502s from the image proxy", status: "Doing", priority: "Urgent", tags: []string{"Ops", "Bug"},
		due: in(-2), estimate: 4, billable: true, owner: "Sam",
		body: "Spikes every day at 09:00 UTC. Suspect the cache warmer; it fans out to every region at once."},
	{title: "Update the onboarding checklist for new engineers", priority: "Low", tags: []string{"Docs"}, due: in(12), estimate: 2},
	{title: "Add rate limiting to the public API", priority: "High", tags: []string{"Backend"}, due: in(6), estimate: 8,
		billable: true, owner: "Priya"},
	{title: "Dark mode for the settings page", priority: "Low", tags: []string{"Frontend", "Design"}, estimate: 5, owner: "Ana"},
	{title: "Remove the feature flag for the new editor", tags: []string{"Frontend"}, due: in(3), estimate: 1, owner: "Ana"},
	{title: "Upgrade Postgres from 15 to 17 on the reporting replica", tags: []string{"Ops"}, due: in(20), estimate: 6,
		owner: "Lee", body: "Dry run on a snapshot first. pg_upgrade --link needs the same filesystem."},
	{title: "Write the postmortem for last Tuesday's outage", status: "Doing", priority: "High", tags: []string{"Docs", "Ops"},
		due: in(-3), estimate: 3, owner: "Sam"},
	{title: "Accessibility pass on the checkout form", tags: []string{"Frontend", "Design"}, due: in(10), estimate: 4,
		billable: true, owner: "Ana", body: "Labels on every input, error text tied with aria-describedby, focus order."},
	{title: "Answer the security questionnaire from Northwind", priority: "High", tags: []string{"Docs"}, due: in(5),
		estimate: 3, billable: true, owner: "Alex"},
	{title: "Profile the slow search endpoint", tags: []string{"Backend"}, estimate: 3, owner: "Priya"},
	{title: "Set up alerts for disk usage on the build agents", priority: "Low", tags: []string{"Ops"}, estimate: 1},
	{title: "Replace the date picker with the native input on mobile", tags: []string{"Frontend"}, due: in(14), estimate: 2},
	{title: "Clean up unused S3 buckets", priority: "Low", tags: []string{"Ops"}, owner: "Lee"},
	{title: "Write API docs for the webhooks beta", tags: []string{"Docs", "Backend"}, due: in(9), estimate: 4, owner: "Priya"},
	{title: "Demo the new reporting dashboard to support", tags: []string{"Meeting"}, meet: in(3), hour: 16, minute: 0,
		due: in(3), estimate: 1, owner: "Maya"},
	{title: "Fix the flaky checkout end-to-end test that times out on CI about one run in five", status: "In review",
		tags: []string{"Frontend", "Bug"}, due: in(1), estimate: 2, owner: "Ana"},
	{title: "Decide on a logging vendor", tags: []string{"Ops"}, due: in(15), estimate: 2,
		body: "Shortlist: keep what we have, or move to the managed one. Cost per GB matters more than features."},
	{title: "Interview: senior backend candidate", tags: []string{"Meeting"}, meet: in(0), hour: 15, minute: 0, estimate: 1},
	{title: "Hand over on-call notes", priority: "Low", tags: []string{"Ops", "Docs"}, due: in(-5), estimate: 0.5, owner: "Sam"},
	{title: "Tidy up the README", priority: "Low", tags: []string{"Docs"}},
	{title: "Spike: offline support in the mobile app", tags: []string{"Frontend"}, estimate: 8,
		body: "Timebox to two days. Question to answer: can we queue writes without a full sync engine?"},
	{title: "Order a new monitor for Ana", priority: "Low", due: in(7)},
	{title: "Plan the team offsite", tags: []string{"Meeting"}, due: in(25), estimate: 3, owner: "Maya"},
	{title: "Audit admin roles in the internal tools", priority: "High", tags: []string{"Ops"}, due: in(-1), estimate: 2,
		owner: "Lee"},
	{title: "Ship CSV export for invoices", status: "Done", tags: []string{"Backend"}, due: in(-6), estimate: 5,
		billable: true, owner: "Priya"},
	{title: "Move the marketing site to the new CDN", status: "Done", tags: []string{"Ops"}, due: in(-8), estimate: 3, owner: "Lee"},
	{title: "Redesign the empty states", status: "Done", tags: []string{"Design", "Frontend"}, due: in(-4), estimate: 6,
		owner: "Ana"},
	{title: "Fix timezone bug in the weekly digest email", status: "Done", priority: "High", tags: []string{"Backend", "Bug"},
		due: in(-2), estimate: 2, billable: true, owner: "Sam"},
	{title: "Retro for the 2.3 release", status: "Done", tags: []string{"Meeting"}, meet: in(-7), hour: 11, minute: 0, estimate: 1},
	{title: "Update the status page copy", status: "Done", priority: "Low", tags: []string{"Docs"}, due: in(-3), estimate: 0.5},
	{title: "Upgrade Go and rebuild the base images", status: "Done", tags: []string{"Ops", "Backend"}, due: in(-9), estimate: 2,
		owner: "Lee"},
	{title: "Write the hiring scorecard for the frontend role", status: "Done", tags: []string{"Docs"}, due: in(-5),
		estimate: 2, owner: "Maya"},
	{title: "Prototype the bulk edit toolbar", status: "Done", tags: []string{"Frontend", "Design"}, estimate: 4, owner: "Ana"},
	{title: "Rebuild the search index after the schema change", status: "Done", tags: []string{"Backend", "Ops"},
		due: in(-1), estimate: 1, owner: "Priya"},
	{title: "Evaluate GraphQL for the mobile API", status: "Cancelled", tags: []string{"Backend"}, estimate: 5,
		body: "Dropped: the REST endpoints cover what mobile needs, and nobody wants to run two APIs."},
	{title: "Translate the help center into German", status: "Cancelled", priority: "Low", tags: []string{"Docs"}},
	{title: "Respond to the pen test findings", status: "To do", priority: "Urgent", tags: []string{"Ops", "Backend"},
		due: in(2), estimate: 6, billable: true, owner: "Lee",
		body: "Two mediums (missing HSTS on the old domain, verbose errors on /export), the rest informational."},
	{title: "Pair with Sam on the queue retry logic", tags: []string{"Backend", "Meeting"}, meet: in(1), hour: 13, minute: 0,
		estimate: 2, owner: "Priya"},
	{title: "Collect feedback on the new navigation", tags: []string{"Design"}, due: in(11), estimate: 2, owner: "Ana"},
}

// home is a small collection with a relative date default.
func (s *seeder) home() {
	c := s.collection("Home")
	done := s.done(c.ID)
	room := s.column(c.ID, todo.Column{Name: "Room", Type: todo.TypeSelect,
		Options: options("Kitchen", "Bathroom", "Living room", "Bedroom", "Garden", "Garage")})
	due := s.column(c.ID, todo.Column{Name: "Due", Type: todo.TypeDate, Overdue: true})
	cost := s.column(c.ID, todo.Column{Name: "Cost", Type: todo.TypeNumber})
	s.setDefault(due, todo.Default{Day: "sat"})

	for _, t := range []struct {
		title, room string
		due         when
		cost        float64
		done        bool
		body        string
	}{
		{"Fix the dripping kitchen tap", "Kitchen", in(1), 18.5, false, "Needs a 1/2\" washer; the old one is in the junk drawer."},
		{"Clean the gutters before the rain", "Garden", in(3), 0, false, ""},
		{"Replace the smoke alarm batteries", "Bedroom", in(0), 12, false, ""},
		{"Repaint the bathroom ceiling", "Bathroom", in(16), 64.99, false, "Mould-resistant paint, satin. Open the window for a day after."},
		{"Book the boiler service", "", in(-2), 95, false, ""},
		{"Hang the shelves in the living room", "Living room", in(5), 42, false, ""},
		{"Sort out the garage", "Garage", when{}, 0, false, "Donate the old bike, sell the tile cutter."},
		{"Plant the tulip bulbs", "Garden", in(-4), 23.4, true, ""},
		{"Descale the kettle", "Kitchen", in(-1), 0, true, ""},
		{"Get a quote for the fence", "Garden", in(9), 0, false, ""},
		{"Vacuum the car", "Garage", when{}, 0, false, ""},
		{"Order blackout curtains", "Bedroom", in(2), 120, false, ""},
	} {
		s.taskWithBody(c.ID, t.title, t.body, map[todo.ColumnID]todo.Value{
			done.ID: todo.Checkbox(t.done),
			room.ID: s.sel(room, t.room),
			due.ID:  s.dateOf(t.due),
			cost.ID: number(t.cost),
		})
	}

	s.view(todo.View{
		Name: "Home", Type: todo.ViewTable, Collection: c.ID,
		Sorts:   []todo.Sort{{Column: done.ID}, {Column: due.ID}},
		Columns: show(due, room, cost),
	})
	s.view(todo.View{
		Name: "Still to spend", Type: todo.ViewNumber, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{{Column: done.ID, Op: todo.OpUnchecked}}},
		Number: todo.NumberSettings{Aggregate: todo.AggSum, Column: cost.ID, Title: "Still to spend", Prefix: "$"},
	})
	s.view(todo.View{ // on no canvas
		Name: "Chores", Type: todo.ViewChecklist, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{{Column: done.ID, Op: todo.OpUnchecked}}},
		Sorts:  []todo.Sort{{Column: due.ID}},
	})
}

// number is a Number value, or an empty value for 0.
func number(n float64) todo.Value {
	if n == 0 {
		return nil
	}
	return todo.Number(n)
}

// reading has no Checkbox column and its own status categories.
func (s *seeder) reading() {
	c := s.collection("Reading")
	s.renameBuiltIn(c.ID, todo.TitleColumnID, "Book")
	s.deleteColumn(s.done(c.ID).ID)
	shelf := s.column(c.ID, todo.Column{Name: "Shelf", Type: todo.TypeStatus, Categories: []todo.Category{
		{Name: "Want to read", Statuses: []todo.Option{colored("Queued", todo.ColorGray)}},
		{Name: "Reading", Statuses: []todo.Option{colored("Reading", todo.ColorBlue)}},
		{Name: "Finished", Statuses: []todo.Option{colored("Read", todo.ColorGreen), colored("Abandoned", todo.ColorRed)}},
	}})
	author := s.column(c.ID, todo.Column{Name: "Author", Type: todo.TypeText})
	genre := s.column(c.ID, todo.Column{Name: "Genre", Type: todo.TypeMultiSelect,
		Options: options("Fiction", "Non-fiction", "Sci-fi", "History", "Tech", "Biography")})
	pages := s.column(c.ID, todo.Column{Name: "Pages", Type: todo.TypeNumber})
	rating := s.column(c.ID, todo.Column{Name: "Rating", Type: todo.TypeNumber})
	finished := s.column(c.ID, todo.Column{Name: "Finished", Type: todo.TypeDate})
	quote := s.column(c.ID, todo.Column{Name: "Quote", Type: todo.TypeText})
	s.setDefault(shelf, todo.Default{Value: s.status(shelf, "Queued")})

	// A Text value of several lines, and a few bodies: what each book
	// was like.
	quotes := map[string]string{
		"Piranesi":                  "The Beauty of the House is immeasurable;\nits Kindness infinite.",
		"Thinking in Systems":       "You can't navigate well in an interconnected world\nif you keep your eyes on the short term.",
		"The Left Hand of Darkness": "Light is the left hand of darkness.",
	}
	bodies := map[string]string{
		"Project Hail Mary": "Fast and funny, a little too pleased with itself.\nRocky is the best part.",
		"The Power Broker: Robert Moses and the Fall of New York": "Up to the parkways chapter.\n\n" +
			"Reading a chapter a week: it is long, but never slow.",
		"The Dawn of Everything": "Gave up halfway: interesting claims, too many of them.",
	}
	for _, b := range []struct {
		title, author, shelf string
		genre                []string
		pages, rating        float64
		finished             when
	}{
		{"The Left Hand of Darkness", "Ursula K. Le Guin", "Read", []string{"Fiction", "Sci-fi"}, 304, 5, in(-40)},
		{"A Philosophy of Software Design", "John Ousterhout", "Read", []string{"Non-fiction", "Tech"}, 190, 4, in(-12)},
		{"The Power Broker: Robert Moses and the Fall of New York", "Robert A. Caro", "Reading",
			[]string{"Non-fiction", "Biography", "History"}, 1336, 0, when{}},
		{"Project Hail Mary", "Andy Weir", "Read", []string{"Fiction", "Sci-fi"}, 476, 4.5, in(-3)},
		{"Designing Data-Intensive Applications", "Martin Kleppmann", "Reading", []string{"Non-fiction", "Tech"}, 616, 0, when{}},
		{"Piranesi", "Susanna Clarke", "Queued", []string{"Fiction"}, 272, 0, when{}},
		{"The Dawn of Everything", "David Graeber, David Wengrow", "Abandoned", []string{"Non-fiction", "History"}, 704, 2, when{}},
		{"Sea of Tranquility", "Emily St. John Mandel", "Queued", []string{"Fiction", "Sci-fi"}, 272, 0, when{}},
		{"Thinking in Systems", "Donella H. Meadows", "Read", []string{"Non-fiction"}, 240, 4, in(-75)},
		{"Tomorrow, and Tomorrow, and Tomorrow", "Gabrielle Zevin", "Queued", []string{"Fiction"}, 416, 0, when{}},
		{"The Soul of a New Machine", "Tracy Kidder", "Read", []string{"Non-fiction", "Tech", "History"}, 293, 5, in(-110)},
		{"Klara and the Sun", "Kazuo Ishiguro", "", []string{"Fiction"}, 303, 0, when{}},
		{"Working in Public", "Nadia Eghbal", "Queued", []string{"Non-fiction", "Tech"}, 0, 0, when{}},
	} {
		values := map[todo.ColumnID]todo.Value{
			author.ID:   todo.Text(b.author),
			genre.ID:    s.multi(genre, b.genre...),
			pages.ID:    number(b.pages),
			rating.ID:   number(b.rating),
			finished.ID: s.dateOf(b.finished),
			quote.ID:    todo.Text(quotes[b.title]),
		}
		if b.shelf != "" {
			values[shelf.ID] = s.status(shelf, b.shelf)
		}
		s.taskWithBody(c.ID, b.title, bodies[b.title], values)
	}

	s.view(todo.View{
		Name: "Reading list", Type: todo.ViewChecklist, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{{Column: shelf.ID, Op: todo.OpNotInCategory, Labels: []string{"Finished"}}}},
		Sorts:  []todo.Sort{{Column: shelf.ID, Desc: true}, {Column: todo.TitleColumnID}},
	})
	s.view(todo.View{
		Name: "Books", Type: todo.ViewTable, Collection: c.ID,
		Sorts:   []todo.Sort{{Column: rating.ID, Desc: true}, {Column: todo.TitleColumnID}},
		Columns: append(show(author, shelf, rating, finished, genre, pages), hide(quote)...),
	})
	s.view(todo.View{
		Name: "Average rating", Type: todo.ViewNumber, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{{Column: shelf.ID, Op: todo.OpAnyOf, Labels: []string{"Read"}}}},
		Number: todo.NumberSettings{Aggregate: todo.AggAvg, Column: rating.ID, Title: "Average rating", Suffix: " / 5"},
	})
	s.view(todo.View{ // on no canvas
		Name: "Finished books", Type: todo.ViewTable, Collection: c.ID,
		Filter:  todo.Filter{Conditions: []todo.Condition{{Column: shelf.ID, Op: todo.OpInCategory, Labels: []string{"Finished"}}}},
		Sorts:   []todo.Sort{{Column: finished.ID, Desc: true}},
		Columns: append(show(finished, rating, author), hide(shelf, genre, pages, quote)...),
	})
	// Last, so that the views above keep no check of their own: Reading
	// list is a Checklist without boxes, and a view added in the demo has
	// them.
	s.setCheck(c.ID, todo.Check{Column: shelf.ID, Category: s.category(shelf, "Finished")})
}

// groceries is a shopping list sorted by aisle.
func (s *seeder) groceries() {
	c := s.collection("Groceries")
	done := s.done(c.ID)
	aisle := s.column(c.ID, todo.Column{Name: "Aisle", Type: todo.TypeSelect,
		Options: []todo.Option{colored("Produce", todo.ColorGreen), colored("Bakery", todo.ColorOrange), colored("Dairy", todo.ColorBlue),
			colored("Pantry", todo.ColorYellow), colored("Frozen", todo.ColorPurple), colored("Household", todo.ColorNone)}})
	qty := s.column(c.ID, todo.Column{Name: "Qty", Type: todo.TypeNumber})

	for _, g := range []struct {
		title, aisle string
		qty          float64
		got          bool
	}{
		{"Bananas", "Produce", 6, false},
		{"Spinach", "Produce", 1, true},
		{"Lemons", "Produce", 3, false},
		{"Sourdough loaf", "Bakery", 1, false},
		{"Oat milk, the barista one in the blue carton", "Dairy", 2, false},
		{"Greek yoghurt", "Dairy", 1, true},
		{"Cheddar", "Dairy", 1, false},
		{"Chickpeas", "Pantry", 4, false},
		{"Basmati rice", "Pantry", 1, false},
		{"Coffee beans", "Pantry", 1, true},
		{"Frozen peas", "Frozen", 1, false},
		{"Washing-up liquid", "Household", 1, false},
		{"Bin bags", "Household", 0, false},
		// Checked off with no aisle, it is in no view: the collection
		// browser finds it.
		{"Birthday candles", "", 0, true},
	} {
		s.task(c.ID, g.title, map[todo.ColumnID]todo.Value{
			done.ID:  todo.Checkbox(g.got),
			aisle.ID: s.sel(aisle, g.aisle),
			qty.ID:   number(g.qty),
		})
	}

	s.view(todo.View{
		Name: "Groceries", Type: todo.ViewChecklist, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{{Column: aisle.ID, Op: todo.OpNotEmpty}}},
		Sorts:  []todo.Sort{{Column: aisle.ID}},
	})
	s.view(todo.View{
		Name: "Items left", Type: todo.ViewNumber, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{{Column: done.ID, Op: todo.OpUnchecked}}},
		Number: todo.NumberSettings{Title: "Items left"},
	})
	s.view(todo.View{ // on no canvas
		Name: "Shopping list", Type: todo.ViewTable, Collection: c.ID,
		Filter:  todo.Filter{Conditions: []todo.Condition{{Column: done.ID, Op: todo.OpUnchecked}}},
		Sorts:   []todo.Sort{{Column: aisle.ID}},
		Columns: show(aisle, qty),
	})
}

// canvases lays the views out. Main opens first; Books, Billable,
// Meetings, Unassigned, Chores, Finished books and Shopping list are on
// no canvas, to be found from an empty widget or the palette and marked
// unused in their collections' settings. Home is locked, and so is the view
// Reading list on it.
func (s *seeder) canvases() {
	s.canvas("Main", beside(0.5,
		stacked(0.4, s.widget("Inbox"), s.widget("Open work")),
		stacked(0.65, s.widget("Due this week"),
			beside(0.5, s.widget("Hours left"), s.widget("Done this week")))))
	latest := s.widget("Recently changed")
	latest.TitleOverride = "Latest changes"
	s.canvas("Planning", beside(0.62,
		s.widget("All work"),
		stacked(0.5, s.widget("Overdue"), latest)))
	home := s.canvas("Home", beside(0.4,
		stacked(0.75, s.widget("Groceries"), s.widget("Items left")),
		stacked(0.5, s.widget("Home"),
			beside(0.6, s.widget("Reading list"), stacked(0.5, s.widget("Average rating"), s.widget("Still to spend"))))))
	s.lock(home, s.views["Reading list"])
}

// trash deletes a few things, so that the Trash has one of every kind: the
// Done columns of Work and Reading are there too.
func (s *seeder) trash() {
	old := s.collection("Garage sale")
	for _, title := range []string{"Price the old bike", "Borrow two folding tables", "Put up signs"} {
		s.task(old.ID, title, nil)
	}
	s.view(todo.View{Name: "Garage sale", Type: todo.ViewChecklist, Collection: old.ID})
	stray := s.task(old.ID, "Cancel the newspaper", nil)
	scratch := s.canvas("Scratch", s.widget("Garage sale"))
	home := s.views["Chores"].Collection
	task := s.task(home, "Buy a fax machine", nil)
	view := s.view(todo.View{Name: "Someday", Type: todo.ViewTable, Collection: home})
	if s.err != nil {
		return
	}
	for _, err := range []error{
		s.svc.DeleteTask(s.ctx, stray.ID), // hidden until its collection is restored
		s.svc.DeleteTask(s.ctx, task.ID),
		s.svc.DeleteView(s.ctx, view.ID),
		s.svc.DeleteCanvas(s.ctx, scratch.ID),
		s.svc.DeleteCollection(s.ctx, old.ID),
	} {
		if err != nil {
			s.fail(fmt.Errorf("filling the Trash: %w", err))
		}
	}
}
