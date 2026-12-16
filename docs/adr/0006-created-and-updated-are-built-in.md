# Created and Updated are built in

Every collection has two more built-in columns beside Title: Created and Updated, showing when each task was created and when its title or values last changed. This revises ADR 0005's "only Title is built in". Like Title, they can be renamed per collection but not deleted or retyped; their names are stored on the collection, and they have reserved column IDs (-4 and -5; -3 was the old virtual Collection column's and is not reused). Their values are the tasks' `created_at` and `updated_at`, which were already stored, so existing tasks show their real times; they are read-only and have no defaults.

They read as Date columns with a time of day, so filters (relative words included), sorts and View settings handle them without special cases, and no check fits them. Unlike Title they are placed by column entries like custom columns, but a Table hides them until an entry shows them, so existing and new views look as before. Updated changes only when a task is updated through the service: column changes (renaming, retyping, deleting, editing options) and the value cascades they cause leave it alone, since the user didn't change the task. Migration 00005 adds the two names, avoiding a name a collection already uses.

Revised by ADR 0007: the task body is built in too.
