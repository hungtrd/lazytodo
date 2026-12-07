# Glossary

Terms as the code uses them. Update an entry when its meaning changes.

- **Task**: one todo item (`domain.Task`): content, status, star, timestamps.
- **Id**: the short sequential handle people type (`lazytodo show 12`). Unique only within one machine's counter; **sync may renumber it**.
- **UID**: the task's permanent, globally unique identity. Sync matches tasks by UID, never by Id. Tasks from before the field get a UID derived from Id, created time and content (`domain.DeriveUID`), so every machine derives the same one.
- **Status**: `todo`, `doing`, `done` or `archived`. The first three are the **active statuses** shown by default; `archived` is shown only on request.
- **Archive**: what every "delete" in the CLI and TUI does. Reversible with **restore**, which moves the task back to an active status.
- **Purge**: permanent removal from storage. Only `purge <id>` or `purge --all` (every archived task) does it.
- **Star**: a flag that sorts a task first within its status.
- **Storage root**: the directory that holds the task store. Default `~/.lazytodo/`; a configured root stores tasks at `<root>/lazytodo/tasks.jsonl`.
- **Task store**: `tasks.jsonl`: a header line `{"version":4,"next_id":N}` (schema version and Id counter), then one task per line. `tasks.json` is the legacy single-document format (schema 1 to 3), migrated on first run.
- **Config**: `~/.lazytodo/config.json`, machine-local: storage root and git sync settings, never credentials. Never synced.
- **Settings**: `settings.json` beside the task store: preferences that sync with the tasks, such as the layout.
- **Sync**: keeping the task store in a git repository the user owns. `sync init <git-url>` makes the **sync repository** (default `~/.lazytodo/sync`) the storage root; `sync now`, `sync status`, `sync disable` and `sync enable` manage it.
- **Merge driver**: `lazytodo sync merge-driver`, which git calls (through `.gitattributes`) to merge the task store task by task instead of line by line.
- **Debounced push**: each change is committed at once, and pushed after a quiet period (3 s) or when the TUI exits or a CLI command finishes.
- **Sync log**: `~/.lazytodo/sync.log`, where sync errors go (token scrubbed); `sync status` shows the latest.
- **Token user**: the username paired with `LAZYTODO_GIT_TOKEN` for HTTPS remotes (`--token-user`, `oauth2` for GitLab).
