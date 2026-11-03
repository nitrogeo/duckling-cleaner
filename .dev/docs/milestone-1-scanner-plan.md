# Milestone 1 — read-only scanner (migration map)

- **Summary:** A Go/Bubble Tea port of the existing Bash storage workflow, starting with a
  read-only scanner. This doc maps what the Bash scripts actually do to what the Go application
  should do, names the behavior that must not be carried over, and fixes the acceptance criteria
  for the first runnable milestone.
- **Date:** 11.02.2026 10:54pm CST, implemented 11.02.2026 11:46pm CST — see the status note below.
- **Related:** [`../WORKLOG.md`](../WORKLOG.md) · sources below · evidence:
  [`evidence/bash-script-inventory.md`](evidence/bash-script-inventory.md)

> **Status 11.03.2026 12:15am:** M1a and M1b are done, and the first cleanup layer
> (config roots, selection, plan, typed confirmation, revalidation) is documented in
> [`cleanup-layer.md`](cleanup-layer.md). 43 tests pass. No real personal storage has
> been scanned or cleaned.

Sources actually read for this plan (nothing else was scanned):

| Source | Path | Status |
| --- | --- | --- |
| Project context export | `.docs/px Duckling — Storage Cleaner TUI Project Context  40c2fb404cb4814fb238e262151dadef.md` | read, 571 lines |
| Scanner | `/home/nitro/scripts/storage-scan.sh` (`~/dotfiles/scripts/scripts/storage-scan.sh`) | read, 503 lines |
| Cleaner | `/home/nitro/scripts/storage-clean.sh` (same dotfiles path) | read, 578 lines |
| Gum front-end | `/home/nitro/scripts/storage-tui.sh` | read, 101 lines |
| ChatGPT report script | `/home/nitro/scripts/storage-report.sh` | read, 222 lines |
| OG Gemini cleaner | `/home/nitro/scripts/clean-arch.sh` | read, 209 lines |
| Protected-path config | `@projects/storage-management-megafix/config/protected-paths.txt` | read |
| Custom steps config | `@projects/storage-management-megafix/config/custom-steps.conf` | read |
| Decision log | `@projects/storage-management-megafix/docs/decisions.md` | read, 2026-10-20 → 10-26 |
| Repo | this repository | `README.md` is a 2-line stub, `site/index.html` is a placeholder, no `go.mod` |

`~/scripts` is a symlink: the authoritative files live in `~/dotfiles/scripts/scripts/`. The
Bash scripts and the megafix project copies are therefore **not** this repo, and this repo does
not own them.

## Problem

The Bash workflow works but is three scripts, two config directories, a Gum menu, and a pile of
`du`/`find` calls glued together. It cannot be tested, it cannot emit machine-readable output,
and its accounting is approximate in ways that matter when the question is "how much will I get
back?". The port has to keep the parts that are honest (read-only scanning, dry-run default,
per-target cleanup methods, protected paths) and drop the parts that are not.

**The immediate blocker:** there is no Go toolchain on this machine.

```
$ go version
zsh: command not found: go
$ pacman -Q go
error: package 'go' was not found
```

No milestone can be built or verified until Go is installed or an existing toolchain path is
provided. `sudo pacman -S go` is the obvious route, but that is a package install and needs
explicit approval.

## What the Bash scripts actually do

### Roles

| Script | Role | Mutates? |
| --- | --- | --- |
| `storage-scan.sh` | read-only report: filesystem, top-level dirs, home, browsers, toolchains, big files, watchlist | no — `scan.sh:239` states it, and there is no `rm`/`find -delete`/`prune` anywhere in the file |
| `storage-clean.sh` | preview → confirm → apply over named categories, protected paths, pre-delete log | yes, only with `--apply` |
| `storage-tui.sh` | Gum menu that calls the cleaner with `--category` | indirectly |
| `storage-report.sh` | older sudo-heavy read-only report | no |
| `clean-arch.sh` | OG Gemini cleaner | yes — **and it does not parse** |

### Verified measurement behavior

Measured on a throwaway fixture in `/tmp/opencode`, not on personal data:

```
one   = 1 byte file          stat: size=1      blocks=8
sparse = truncate -s 100M    stat: size=104857600  blocks=0

du -s -B1 .              → 4096        # allocated bytes (8 blocks × 512)
du -s -B1 --apparent-size . → 104857601 # logical bytes
du -s -B1 one hard1 hard2 → 4096 (one row)   # dedupes within one invocation
du -s -B1 one; du hard1; du hard2 → 4096 + 4096 + 4096  # separate calls triple-count
```

Consequences for the port:

- `du -B1` (used at `scan.sh:138,141,171,219`) is **allocated** bytes, not logical. The Bash
  report therefore answers "how much disk is held", not "how big is this logically".
- `find -printf '%s'` (`scan.sh:193`, `clean.sh:416`) is **logical** bytes. One report mixes both
  units without saying so.
- `du` deduplicates hardlinks *inside one invocation*, but the watchlist sums one `du -s` per
  target (`scan.sh:214-229`), so hardlinked content inside two watch targets is counted twice.
  `RECLAIMABLE` (`scan.sh:226-228,492`) is that sum, then printed as "Estimated safe reclaim".
- Every size is wrapped in `2>/dev/null` and then `${b:-0}` (`scan.sh:138,171,219-220`). An
  unreadable path and an empty path are indistinguishable in the output. This is the shape that
  produces the "0.0B" class of bug; the specific Steam 0.0B report is **not reproduced** here
  and stays `[UNVERIFIED]`.

### Cleanup targets, by class

Derived from `scan.sh:387-457` and `clean.sh:223-435`.

| Class | Targets |
| --- | --- |
| SAFE | yay build cache, Spotify, VS Code `CachedExtensionVSIXs`, thumbnails, Sublime cache, Slack (`Cache`, `Code Cache`, `GPUCache`, `Service Worker/CacheStorage`, `logs`), Discord (`Cache`, `Code Cache`, `GPUCache`, `discord_asset_cache`, `logs`), Obsidian caches, Helium/Chrome/Chromium `Cache`/`Code Cache`/`GPUCache`/`ShaderCache`/`GrShaderCache`, Firefox + Zen `*/storage/*/cache`, Zen HTTP cache, Steam `appcache` / `config/htmlcache` / `ubuntu12_32/steam-runtime.old`, Trash, pacman pkg cache, `/var/cache/yay` |
| REBUILDABLE | Zed old `external_agents/registry/*`, Zed `extensions/work`, Zed Copilot, Codex old releases, Go module cache, Cargo `registry/cache` + `registry/src` |
| REVIEW | `~/.codex/packages`, Rust toolchains, nvm Node versions, Downloads, Screenshots, Thunderbird store, Steam `steamapps/common`, Bottles prefixes, Documents |
| PROTECTED (config) | Documents, Pictures, Videos, Music, Desktop, Downloads, Applications, dotfiles, scripts, appsgit, `.ssh`, `.gnupg`, `.password-store`, browser profile roots, `.thunderbird`, Steam games, Bottles |

The config file is a *deny list checked with `realpath -m`* (`clean.sh:122-148`), plus a per-call
`allow` override used for cache subdirectories inside protected browser roots
(`clean.sh:205,216`).

## Migration map

| # | Bash behavior | Evidence | Decision for Go |
| --- | --- | --- | --- |
| 1 | Read-only scan, nothing modified | `scan.sh:239,503` | **Carry.** Make it structural: the scan package imports no write API, no `exec`. |
| 2 | Section list with per-section depth and top-N | `scan.sh:129-203,280-340` | **Carry as one generic walker.** `scan --root --depth --min-size --top` replaces ~20 hardcoded sections. |
| 3 | 50 MB threshold hides small entries | `scan.sh:35,83-84,142,159` | **Carry** as `--min-size`, same default. |
| 4 | Largest-first sorting | `scan.sh:149,177,194,461` | **Carry**, with path as the tiebreaker for deterministic output. |
| 5 | `du -B1` allocated vs `find %s` logical | `scan.sh:138,193` + fixture test above | **Change.** Always record both; label them; sort on allocated; document that allocated is an upper bound on reclaimed space, never a guarantee. |
| 6 | Watchlist classes SAFE / REBUILDABLE / REVIEW / PROTECTED | `scan.sh:381-457` | **Carry as a policy table**, but class explains and prioritizes only. It must never grant deletion permission (export §12.1). |
| 7 | "Estimated safe reclaim" = sum of watch items | `scan.sh:226-228,492` | **Carry the number, but relabel it.** Same rough sum of allocated bytes over `safe` + `rebuildable` candidates. Shown in the TUI as "estimated reclaim (rough)" with a disclaimer; never "safe", "guaranteed", or "will free". See the amendment below. |
| 8 | `2>/dev/null` + `${b:-0}` | `scan.sh:138,171,219-220` | **Drop.** Explicit status per entry: `measured`, `unreadable`, `symlink`, `missing`. Never `0`. |
| 9 | Duplicate `du` per path (total + children) | `scan.sh:138,141` | **Drop.** One traversal, aggregate on the way up. |
| 10 | sudo system sections (`/var`, `/opt`, `/usr`, journal, pacman, lsof) | `scan.sh:255-263,355-376` | **Drop from milestone 1.** No elevation. Later milestone, separate design. |
| 11 | Report written into a sibling project dir | `scan.sh:96-100` | **Drop.** stdout + `--json` only; no files written at all in M1. |
| 12 | "Suspicious backup dirs" name heuristic | `scan.sh:468-480` | **Defer.** Discovery heuristic, not a measurement. |
| 13 | Dry run by default; `--apply` required | `clean.sh:527-578` | **Keep the rule, not the code.** M1 has no execution path at all. |
| 14 | Protected-path deny list | `clean.sh:122-148`, `config/protected-paths.txt` | **Keep the file format** as `never` class rules for the future execution layer; revalidate against the real path at execution time. |
| 15 | `pgrep -f` running-app guard | `clean.sh:199,231-283` | **Defer** to the execution milestone. Note: `pgrep -f` matches any process command line containing the string. |
| 16 | Log-before-delete | `clean.sh:153,168,190` | **Defer.** Belongs with execution. |
| 17 | `paccache` / `journalctl --vacuum` / `flatpak uninstall` / `pacman -Sc` | `clean.sh:360-385` | **Drop.** Package and system operations, needs root, not a scanner. |
| 18 | `custom` category: `bash -c "$cmd"` from a config file | `clean.sh:437-461` | **Drop permanently.** Arbitrary shell from a config file is the largest hole in the design. |
| 19 | `--yes` / `-y` non-interactive apply | `clean.sh:78,546-550` | **Drop.** No non-interactive destructive path. |
| 20 | Gum menu → cleaner | `tui.sh:37-101` | **Replace in M1b** with Bubble Tea over the same scan result type. |
| 21 | `clean-arch.sh` hardcoded `rm -rf /var/cache/pacman/pkg/*` and `/home/nitro/.cache/yay/*` | `clean-arch.sh:127-128` | **Drop entirely.** |
| 22 | `clean-arch.sh` misnested conditionals | `clean-arch.sh:60-114` | **Drop entirely.** `bash -n` fails: `syntax error near unexpected token 'else'` at line 208. The file cannot run as-is. |

### Why `clean-arch.sh` is worse than "semi-broken"

`bash -n` rejects it, so it never executes end to end. Reading it anyway, two independent defects
would remain if the syntax were fixed:

- The `else` at line 69 closes the *first* confirmation (`line 40`), so everything from line 84
  onward — pacman `-Sc`, `paccache`, the `rm -rf` block, orphan removal, Spotify cache — sits
  outside the top-level "proceed?" check. A user who answers `n` to the first prompt still gets
  asked, and can still approve, the destructive steps.
- `sudo paccache -rk1; sudo paccache -ruk0` (line 97) only runs in the `else` branch of
  `command -v paccache` (line 92), i.e. exactly when `paccache` is absent.

Neither is worth porting. They are the concrete reason the Go cleaner, when it exists, keeps a
plan/apply split with revalidation instead of prompt chains.

## Requirements from the export that constrain M1

| Requirement | Source | Effect on M1 |
| --- | --- | --- |
| scan → review → clean; discovery separate from deletion | §3 (line 84) | Scanner is its own binary path, not a preview of a deletion flow |
| No mandatory on-disk scan DB or cache | §3 (132-140) | M1 writes nothing; in-memory only |
| Bounded scan concurrency, throttled UI updates | §3 (138) | M1 is single-threaded; 1b throttles messages |
| A read-only mode | §3 (139) | M1 is read-only *only* |
| Do not index the whole filesystem first | §3 (140) | `--root` is required; no default root |
| Engine underneath, interfaces on top | §6 (217-229) | `internal/scan` + `internal/policy` know nothing about Bubble Tea |
| Machine-readable output: id, name, size, category, warning | §6 (231-243) | `--json` schema below |
| Never concatenate paths into a shell command | §6 (243) | No `exec` in the scan path |
| Default to scanning/previewing, not deleting | §10 (245-254) | M1 has no delete code |
| Do not follow symlinks; no elevated privileges | §10 (251-252) | Symlinks recorded, never traversed; no sudo |
| Fixture dirs for destructive tests | §10 (253) | All tests use `t.TempDir()` |
| Vertical slice: scan one chosen dir, browse, dry-run plan | §7 (274) | M1 = the scan half of that slice |
| Document is context, not permission | §8 (293) | This plan, then approval |
| Organization / selection / execution are distinct | §12.1 (367-377) | Class is a label; selection is a later, explicit thing |

## Proposed structure

```
duckling-cleaner/
├── go.mod                       module duckling        (no domain: local-only, no publish claim)
├── cmd/duckling/main.go         flags, exit codes, wiring; no logic
├── internal/scan/
│   ├── scan.go                  Options, Result, Entry, Walk
│   ├── size_linux.go            allocated bytes = st_blocks × 512
│   ├── size_other.go            fallback: allocated = logical + build tag
│   └── scan_test.go             t.TempDir() fixtures only
├── internal/policy/
│   ├── rules.go                 target table: pattern → class + reason
│   └── rules_test.go            table tests, no filesystem
├── internal/report/
│   ├── text.go                  human table
│   └── json.go                  versioned schema
├── internal/tui/                (milestone 1b only)
├── .dev/docs/                   this file + evidence
└── README.md                    honest status, real commands
```

Core types, kept deliberately small:

```go
type Class string   // safe, rebuildable, review, never, unknown
type Status string  // measured, unreadable, symlink, missing

type Entry struct {
    Path      string
    Logical   int64  // st_size
    Allocated int64  // st_blocks × 512, linux
    Status    Status
    Class     Class
    Reason    string // why this class, in one line
    Err       string // set when Status != measured
}

type Result struct {
    Root      string
    Entries   []Entry // measured, >= threshold, sorted allocated desc then path
    Errors    []Entry // unreadable / missing / symlink, never folded into 0
    Files, Dirs int
    Logical, Allocated int64
}
```

Rules that make this testable and safe:

- One `filepath.WalkDir` per root. Never `os.Stat` a path twice.
- `d.Type()&fs.ModeSymlink != 0` → record, `return nil` (no follow, even inside the root).
- `fs.SkipDir` on the first error is **not** used; the error is recorded and the walk continues,
  so one unreadable directory cannot silently delete a whole subtree from the report.
- Hardlinks: keep `map[devino]struct{}`; count each inode once, and record the duplicate count so
  the report can say "N duplicate inodes not double-counted".
- Allocated is the sort key because it is what `du` reports and what the disk gives back; logical
  is always shown beside it.
- `policy` matches on a normalized absolute path and only inside `Result.Root`. A class of `safe`
  means "this is regenerable", never "delete this".

CLI for M1a:

```
duckling scan --root DIR [--depth N] [--min-size 50M] [--top 15] [--json] [--follow-class]
```

Exit codes: `0` success (including per-path errors, which are reported), `2` bad usage or missing
root, `130` cancelled.

## Milestone split

The brief says split if it is too large. It is too large as one reviewable change, for three
reasons: Go is not installed, a TUI cannot be verified headlessly, and Bubble Tea adds three
dependencies before any scan logic exists.

| | **M1a — scanner** | **M1b — TUI** |
| --- | --- | --- |
| Scope | `scan` subcommand, policy table, text + JSON, tests | `tui` subcommand over the same `Result` |
| Dependencies | stdlib only | bubbletea, bubbles, lipgloss |
| Verifiable | yes — fixtures, byte counts, exit codes | only interactively; no automated assertion of rendering |
| Review surface | ~6 files, one package boundary | one package, consumes M1a types |
| Deletion | none | none |

M1b is only worth starting after M1a passes its acceptance criteria, because the TUI adds a
dependency and an unverifiable surface on top of numbers that must be right first.

## Acceptance criteria for M1a

1. `go vet ./...` and `go test ./...` pass. Every test uses `t.TempDir()`; no test touches `$HOME`
   or any real cache path.
2. `duckling scan --root <dir>` exits `0`, prints one line per candidate ≥ `--min-size` with
   allocated size, logical size, class, reason, path.
3. `--json` emits `{"version":1,"root":…,"size_kind":"allocated+logical",…}` with deterministic
   ordering (allocated desc, then path asc) so diffs are stable, plus `reclaim_estimate` and
   `reclaim_is_estimate: true`.
4. Sizes are correct against a fixture with known bytes: allocated = `st_blocks × 512`, logical =
   `st_size`; a sparse file shows logical ≫ allocated and the README says so.
5. A symlink pointing outside the root is recorded as `symlink` and never traversed; a symlink
   inside the root is treated the same way.
6. An unreadable directory appears in `errors` with the `errno` text, never as `0 bytes`; the walk
   continues past it.
7. An empty directory is `0 bytes` **and** `measured` — distinguishable from an error.
8. A hardlink trio is counted once; the fixture asserts the total.
9. A missing root exits `2` with a message; no scan output.
10. The binary imports no `os/exec`, opens nothing for writing, and creates no files. A test
    compares the fixture tree before and after the scan.
11. `SIGINT` cancels within one second and exits `130`.
12. README states: read-only scanner, no deletion, logical vs allocated, limitations, exact
    commands run, and what is not built yet.
13. `--root` is required. There is no default root and no "scan everything".

## Amendment — 11.02.2026 11:40pm CST (user decision)

The user wants a reclaim total in the first usable build, computed with the same rough math as
the Bash script, with the honest caveat moved into the TUI instead of removing the number.
That overrides the earlier "drop the number" decision in row 7.

What that means concretely:

- `Result.ReclaimEstimate` = sum of `Allocated` over candidates classed `safe` or `rebuildable`,
  the same aggregation `storage-scan.sh:226-228` performs. Not deduplicated across targets.
- The TUI prints it under the list as `estimated reclaim (rough): X` followed by one line: may
  double-count shared or hardlinked data; ignores compression, snapshots, and overlay
  filesystems; not a promise of freed space.
- The CLI prints per-entry sizes and the same estimate, with the same wording. `--json` carries
  `reclaim_estimate` plus `reclaim_is_estimate: true`.
- The word "safe" does not appear in the label. The class `safe` still exists as a category name,
  because the Bash config uses it, but it is never rendered next to the total.

The Perplexity roadmap (`.docs/px plan and response.md`, lines 133-143) argues for deferring the
number entirely. That argument is correct about the math; the user's decision is to ship the
number with a visible caveat now and revisit the model when a cleanup operation exists. This
amendment records the override rather than pretending the two agree.

## Validation

Nothing has been run against real personal directories. What was checked while planning:

- `bash -n` on all five scripts — four parse, `clean-arch.sh` fails at line 208.
- `du -B1` vs `--apparent-size` vs hardlink behavior on a `/tmp/opencode` fixture (above).
- `go version` / `pacman -Q go` — no toolchain present.
- Repo state: single commit, `README.md` is a stub, no `go.mod`, `site/index.html` untouched.

Not verified: the reported Steam `0.0B` bug, the "printf failed" error, the Discord warning
threshold. They are user reports from the export (§12.1) and none reproduce from reading these
files; they stay open until someone reproduces them on the real scripts.

## Rollback

Planning only — removing `.dev/docs/` and the `.dev/WORKLOG.md` entry returns the repo to the
initial commit. No script, config, or personal directory was modified.

## Caveats and follow-ups

- **Go is not installed.** Every acceptance criterion above is unverifiable until it is. That is
  the one blocking decision.
- The module path `duckling` is a placeholder. GitHub ownership and command-name collisions are
  still unresolved (export §2, §9), and choosing a `github.com/...` path now would bake in a
  decision that has not been made.
- Allocated bytes on btrfs/overlayfs/compressed filesystems is not the same as "space freed";
  the README must say so or the number will be over-trusted.
- The scanner assumes Linux for `st_blocks`. Cross-platform is a later decision, not a goal.
- Selection UX, cleanup execution, history/deltas, and the growth graph are explicitly out of
  scope (export §3 "Defer", §12.2).
