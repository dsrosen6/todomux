# Only Title is built in

Title is the one built-in column: every collection has it, and it can be renamed but not deleted or retyped. Done used to be built in too, a flag on every task drawn as the Table's first column. It is now an ordinary Checkbox column named Done that new collections start with, so a collection that doesn't track completion can delete it, and one that does can rename it. A Checklist or Table view says which Checkbox column it checks with ("Done when", first named "Check with"; or none); the box, space and done styling follow that column. This matches Notion, where only the title is required, and left room for the Status type to become another thing a view can check with. Migration 00003 turned each collection's done flags into values of a new Done column, rewrote view filters, sorts and column entries that named the old built-in Done (ID -1), and set every view's check to it. The ID -1 is not reused.

Revised by ADR 0006: Created and Updated are built in too.
