# What is in the Trash stays stored, with every reference to it, and is hidden as it is read

Deleting a task, collection, view, canvas or column moves it to the Trash for 30 days, and restoring it puts everything back: a column's values, its part in filters, sorts and pins, and the widgets that showed a view. A delete used to take all of that away for real.

**A delete only sets a mark.** Each of the five tables has a `deleted_at` time, and the Store leaves marked rows out of everything it reads. What refers to a deleted thing isn't touched. We chose this over removing the references and keeping what was removed, to be put back. That would need a record for every kind of reference, and a rule for merging each back into a view or canvas that has changed since; a new view field that names a column would have to be added to both.

**The service hides the references as it reads.** The Store never returns a task's value in, a collection's default for, or a collection's Done when that names, a deleted column. `internal/local` drops a view's references to deleted columns (`hideColumns`) and empties the widgets that show a deleted view (`hideViews`). To every client a deleted thing looks gone, and its ID is `ErrNotFound`, though the message says that it is in the Trash. Restoring takes the mark away, and the references are visible again.

**Views and canvases are saved whole by clients**, which never saw what was hidden, so a save must not lose it:

- **A view** keeps what it had of deleted columns if the save changes nothing but its name, compared with what a client sees. Any other save is the user editing it, and the edited version replaces it all.
- **A canvas** is saved for a moved divider or a split elsewhere, long before anyone looks at the emptied widget. So an emptied widget carries a link to its view, `WidgetNode.Trashed`, with its title override. Clients send it back as they got it and leave it out of a widget they fill. `SaveCanvas` stores a linked widget as showing the view still. An app that hasn't heard of the delete yet still sends the view itself, which is accepted from a canvas that had it.

**A collection's Done when** is set by a call of its own, so no other change to the collection can lose a hidden one. Setting it replaces what is hidden, also with none: a column that returns doesn't take back what was chosen since. While it is hidden the collection has none, so a Status column added with the standard categories sets it, which replaces it too.

**A collection is one mark more.** Deleting it marks it and the views it takes with it (`with_collection`), which return with it. Its tasks and columns need no mark: nothing reads them without their collection. What was deleted from it earlier keeps its own mark, so it is still deleted when the collection returns.

**Removing for good is the old delete.** It takes the row and then every reference away, in one transaction. The service does it for everything older than 30 days by its own clock, whenever the Trash is read or changed, and every hour while it has subscribers or serves clients, so that a one-shot command starts no goroutine.

## Consequences

- A name is unique only among things that aren't deleted (partial unique indexes), and a restored thing whose name is taken gets a number.
- IDs are never used twice (`AUTOINCREMENT`): a stale link or Undo must not find something new.
- Whatever rewrites stored references, such as renaming an option that filters name, rewrites those of things in the Trash too (`eachView`).
- A new reference to a view or column needs hiding in `internal/local` and removing in `remove`; one in a view needs only `todo.View.DropRefs`, which both use.
- Another client that drops `Trashed` from a widget it didn't fill only empties that widget for good.
