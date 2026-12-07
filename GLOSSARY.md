# lazytodo

A personal todo manager for developers, used from the command line or a kanban board in the terminal, whose tasks follow the user between machines through a git repository they own.

## Language

### Tasks

**Task**:
One thing the user intends to do: its content, a **Status**, an optional **Star**, and when it was created and changed.
_Avoid_: todo, item, card

**Id**:
The short number a person types to name a **Task**. Unique on one machine only, so a **Sync** may give a **Task** a new **Id**.
_Avoid_: number, index

**UID**:
The permanent identity of a **Task**, the same on every machine. Two **Tasks** are the same **Task** exactly when their **UIDs** match.
_Avoid_: key, identity, global id

**Status**:
Where a **Task** stands: todo, doing, done, or archived. Todo, doing and done are the **active statuses**, the ones a person sees by default.
_Avoid_: state, column, stage

**Star**:
A mark that puts a **Task** first among the **Tasks** of its **Status**.
_Avoid_: pin, favourite, priority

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
What one machine needs to know about itself: its **Storage root** and how it reaches the **Sync repository**. Never synced.
_Avoid_: settings, preferences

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
Combining two machines' changes **Task** by **Task**, matched by **UID**: the later edit wins, an edit beats a **Purge**, and clashing **Ids** are renumbered.
_Avoid_: conflict resolution, line merge
