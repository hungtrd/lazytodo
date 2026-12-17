# lazytodo

A personal todo manager for developers, used from the command line or a kanban board in the terminal, whose tasks follow the user between machines through a git repository they own.

## Language

### Tasks

**Task**:
One thing the user intends to do: its content, optional **Notes**, a **Status**, an optional **Space**, zero or more **Tags**, an optional **Star**, an optional due date/time (`due_at`), and when it was created, started, completed, changed, or archived.
_Avoid_: todo, item, card

**Id**:
The short number a person types to name a **Task**. Unique on one machine only, so a **Sync** may give a **Task** a new **Id**.
_Avoid_: number, index

**UID**:
The permanent identity of a **Task**, the same on every machine. Two **Tasks** are the same **Task** exactly when their **UIDs** match.
_Avoid_: key, identity, global id

**Status**:
Where a **Task** stands: backlog, todo, doing, done, or archived. Todo, doing and done are the **active statuses**, the ones a person sees on the board and in default listings; backlog holds tasks saved for later.
_Avoid_: state, column, stage

**Star**:
A mark that puts a **Task** first among the **Tasks** of its **Status**.
_Avoid_: pin, favourite, priority

**Space**:
The optional primary grouping a **Task** belongs to, such as a life area or a nested project (e.g. `home` or `work/iam`). A **Task** belongs to at most one **Space**.
_Avoid_: project, context, category, workspace

**Tag**:
A freeform label attached to a **Task** to cut across **Spaces**. A **Task** may carry zero or more **Tags**.
_Avoid_: label, keyword, hashtag

**Notes**:
Optional multi-line text on a **Task** for details, links, or progress updates, kept separate from its short content.
_Avoid_: description, body, comments

### Removal

**Archive**:
Taking a **Task** out of view without losing it; what every delete does. An archived **Task** comes back with **Restore**.
_Avoid_: delete, trash, hide

**Restore**:
Returning an archived **Task** to an active **Status**.
_Avoid_: undelete, unarchive

**Purge**:
Removing an archived **Task** for good. The only way a **Task** is ever lost.
_Avoid_: delete, remove, destroy

### Storage

**Task store**:
The file holding every **Task** of one **Storage root**, one **Task** per line.
_Avoid_: database, task file

**Storage root**:
The directory a machine keeps its **Task store** and **Settings** in. With **Sync** on, it is the **Sync repository**.
_Avoid_: data dir, home

**Config**:
What one machine needs to know about itself: its **Storage root**, its **Bindings**, and how it reaches the **Sync repository**. Never synced.
_Avoid_: settings, preferences

**Binding**:
A machine-local link between a directory and a **Space**, allowing commands run in that directory to target that **Space** on demand.
_Avoid_: mapping, project file, link

**Settings**:
Preferences that travel with the **Tasks**, such as the board layout.
_Avoid_: config, options

### Sync

**Sync**:
Keeping one user's **Tasks** the same across machines through a git repository the user owns.
_Avoid_: backup, replication, cloud

**Sync repository**:
The user's git repository that, once **Sync** is set up, is the **Storage root** on each machine.
_Avoid_: remote, data repo

**Task merge**:
Combining two machines' changes **Task** by **Task**, matched by **UID**, field by field against their common ancestor: changes to different fields both survive, the later edit wins only when both sides changed the same field, an edit beats a **Purge**, and clashing **Ids** are renumbered.
_Avoid_: conflict resolution, line merge
