# TODO

Working list for Duckling. Newest at top. Each task carries enough context to be picked up
without re-reading the whole plan.

---

## Task: Port the Bash storage workflow to Duckling (Go)

**Status:** M1a + M1b shipped 11.02.2026 · **Scope:** read-only scanner + TUI · **Plan:**
`.dev/docs/milestone-1-scanner-plan.md` · **Evidence:**
`.dev/docs/evidence/bash-script-inventory.md`

**Context.** Duckling is a Go + Bubble Tea storage scanner/cleaner. The existing workflow is
`storage-scan.sh` (read-only report), `storage-clean.sh` (dry-run by default), `storage-tui.sh`
(Gum menu), plus two older scripts. The first milestone is a read-only scanner with an explicit
`--root`, a policy table, text + JSON output, and fixture tests. No deletion, no sudo, no
subprocesses, no real directories until the user approves one.

### Bash → Go mapping

The scanner's math is the part that must not be copied silently. Measured on a throwaway
fixture, not assumed:

| Case | `du -s -B1` | `stat` / `%s` |
| --- | --- | --- |
| 1-byte file | 4096 (allocated) | 1 (logical) |
| 100 MB sparse file | 0 (allocated) | 104857600 (logical) |
| hardlink trio | 4096 in one call; 3 × 4096 across three calls | 1 per path |

What the Bash scanner actually does:

- `du -B1` at `storage-scan.sh:138,141,171,219` → **allocated** bytes. `-B1` sets the unit, not the
  metric; `--apparent-size` would be needed for logical bytes.
- `find -printf '%s'` at `storage-scan.sh:193` and `storage-clean.sh:416` → **logical** bytes.
- So one report mixes both units, unlabelled.
- `du` deduplicates hardlinks *within one invocation*, but `watch_item` runs one `du -s` per
  target (`storage-scan.sh:214-229`), so hardlinked content inside two watch targets is counted
  twice.
- `RECLAIMABLE` (`storage-scan.sh:226-228`) sums those per-target results and prints it as
  "Estimated safe reclaim" (`:492`).
- Every measurement is wrapped in `2>/dev/null` and then `${b:-0}`
  (`storage-scan.sh:138,171,219-220`), so an unreadable path and an empty path look identical.

Go behavior:

| Metric | Go field | Rule |
| --- | --- | --- |
| Logical bytes | `Entry.Logical` | `st_size`, summed per entry |
| Allocated bytes | `Entry.Allocated` | `st_blocks × 512` on Linux; sort key |
| Inode identity | `devino{dev, ino}` | Count each inode once per scan; report duplicates skipped |
| Reclaim total | `Result.ReclaimEstimate` | **Same rough math as Bash**, on purpose, for now — sum of allocated bytes of `safe` + `rebuildable` candidates. Not deduplicated across targets, not a promise. |
| Status | `Entry.Status` | `measured`, `unreadable`, `missing`, `symlink` — never `0` |

The reclaim total is a deliberate compromise, not a correctness claim:

- It is shown in the **TUI** with a one-line disclaimer under it: an estimate, may double-count
  shared/hardlinked data, does not account for compression, snapshots, or overlay filesystems,
  and is not a promise of freed space.
- The CLI prints per-entry numbers; `--json` carries `reclaim_estimate` as a number plus
  `"reclaim_is_estimate": true`.
- Wording never says "safe", "guaranteed", or "will free". The number is labelled
  `estimated reclaim (rough)`.

Acceptance for this task is the thirteen M1a criteria in the plan doc, plus: the TUI shows the
estimate with the disclaimer, and `go test ./...` covers allocated vs logical, sparse files,
hardlinks, symlinks, unreadable directories, empty dirs, missing roots, ordering, and JSON shape.

### Steps

- [x] Install Go (`sudo pacman -S --needed go`) and record `go version` — go1.27.3
- [x] M1a: `go.mod`, `cmd/duckling`, `internal/scan`, `internal/policy`, `internal/report`
- [x] M1a tests: temporary fixtures only (28 tests, `go test ./...` green)
- [x] M1a README: honest status + real commands
- [x] M1b: Bubble Tea list over the same `Result`, with the reclaim estimate + disclaimer
- [x] Manual terminal smoke test on a fixture, not real storage
- [ ] Onward: one approved real directory, read-only

### Not in this task

Deletion, selection/apply UX, sudo/system targets, history/deltas, growth graphs, the Gum
launcher, and any `bash -c` custom-step equivalent.
