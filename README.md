# Duckling — storage insight and cleanup for Linux

**Status: early. This is a read-only scanner. It does not delete anything.**

Duckling is a Go terminal application for seeing what is taking up space and, later, reviewing
cleanup. The current build scans one directory you name and reports what is there. There is no
deletion code, no elevation, and no default scan root.

The Bash scripts this ports are not in this repository. They live in
`~/dotfiles/scripts/scripts/` (`storage-scan.sh`, `storage-clean.sh`, `storage-tui.sh`). The
migration decisions and what was deliberately not carried over are in
[`.dev/docs/milestone-1-scanner-plan.md`](.dev/docs/milestone-1-scanner-plan.md).

## Build and run

```sh
go build -o duckling ./cmd/duckling
./duckling scan --root ~/.cache --depth 2 --min-size 50M
./duckling scan --root ~/.cache --min-size 0 --json
./duckling tui  --root ~/.cache --depth 2
./duckling policy
```

`--root` is required. Nothing is scanned by default.

| Flag | Default | Meaning |
| --- | --- | --- |
| `--root DIR` | none | directory to scan |
| `--depth N` | `2` | report directories up to N levels below the root (`-1` = unlimited) |
| `--min-size SIZE` | `50M` | hide entries below this in both metrics (`50M`, `512K`, `1.5G`, `0`) |
| `--top N` | `15` | show at most N paths (`0` = no limit) |
| `--json` | off | machine-readable output |

Exit codes: `0` success (including per-path errors, which are reported), `2` bad usage or a
missing/non-directory root, `130` cancelled with Ctrl-C.

## What the numbers mean

Every entry carries two sizes, and they answer different questions:

| Metric | Where it comes from | What it means |
| --- | --- | --- |
| **allocated** | `st_blocks × 512` | disk blocks the file occupies; the closest thing to what a cleanup could free |
| **logical** | `st_size` | the file's length; what `ls -l` and many other tools show |

They diverge in both directions. A 100 MB sparse file can be 0 allocated. A 1-byte file costs
4096 allocated. Directory inode overhead is **not** counted, so totals can differ slightly from
`du`.

The summary line is:

```
estimated reclaim (rough): 1.2 GiB
```

That is the sum of allocated bytes over paths classified `safe` or `rebuildable`, counting a
nested match once. It is deliberately the same rough math the Bash watcher used, and it is
labelled as an estimate because it can be wrong in both directions:

- shared extents, hardlinked content, compression, snapshots, and overlay filesystems can make
  the real gain smaller than the number;
- anything outside the scanned root, or below `--min-size`, is not counted at all.

It is not a promise of freed space. Nothing in this build frees anything.

Hardlinked files are counted once per scan, keyed by `(device, inode)`, not by path. The report
prints how many duplicate inodes it skipped.

## Policy classes

`duckling policy` prints the table. Classes explain what a path is; they are **not** deletion
permissions, and the scanner never acts on them.

| Class | Meaning |
| --- | --- |
| `safe` | machine-generated, expected to be regenerated |
| `rebuildable` | fetched or rebuilt on demand |
| `review` | possibly valuable; look before acting |
| `never` | user data or protected state |
| `unknown` | no rule matched |

Rules are ported from the Bash watchlist and `config/protected-paths.txt`. Browser caches are
matched by directory name *inside* a protected profile root, so `~/.config/google-chrome` is
`never` while `~/.config/google-chrome/Default/Cache` is `safe`.

## Safety properties of this build

- Read-only: no file is opened for writing, nothing is created, no report files. Reading can
  still update access times on filesystems mounted without `noatime`; Duckling does not write.
- No subprocesses: the scan path does not import `os/exec`.
- No elevation: no `sudo`, no system paths unless you point `--root` at them.
- Symlinks are recorded as `symlink` and never followed, including links inside the root.
- An unreadable directory is reported as `unreadable` and the walk continues. It is never shown
  as 0 bytes. An empty directory is `0 bytes` and `measured` — the two states are distinct.
- Cancellation stops the walk and marks the result partial.

## Tests

```sh
go vet ./...
go test ./...
```

All tests use `t.TempDir()`. They cover logical/allocated bytes, sparse files, hardlinks,
symlinks in and out of the root, unreadable directories (skipped when running as root), empty
directories, missing roots, depth/top/ordering, the reclaim double-count rule, JSON shape, the
TUI estimate disclaimer, and a before/after tree comparison proving the scan writes nothing.

## Not built yet

Deletion, selection and cleanup plans, sudo/system targets (`/var`, journal, pacman, flatpak),
history and deltas, growth graphs, and the Gum launcher. See the plan doc and `TODO.md`.

## Layout

```
cmd/duckling/     flags, exit codes, wiring
internal/scan/    one-root walk, sizing, hardlinks, errors
internal/policy/  classification table
internal/report/  text and versioned JSON
internal/tui/     Bubble Tea list over the same result
```

The scan and policy packages do not import the TUI. Any future interface (CLI, TUI, Waybar)
reads the same `scan.Result`.

## Dependencies

Direct: `github.com/charmbracelet/bubbletea v1.3.10`, `github.com/charmbracelet/lipgloss v1.1.0`
(both pinned in `go.mod`; transitive dependencies are listed there). The scanner, policy, and
report packages use the standard library only — the TUI is the only consumer of either.

Build toolchain: `go1.27.3 linux/amd64`.

## Known limitations

- Linux-only allocated sizes (`st_blocks`). Other platforms fall back to logical bytes and the
  build tag is in `internal/scan/stat_other.go`.
- A directory that cannot be read contributes no bytes to its ancestors, so a parent's total can
  be understated while the error is listed underneath it.
- `--min-size` filters on both metrics, so a large sparse tree is visible even when it occupies
  almost nothing.
- The terminal interface has a unit-tested view and update path, but no automated terminal
  rendering test. It was smoke-tested manually.
