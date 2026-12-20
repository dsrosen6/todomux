package todotest

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// colored is an option to add: a label and a color, "" for none given.
func colored(label string, c todo.Color) todo.Option { return todo.Option{Label: label, Color: c} }

// colorsOf returns the colors of opts in order.
func colorsOf(opts []todo.Option) []todo.Color {
	out := make([]todo.Color, len(opts))
	for i, o := range opts {
		out[i] = o.Color
	}
	return out
}

func testColors(t *testing.T, newService func(t *testing.T) todo.Service) {
	const (
		none, gray, red, orange    = todo.ColorNone, todo.ColorGray, todo.ColorRed, todo.ColorOrange
		yellow, green, blue        = todo.ColorYellow, todo.ColorGreen, todo.ColorBlue
		purple, pink, unset, bogus = todo.ColorPurple, todo.ColorPink, todo.Color(""), todo.Color("teal")
	)
	setup := func(t *testing.T) (todo.Service, todo.Collection) {
		t.Helper()
		svc := newService(t)
		return svc, mustCreateBare(t, svc, "Work")
	}
	// wantColors fails unless c's options or statuses have these colors, as
	// returned and as listed.
	wantColors := func(t *testing.T, svc todo.Service, c todo.Column, want ...todo.Color) {
		t.Helper()
		for how, got := range map[string]todo.Column{"returned": c, "listed": mustColumn(t, svc, c.ID)} {
			if got := colorsOf(slices.Concat(got.Options, got.Statuses())); !slices.Equal(got, want) {
				t.Errorf("%s colors = %v, want %v", how, got, want)
			}
		}
	}
	update := func(t *testing.T, svc todo.Service, c todo.Column) todo.Column {
		t.Helper()
		got, err := svc.UpdateColumn(t.Context(), c)
		if err != nil {
			t.Fatalf("UpdateColumn: %v", err)
		}
		return got
	}
	sel := func(t *testing.T, svc todo.Service, coll todo.Collection, opts ...todo.Option) todo.Column {
		t.Helper()
		return mustAddColumnWith(t, svc, todo.Column{CollectionID: coll.ID, Name: "Size", Type: todo.TypeSelect, Options: opts})
	}

	t.Run("NewOptionsTakeTheLeastUsed", func(t *testing.T) {
		for _, typ := range []todo.ColumnType{todo.TypeSelect, todo.TypeMultiSelect} {
			svc, coll := setup(t)
			c := mustAddColumnWith(t, svc, todo.Column{CollectionID: coll.ID, Name: "Tags", Type: typ, Options: labels("1", "2", "3", "4", "5", "6", "7", "8", "9", "10")})
			wantColors(t, svc, c, blue, green, orange, purple, pink, yellow, red, gray, blue, green)
			// Two blues and greens are left: of the others, orange is first.
			c.Options = append(c.Options, labels("11")...)
			c = update(t, svc, c)
			wantColors(t, svc, c, blue, green, orange, purple, pink, yellow, red, gray, blue, green, orange)
			// A color whose options have gone is free again.
			c.Options = append(slices.Delete(c.Options, 3, 4), labels("12")...)
			wantColors(t, svc, update(t, svc, c), blue, green, orange, pink, yellow, red, gray, blue, green, orange, purple)
		}
	})

	t.Run("GivenColorsStay", func(t *testing.T) {
		svc, coll := setup(t)
		// Those given count first, wherever they are, and none counts for
		// nothing.
		c := sel(t, svc, coll, colored("a", unset), colored("b", blue), colored("c", none), colored("d", unset), colored("e", red))
		wantColors(t, svc, c, green, blue, none, orange, red)
		c.Options = append(c.Options, colored("f", none), colored("g", red), colored("h", unset))
		wantColors(t, svc, update(t, svc, c), green, blue, none, orange, red, none, red, purple)
	})

	t.Run("ExistingOptionsStayAsTheyAre", func(t *testing.T) {
		svc, coll := setup(t)
		c := sel(t, svc, coll, colored("a", red), colored("b", none), colored("c", pink))
		// Renamed, moved and with no color given.
		c.Options = []todo.Option{{ID: 3, Label: "C"}, {ID: 2, Label: "b"}, {ID: 1, Label: "A"}}
		c = update(t, svc, c)
		wantColors(t, svc, c, pink, none, red)
		// Only none takes a color away.
		c.Options[0].Color, c.Options[1].Color = none, yellow
		wantColors(t, svc, update(t, svc, c), none, yellow, red)
	})

	t.Run("Rejects", func(t *testing.T) {
		svc, coll := setup(t)
		c := sel(t, svc, coll, colored("a", red))
		for _, bad := range []todo.Color{bogus, "Red", " "} {
			c := c
			c.Options = []todo.Option{{ID: 1, Label: "a", Color: bad}}
			if _, err := svc.UpdateColumn(t.Context(), c); !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("UpdateColumn with color %q: error = %v, want ErrInvalid", bad, err)
			}
			_, err := svc.AddColumn(t.Context(), todo.Column{CollectionID: coll.ID, Name: "Stage", Type: todo.TypeStatus,
				Categories: []todo.Category{{Name: "Open", Statuses: []todo.Option{colored("New", bad)}}}})
			if !errors.Is(err, todo.ErrInvalid) {
				t.Errorf("AddColumn with color %q: error = %v, want ErrInvalid", bad, err)
			}
		}
		wantColors(t, svc, c, red)
	})

	t.Run("Statuses", func(t *testing.T) {
		svc, coll := setup(t)
		c := mustAddColumn(t, svc, coll.ID, "Status", todo.TypeStatus)
		wantColors(t, svc, c, gray, blue, green, red)

		// One takes the color of its category's first, even placed before
		// it, and of the least used where there is none.
		c.Categories[0].Statuses = append(labels("Idea"), c.Categories[0].Statuses...)
		c.Categories[2].Statuses = append(c.Categories[2].Statuses, colored("Shipped", unset), colored("Dropped", pink))
		c.Categories = append(c.Categories, todo.Category{Name: "Paused", Statuses: labels("Waiting", "On hold")}, todo.Category{Name: "Empty"})
		c = update(t, svc, c)
		wantColors(t, svc, c, gray, gray, blue, green, red, green, pink, orange, orange)

		// A plain one too.
		c.Categories[1].Statuses[0].Color = none
		c.Categories[1].Statuses = append(c.Categories[1].Statuses, labels("Testing")...)
		c.Categories[4].Statuses = labels("Later")
		c = update(t, svc, c)
		wantColors(t, svc, c, gray, gray, none, none, green, red, green, pink, orange, orange, blue)

		// Moving to another category keeps the color.
		moved := c.Categories[3].Statuses[0]
		c.Categories[3].Statuses = c.Categories[3].Statuses[1:]
		c.Categories[0].Statuses = append([]todo.Option{{ID: moved.ID, Label: "Parked"}}, c.Categories[0].Statuses...)
		wantColors(t, svc, update(t, svc, c), orange, gray, gray, none, none, green, red, green, pink, orange, blue)
	})

	t.Run("OwnCategories", func(t *testing.T) {
		svc, coll := setup(t)
		c := mustAddColumnWith(t, svc, todo.Column{CollectionID: coll.ID, Name: "Stage", Type: todo.TypeStatus, Categories: []todo.Category{
			{Name: "Open", Statuses: labels("New", "Asked")},
			{Name: "Shut", Statuses: []todo.Option{colored("Won", unset), colored("Lost", blue)}},
		}})
		wantColors(t, svc, c, green, green, orange, blue)
	})

	t.Run("ChangeType", func(t *testing.T) {
		svc, coll := setup(t)
		c := sel(t, svc, coll, colored("a", pink), colored("b", none))
		change := func(to todo.Column) todo.Column {
			t.Helper()
			to.ID = c.ID
			got, err := svc.ChangeColumnType(t.Context(), to)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		// Its options go with their colors, and it starts as a new column.
		wantColors(t, svc, change(todo.Column{Type: todo.TypeStatus}), gray, blue, green, red)
		wantColors(t, svc, change(todo.Column{Type: todo.TypeMultiSelect, Options: []todo.Option{{ID: 1, Label: "a"}, {ID: 2, Label: "b", Color: none}, {Label: "c"}}}), blue, none, green)
	})

	t.Run("CallersColumnStays", func(t *testing.T) {
		svc, coll := setup(t)
		opts := labels("a", "b")
		cats := []todo.Category{{Name: "Open", Statuses: labels("New")}}
		sel(t, svc, coll, opts...)
		mustAddColumnWith(t, svc, todo.Column{CollectionID: coll.ID, Name: "Stage", Type: todo.TypeStatus, Categories: cats})
		if !reflect.DeepEqual(opts, labels("a", "b")) || !reflect.DeepEqual(cats[0].Statuses, labels("New")) {
			t.Errorf("the column given was changed: %+v, %+v", opts, cats)
		}
	})

	t.Run("TrashKeepsThem", func(t *testing.T) {
		svc, coll := setup(t)
		c := sel(t, svc, coll, colored("a", pink), colored("b", none))
		mustDelete(t, svc, c.ID)
		mustRestore(t, svc, c.ID)
		wantColors(t, svc, c, pink, none)
		mustDelete(t, svc, coll.ID)
		mustRestore(t, svc, coll.ID)
		wantColors(t, svc, c, pink, none)
	})

	t.Run("Event", func(t *testing.T) {
		svc, coll := setup(t)
		c := sel(t, svc, coll, colored("a", pink))
		events := svc.Subscribe(t.Context())
		c.Options[0].Color = red
		update(t, svc, c)
		wantEvent(t, events, todo.Event{Kind: todo.ColumnUpdated, CollectionID: coll.ID})
	})
}
