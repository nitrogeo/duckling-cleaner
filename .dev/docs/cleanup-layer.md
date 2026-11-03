# Cleanup layer — selection, plan, apply

- **Status:** first slice shipped 11.03.2026. Fixture-tested; no real cleanup run.
- **Scope:** `duckling` with no arguments → config roots → select → plan → typed
  confirmation → remove.
- **Related:** [`../WORKLOG.md`](../WORKLOG.md) · [`../../TODO.md`](../../TODO.md) ·
  Perplexity roadmap P5.

## Why this is its own layer

The scanner answers "what is here and how big is it". That answer is not permission
to delete. The roadmap treats execution as a separate approval boundary because the
failure modes are different: a wrong number is a misleading report, a wrong delete is
lost data.

So three packages stay separate:

| Package | Owns | Never does |
| --- | --- | --- |
| `internal/scan` | walking, sizing, dedupe, errors | classify as permission, delete |
| `internal/policy` | explaining a path (safe / rebuildable / review / never / unknown) | authorize an operation |
| `internal/clean` | plan, revalidation, removal, outcomes | decide eligibility from a stale class alone |

The TUI wires them together but holds no filesystem rules of its own.

## The flow

```text
config.json ──► scan.WalkRoots ──► rows (class + allocated bytes)
                                      │
                              space / a / n
                                      ▼
                                clean.Build ──► plan (targets + skipped + total)
                                      │
                          plan screen, type "yes", enter
                                      ▼
                                clean.Apply ──► outcomes (removed / error)
```

## Guards, and the failure each one stops

| Guard | Stops | Where |
| --- | --- | --- |
| Strict root containment | deleting `/etc` because a config root was `/` | `Build`, `recheck` |
| Class recomputed at apply | a path whose rule changed after planning | `recheck` |
| Only `safe` / `rebuildable` | treating `never` or `unknown` as cleanable | `Build`, `recheck` |
| Symlink refused, not followed | deleting the contents of a link target | `recheck` (`Lstat`) |
| Nested selection collapsed | deleting a child twice, or after its parent | `dropNested` |
| Filesystem root rejected | `RemoveAll("/")` | `Build`, `recheck` |
| Literal `yes` + enter | a stray keypress starting deletion | `tui` |
| Per-target outcomes | one failure hiding the rest | `Apply` |

A failed target is reported and the remaining targets still run. Nothing claims the
operation is atomic.

## What is deliberately not here

- **No trash or quarantine.** Removal is permanent. A quarantine layer changes both
  the safety story and the space story (moving to another filesystem frees nothing),
  so it needs its own decision.
- **No audit log.** Outcomes are shown once and then forgotten. A durable record is
  worthwhile before real use.
- **No privilege escalation.** System paths (`/var`, journal, pacman, flatpak) are
  out of scope; the app never runs `sudo`, `systemctl`, or a shell.
- **No active-application check.** Deleting a cache while its app is running can
  cause the app to recreate it or misbehave. Not detected.
- **No noninteractive destructive mode.** There is no `--yes` flag, on purpose.

## Known limits that are not bugs

- **Allocated ≠ freed.** The plan sums `st_blocks × 512`. Shared extents, deleted
  snapshots, compression, and overlay filesystems can make the real gain smaller.
- **A race still exists.** Revalidation narrows the window between "checked" and
  "removed"; it does not close it. Another process can replace a path in between.
- **Hardlink accounting is per scan.** If half a hardlink pair is removed, the bytes
  reported as freed are an upper bound.
- **A missing path fails the target.** It is reported, not silently ignored.

## Evidence

- `internal/clean/clean_test.go`: policy recheck, symlink refusal, root containment,
  nested collapse, partial failure, missing target.
- `internal/tui/tui_test.go`: selection excludes `never`, plan requires `yes`,
  `esc` leaves the plan, done view reports removals and failures.
- End-to-end in tmux on a fake home: two selected caches (4.8 MiB), plan shown, `yes`
  typed, both removed, an unrelated `docs/` directory untouched, `r` rescanned to
  zero rows.
- **Not run:** any cleanup of real personal data.
