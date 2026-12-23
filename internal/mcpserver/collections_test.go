package mcpserver_test

import (
	"strings"
	"testing"
)

func TestMoveCollections(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		for _, name := range []string{"A", "B", "C", "D"} {
			a.ask("create_collection", object{"name": name})
		}
		order := func(want string) {
			t.Helper()
			var names []string
			for _, c := range list(a.ask("list_collections", nil), "collections") {
				names = append(names, c["name"].(string))
			}
			if got := strings.Join(names, " "); got != want {
				t.Errorf("list_collections has them in the order %s, want %s", got, want)
			}
		}
		order("A B C D")

		a.ask("edit_collection", object{"collection": "D", "before": "a"})
		order("D A B C")
		a.ask("edit_collection", object{"collection": "D", "before": nil})
		order("A B C D")
		a.ask("edit_collection", object{"collection": "D", "before": nil}) // there already
		order("A B C D")

		// The whole order, as the description says.
		for _, name := range []string{"C", "A", "D", "B"} {
			a.ask("edit_collection", object{"collection": name, "before": nil})
		}
		order("C A D B")

		// Along with other changes, none of which is made if there is no such
		// collection to go before.
		a.ask("edit_collection", object{"collection": "B", "name": "Bee", "before": "A"})
		order("C Bee A D")
		a.fails("edit_collection", object{"collection": "Bee", "name": "X", "before": "Nope"}, `no collection called "Nope"`, "Nothing was changed")
		a.ask("delete_collections", object{"collections": []string{"D"}})
		a.fails("edit_collection", object{"collection": "Bee", "name": "X", "before": "D"}, "Trash", "Nothing was changed")
		order("C Bee A")
	})
}
