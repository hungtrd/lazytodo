# 0002. A permanent UID identifies a task; the short Id is only a handle

Date: recorded 2026-12-07; the decision predates this record.
Status: Accepted

## Context

People type short sequential ids (`lazytodo show 12`). Each machine keeps its own counter, so two machines working offline can hand out the same id to different tasks.

## Decision

Every task carries a random `uid` that never changes. Merges and sync match tasks by `uid`. When two tasks collide on the short id, both are kept and one is renumbered. Tasks created before the field get a `uid` derived from id, creation time and content (`domain.DeriveUID`), so every machine derives the same one and the first sync does not duplicate history.

## Consequences

- A short id read before a sync can point at a different task after it; scripts and agents re-read ids instead of caching them.
- The JSON output of the CLI shows the short id; `uid` stays internal.

Source: comments on `domain.Task`, `domain.NewUID`, `domain.DeriveUID`; README "How conflicts are resolved".
