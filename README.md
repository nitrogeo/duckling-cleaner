# Duckling — storage insight and guarded cleanup for Linux

**Status: early but usable.** `duckling` scans the roots in its config, lets you select
`safe` / `rebuildable` paths, shows an exact plan, and removes only after you type
`yes`. There is no elevation and no shell execution.

The Bash scripts this replaces are not in this repository. They live in
`~/dotfiles/scripts/scripts/` (`storage-scan.sh`, `storage-clean.sh`, `storage-tui.sh`).
The migration decisions are in
[`.dev/docs/milestone-1-scanner-plan.md`](.dev/docs/milestone-1-scanner-plan.md); the
deletion design and its guards are in
[`.dev/docs/cleanup-layer.md`](.dev/docs/cleanup-layer.md).

## Build and run

```sh
go build -o duckling ./cmd/duckling

./duckling                 # scan configured roots, select, review, clean
./duckling config          # print the config path and values
./duckling scan --root ~/.cache --depth 2 --min-size 50M
./duckling scan --root --min-size 0      # --root with no value = current directory
./duckling scan --root ~/.cache --min-size 0 --json
./duckling tui --root ~/.cache --min-size 0
./duckling tui --root                    # the current directory
./duckling policy
```

`scan` requires a root: either a value or a bare `--root` for the working directory. A
relative value is resolved against home, as in the config, so the bare form uses the
absolute working directory rather than `.`. The interactive mode otherwise uses the
config below.

`./duckling` is used here because the build writes the binary into the repository. To
call it as `duckling`, build into a directory on your `PATH`
(`go build -o ~/.local/bin/duckling ./cmd/duckling`); `go install ./cmd/duckling` also
works if `$(go env GOPATH)/bin` is on `PATH`.

### Config

`~/.config/duckling/config.json` (or `$XDG_CONFIG_HOME/duckling/config.json`), created
on first run:

```json
{
  "roots": ["~/.cache"],
  "depth": 2,
  "min_size": "50M",
  "top": 0
}
```

A leading `~` is expanded, a relative path is read relative to home, and a root nested
inside another configured root is dropped (the shallow scan already covers it).
`--root`, `--depth`, `--min-size`, and `--top` override the file for one run.

### Interactive keys

| Key | Action |
| --- | --- |
| `↑` `↓` / `k` `j` | move |
| `space` | select / deselect a `safe` or `rebuildable` row |
| `a` / `n` | select all eligible / clear |
| `x` | build the cleanup plan |
| `e` | show per-path errors (when any) |
| `q` / `esc` / `ctrl+c` | quit (cancels a running scan) |

On the plan screen, type the word `yes` and press enter. `esc` goes back. After a
cleanup, `r` rescans and `q` quits.

## What the numbers mean

Every entry carries two sizes, and they answer different questions:

| Metric | Where it comes from | What it means |
| --- | --- | --- |
| **allocated** | `st_blocks × 512` | disk blocks the file occupies; the closest thing to what a cleanup could free |
| **logical** | `st_size` | the file's length; what `ls -l` and many other tools show |

They diverge in both directions. A 100 MB sparse file can be 0 allocated. A 1-byte file
costs 4096 allocated. Directory inode overhead is **not** counted, so totals can differ
slightly from `du`.

The summary line is:

```
estimated reclaim (rough): 1.2 GiB
```

That is the sum of allocated bytes over paths classified `safe` or `rebuildable`,
counting a nested match once. It is deliberately the same rough math the Bash watcher
used, and it is labelled as an estimate because it can be wrong in both directions:

- shared extents, hardlinked content, compression, snapshots, and overlay filesystems
  can make the real gain smaller than the number;
- anything outside the scanned roots, or below `--min-size`, is not counted at all.

It is not a promise of freed space, and it is not the number the cleanup plan uses —
the plan sums the selected paths only.

Hardlinked files are counted once per scan, keyed by `(device, inode)`, not by path.
The report prints how many duplicate inodes it skipped.

## Policy classes

`duckling policy` prints the table. Classes explain what a path is; only `safe` and
`rebuildable` can enter a cleanup plan, and the class is checked again immediately
before removal.

| Class | Meaning |
| --- | --- |
| `safe` | machine-generated, expected to be regenerated |
| `rebuildable` | fetched or rebuilt on demand |
| `review` | possibly valuable; look before acting |
| `never` | user data or protected state |
| `unknown` | no rule matched |

Rules are ported from the Bash watchlist and `config/protected-paths.txt`. Browser
caches are matched by directory name *inside* a protected profile root, so
`~/.config/google-chrome` is `never` while `~/.config/google-chrome/Default/Cache` is
`safe`.

## Safety properties

**Scanning**

- No file is opened for writing and no report file is created. Reading can still update
  access times on filesystems mounted without `noatime`.
- No subprocesses: neither the scanner nor the cleaner imports `os/exec`.
- No elevation.
- Symlinks are recorded as `symlink` and never followed, including links inside the root.
- An unreadable directory is reported as `unreadable` and the walk continues. It is
  never shown as 0 bytes. An empty directory is `0 bytes` and `measured` — distinct states.
- Cancellation stops the walk and marks the result partial.

**Cleanup**

- A target must sit strictly inside a configured root; `/` and the root itself are refused.
- Only `safe` and `rebuildable` paths are eligible, and the class is recomputed at apply
  time rather than trusted from the plan.
- A symlink is refused, never followed.
- Selecting a parent and its child plans the parent once.
- The plan is shown in full, with skipped paths and reasons, before anything happens.
- Deletion requires the literal word `yes`; there is no `--yes` flag.
- Each target reports its own outcome; one failure does not cancel the rest.

Nothing is sent to a trash or quarantine: removal is permanent. There is no audit log,
no active-application check, and a race between recheck and removal still exists. See
the cleanup doc for the full list.

## Tests

```sh
go vet ./...
go test ./...
```

All tests use `t.TempDir()`. They cover logical/allocated bytes, sparse files, hardlinks,
symlinks in and out of the root, unreadable directories (skipped when running as root),
empty directories, missing roots, depth/top/ordering, the reclaim double-count rule,
JSON shape, config expansion and nested roots, policy rechecks, symlink refusal, root
containment, nested selection, partial cleanup failure, and TUI state transitions
(including that `never` cannot be selected and that enter alone does not delete).

## Not built yet

Trash/quarantine, an audit log, sudo/system targets (`/var`, journal, pacman, flatpak),
history and deltas, growth graphs, and the Gum launcher. See `TODO.md` for the staged
plan and `.docs/px plan and response.md` for the source roadmap.

## Layout

```
cmd/duckling/     flags, config wiring, exit codes
internal/config/  JSON config, path expansion, nested-root dedupe
internal/scan/    walk, sizing, hardlinks, multi-root bundle
internal/policy/  classification table
internal/clean/   plan, revalidation, removal, outcomes
internal/report/  text and versioned JSON
internal/tui/     Bubble Tea scan/select/plan/clean interface
internal/units/   size parsing shared by flags and config
```

The scan, policy, and clean packages do not import the TUI. The CLI and the interface
read the same `scan.Result`.

## Dependencies

Direct: `github.com/charmbracelet/bubbletea v1.3.10`, `github.com/charmbracelet/lipgloss v1.1.0`
(both pinned in `go.mod`; transitive dependencies are listed there). Everything else is
the standard library; only the TUI uses either module.

Build toolchain: `go1.27.3 linux/amd64`.

## Known limitations

- Linux-only allocated sizes (`st_blocks`). Other platforms fall back to logical bytes;
  the build tag is in `internal/scan/stat_other.go`.
- A directory that cannot be read contributes no bytes to its ancestors, so a parent's
  total can be understated while the error is listed underneath it.
- `--min-size` filters on both metrics, so a large sparse tree is visible even when it
  occupies almost nothing.
- The terminal interface has a unit-tested view and update path, but no automated
  terminal-rendering test. It was smoke-tested in tmux.
- No real personal cleanup has been run; all cleanup evidence is from fixtures.
