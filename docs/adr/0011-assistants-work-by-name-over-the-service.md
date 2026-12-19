# Assistants get tools of their own over the service, speaking in names, and confirm what can't be undone with a code

`todomux mcp` is a server for the Model Context Protocol (MCP): an AI assistant starts it and calls its tools, over standard input and output. It is a client of `todo.Service` like the app, through the configured server or the local database.

**Tools are designed for an assistant, not derived from the service.** Mapping each `todo.Service` method to a tool would be less code and complete by construction. But the methods take and return IDs and whole views, and an assistant would spend most of its context on looking up what option 14 means and would save views it half understood. So tools take and give names (only tasks, whose titles repeat, go by ID), values come back in the form they are sent in, edits name only what changes, and a call takes several tasks. The cost is that nothing makes the tools complete, which is why `parity_test.go` fails for a method, field or setting without an entry.

**What can't be undone takes two calls.** The first changes nothing, and gives counts and a code; the second, with the code, does it. The protocol has a way to ask the user (elicitation) and hints that make an assistant's app ask, but neither can be relied on in every app. A `confirm: true` argument would be set on the first call. A code proves that the assistant was told what would go. It is bound to that exactly: it works once, in the process that gave it, for the same tool and things, and not if they have changed since. What can be undone, such as deleting a task to the Trash, takes one call.

**One-off questions are answered in the service** (`Service.FindTasks`), as [ADR 0001](0001-service-computes-view-results.md) has it for views: an unsaved filter, sorts and search. An assistant that filtered for itself would get dates, empty values and statuses subtly wrong, and would have to read everything.

## Consequences

- A rename between two calls makes a name in the second unknown. The error lists the names there are.
- `Service.EmptyTrash` isn't used: emptying through an assistant deletes one by one what its code described, so what came to the Trash since stays.
- Nothing is retried. If the server goes away during a call, the reply says which changes were made, which one may have been, and which weren't tried.
- The codes are kept in memory, so an assistant that restarts has to ask again.
- A column is saved whole, so an edit of one option reads it just before and saves all of it. An option that another client adds in that moment is lost. The reply says so when it can tell, and calls of one assistant wait for each other. A version to check against would close the gap, but changes the server's API for a window of milliseconds that the app has too, for as long as its option list is open.
- A view is saved whole too. It is read again just before, so what another client changed in it earlier is kept, but a change in the moment between reading and saving is undone, and no reply can tell.
- Moving a view to another collection takes one call though it drops the settings on the old one's columns: the reply gives those in the form they are set in, so they can be set again.
- A new collection's Done checkbox is left out when a status column is asked for, by the tool: the service makes it as ever, and the tool deletes it for good while it is still empty.
- A canvas is saved whole too, by the app as well whenever a divider is dragged. Calls that name a widget by what it shows change the canvas as it is at that moment. Those that go by a widget's number, or replace the whole layout, depend on what the assistant last saw, so the server remembers that for each canvas and refuses them, with the layout as it is now, when the user has changed it since.
- Settings aren't in the service, since they are each machine's own. The tools for them go through the same `cli.Settings` as the Settings menu, so that there is one list of what may be changed and one way to write it, and are about the machine `todomux mcp` runs on even when the tasks are a server's. An open app hears of a change by watching the config file, as it does of an edit by hand: the two programs have nothing else in common.
- A layout is given as rows of any number of parts with shares, not as the stored tree of splits with ratios: "two thirds wide" and "three side by side" are said that way. Converting must give back the very same ratios, so shares that can't are left as a row within a row.
