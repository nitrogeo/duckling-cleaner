# duckling-cleaner — development worklog

Timeline for this repo: what was asked, what changed, what was checked, and what is still open.
Newest entries first, older entries untouched. New entries go above the `---`.

## 11.03.2026 11:47pm CST — Plan only: config targets, command recipes, main menu

### Overview

The owner asked for three things (main menu; custom scan roots with everything cleanable;
cleanup commands in config) and asked for a plan before code. Nothing implemented. Two
findings changed the shape of the request, and one of them is a real trap.

— Model: DeepSeek V4.1 Flash Free (opencode, provider: opencode)

### What changed

- **`.dev/docs/config-driven-targets-and-commands.md`** (new): five ordered steps, config
  schema v2 with v1 compatibility, precedence rules for `cleanable` vs builtin `never`,
  the `internal/recipe` package that would become the only `os/exec` importer, risks, and
  three decision points.
- **`TODO.md`**: new M3 backlog section with the six items and why each is not config-only.

### Decisions

- **"All scanned dirs cleanable" is a policy change, not a config field.** Eligibility is
  hardcoded in `tui.go:287`, `clean.go:75`, and `clean.go:143`; a new JSON key would be
  dropped silently by `json.Unmarshal`. Writing the config first would have looked like a
  fix and changed nothing.
- **Builtin `never` outranks a config root** unless the root sets `override_protection`,
  and `/` and `~` are refused even then — otherwise "scan home, everything cleanable" puts
  `~/.ssh` one keystroke from deletion.
- **Not coded yet.** D1 (does a configured command run, or is it only printed?) changes
  the safety story in the README, so it waits for the owner.

### Validation

- Claims above read from source, not assumed: `policy.Classify` prefix-subtree matching,
  the three eligibility sites, `config.go` flat struct, `tui.New` scanning immediately.
- **Not checked:** whether `yay -Sc` honours `--noconfirm` on this machine, and whether
  `journalctl --vacuum-*` needs root here. Both are flagged as probes in the plan.
- No code, no tests run beyond the earlier `go test ./...` pass.

### Follow-up

- Owner answers D1; then Step 1 (config v2) and Step 2 (policy) are each independently
  shippable.

---


## 11.03.2026 12:40am CST — A bare `--root` means the current directory

### Overview

The owner built the binary, ran `duckling` (not on `PATH`), then `./duckling tui --root`
and got `flag needs an argument: -root`. Neither is a defect, but the second is a real
ergonomic gap: for a tool whose headline action is "look at what grew here", requiring a
value to say "here" is friction. `--root` with no value now scans the working directory
for both `tui` and `scan`.

— Model: DeepSeek V4.1 Flash Free (opencode, provider: opencode)

### What changed

- **`cmd/duckling/main.go`**: `fillBareRoot` rewrites a valueless `--root`/`-root`
  followed by another flag or nothing into `--root=<working directory>`; `withBareRoot`
  supplies the directory and is applied in `run` to `scan` and `tui`. Usage text and both
  flag descriptions say what the bare form means.
- **`cmd/duckling/main_test.go`** (new): table tests over the rewrite (absent, `--root
  DIR`, `--root=DIR`, bare at end, bare before another flag, bare twice) plus a parse
  test proving the arguments that used to fail now parse.
- **`README.md`**: the bare form, why it is not `.`, and how to call the binary as
  `duckling` (`~/.local/bin` is on this machine's `PATH`; `~/go/bin` is not).

### Decisions

- **An absolute working directory, not `.`.** `config.Expand` resolves a relative path
  against home, so `--root .` would have meant `$HOME` — a silent, wrong scan of home.
- **Rewriting arguments, not `IsBoolFlag`.** Making `--root` a boolean flag is the
  textbook trick, but Go then stops consuming the value, so `--root /y` would break.
  Rewriting before `Parse` leaves every documented form untouched.
- **No `PATH` change.** Adding `~/go/bin` to the owner's shell config is machine work this
  task does not own; the README states the two working options instead.

### Validation

- `go vet ./...`, `go test ./...` — pass, including the new tests.
- `go build -o duckling ./cmd/duckling` — pass.
- In `/tmp/opencode/bare-root-demo`: `duckling scan --root` reported
  `root: /tmp/opencode/bare-root-demo`; `duckling tui --root --min-size nonsense` reached
  config validation instead of flag parsing, which is the failure that was reported;
  `duckling scan --root <dir> --json` unchanged.
- **Not checked:** the interactive TUI itself was not launched (a bare `--root` now opens
  it, and the terminal was not available for a render test). No deletion path was
  exercised.

### Follow-up

- Real read-only trial on the owner's machine is still the next step in `TODO.md`.

---


## 11.03.2026 12:02–12:20am CST — Default TUI, config roots, selection and guarded cleanup

### Overview

Made `duckling` usable with no arguments: it opens the interface, scans the roots from a
JSON config, lists candidates with class and sizes, lets the owner select `safe` /
`rebuildable` paths, shows an exact plan, and removes them only after the word `yes` is
typed. This is the first build that deletes anything. All deletion evidence is from a
fake home and tmux; no real personal path has been touched.

### What changed

- **`internal/config/config.go`** (new): `~/.config/duckling/config.json`, created with
  defaults on first run; `~` expansion, home-relative paths, nested-root dedupe, `/`
  refused, bad JSON reported.
- **`internal/scan/bundle.go`** (new): `WalkRoots` merges several roots into one
  `Bundle`; a missing root becomes a warning, and only an all-roots failure is an error.
- **`internal/clean/clean.go`** (new): `Build` validates candidates against roots and
  policy and collapses nested selections; `Apply` rechecks each target (containment,
  class, `Lstat` symlink) immediately before `RemoveAll`; per-target outcomes.
- **`internal/tui/tui.go`** (rewritten): scan → list → plan → apply → result, with
  checkboxes, select-all/clear, errors view, typed confirmation, rescan, and resize
  handling.
- **`cmd/duckling/main.go`**: no arguments launches the TUI; new `config` subcommand;
  `tui` accepts `--config` and an optional `--root` override; `scan` still requires
  `--root`.
- **`internal/units/size.go`** (new): size parsing moved out of `package main` so config
  and flags share one parser.
- **`README.md`**, **`TODO.md`**, **`.dev/docs/cleanup-layer.md`** (new),
  **`.dev/human-learning.md`** (new): behavior, staged plan, deletion design, and the
  filesystem concepts behind the numbers.

### Decisions

- **P5 partly precedes P3/P4.** The Perplexity roadmap puts cleanup last; the owner
  asked for a working `duckling` first. That divergence is recorded in `TODO.md`, and
  the real read-only trial is still the next step.
- **Permanent removal, not trash.** A quarantine changes both safety and space
  accounting (a move to another filesystem frees nothing), so it is its own decision,
  not a hidden default.
- **The typed `yes` is the confirmation.** No `--yes`, no single-key delete. `esc`
  leaves the plan.
- **Policy is rechecked, not trusted.** The plan carries a class for display; `Apply`
  recomputes it, which is what makes a stale plan harmless.
- **Class stays informational.** Only `safe` / `rebuildable` are selectable; `review`
  and `unknown` are not silently upgraded.
- **Config is JSON, stdlib.** No TOML dependency for six fields.

### Validation

- `gofmt -l .` empty; `go vet ./...` clean; `go test -count=1 ./...` → 43 tests across
  7 packages, all `ok`.
- Fixture TUI run (fake `$HOME=/tmp/opencode/dkhome`, two cache dirs + a `docs/` dir):
  - list showed `2.9 MiB` and `1.9 MiB`, both `safe`, checkboxes and disclaimer;
  - selecting both and pressing `x` showed `2 targets · 4.8 MiB allocated`;
  - typing `yes` + enter produced `2 removed · 0 failed · 4.8 MiB allocated removed`;
  - `ls` confirmed both caches gone and `docs/keep.txt` intact;
  - `r` rescanned to `0 files · 0 dirs`.
- `duckling config` created the file and printed the resolved values; `scan` on the same
  fixture matched `du`-style allocated bytes.
- **Not verified:** no real personal cleanup, no trash/audit, no concurrent-modification
  race test, no terminal-rendering automation (manual tmux only).

### Subtasks

- [x] Config package + first-run creation
- [x] Multi-root scan bundle
- [x] Selection, plan, typed confirmation, apply, result, rescan
- [x] Guards with tests: containment, recheck, symlink, nesting, `/`, partial failure
- [x] `duckling` with no arguments and `duckling config`
- [x] Worklog, cleanup design doc, learning notes, README, TODO
- [ ] P3 real read-only trial
- [ ] Trash/quarantine and audit log

### Follow-up

- The two earlier items remain: no real directory scanned yet, and the CLI `130` path is
  tested at the scan layer but not end-to-end.
- The human-learning doc is deliberately about this work's mechanics (blocks, inodes,
  symlinks, MVU), not browser behavior.

— Model: DeepSeek V4.1 Flash Free (opencode, provider: opencode)

---

## 11.02.2026 11:26–11:52pm CST — M1a scanner + M1b TUI, first runnable build

### Overview

Implemented the first runnable Duckling build: a Go read-only scanner with a policy table, text
and JSON output, and a Bubble Tea list over the same result. Go 1.27.3 was installed first. The
reclaim total is computed with the same rough math as the Bash watcher and shown with a
disclaimer, per the user's decision at 11:38pm. No deletion path exists, no sudo, and nothing was
scanned outside `/tmp/opencode` fixtures.

### What changed

- **`go.mod`, `go.sum`** (new): `module duckling`, Go 1.27. Direct deps `bubbletea v1.3.10` and
  `lipgloss v1.1.0`; the scanner, policy, and report packages are stdlib-only.
- **`cmd/duckling/main.go`** (new): `scan`, `tui`, `policy` subcommands, flags, exit codes.
- **`cmd/duckling/size.go`** (new): `50M` / `512K` / `1.5G` / plain-MiB parsing.
- **`internal/scan/scan.go`** (new): one `WalkDir` per root, depth/top/min-size, per-entry
  logical + allocated bytes, hardlink dedupe by `(dev, ino)`, explicit error entries,
  cancellation, reclaim estimate.
- **`internal/scan/stat_linux.go`, `stat_other.go`, `display.go`** (new): allocated bytes from
  `st_blocks × 512`; non-Linux fallback; `~` shortening.
- **`internal/policy/policy.go`** (new): SAFE / REBUILDABLE / REVIEW / NEVER / UNKNOWN table
  ported from the Bash watchlist and `protected-paths.txt`, including the name-pattern rule that
  keeps a browser profile `never` while its `Cache` subdirectory is `safe`.
- **`internal/report/text.go`, `json.go`, `format.go`** (new): human table, versioned JSON
  (`version: 1`), `ReclaimNote` as the single source of the disclaimer text.
- **`internal/tui/tui.go`** (new): Bubble Tea list, scrolling, errors view (`e`), cancel (`q`,
  `esc`, `ctrl+c`), estimate + disclaimer footer.
- **`README.md`**: replaced the 2-line stub with honest status, real commands, the accounting
  contract, safety properties, dependencies, and known limitations.
- **`.gitignore`**, **`TODO.md`**, **`.dev/docs/milestone-1-scanner-plan.md`**: status and task
  context; the plan gained an amendment recording the reclaim-number override.

### Decisions

- **The reclaim number ships, labelled as an estimate.** The user chose the Bash-compatible sum
  over the stricter "no total" position in the Perplexity roadmap. The label is "estimated
  reclaim (rough)", never "safe", and the disclaimer is one shared constant so CLI, JSON, and TUI
  cannot drift.
- **Nested policy matches count once.** A shallow path wins over its own children, which is what
  the Bash fixed watchlist got for free. Otherwise a safe parent plus a safe child would double
  count.
- **No `bubbles` dependency.** The list is ~80 lines of hand-rolled viewport; only the view/update
  path is unit-tested.
- **Symlinks are never followed, including inside the root.** Stricter than the brief required,
  simpler to reason about, and the entry is still reported.
- **`--min-size` filters on both metrics** so a large sparse tree is not hidden because it
  occupies nothing.

### Validation

- `go version` → `go1.27.3-X:nodwarf5 linux/amd64` (installed via `pkexec pacman -S go`).
- `gofmt -l .` → empty; `go vet ./...` → clean; `go test ./...` → 28 tests, all packages `ok`.
- Fixture run (`/tmp/opencode/fix`, 3 MB + 1.2 MB + a hardlink + a symlink to `/etc`):
  `scan --min-size 0 --depth 2` → 4.0 MiB allocated / 4.0 MiB logical, `1 duplicate inode not
  double-counted`, `1 error: symlink /tmp/opencode/fix/etc-link not followed`, exit 0.
- `--json` → `version 1`, `size_kind: "allocated+logical"`, `reclaim_is_estimate: true`.
- Missing root → exit 2; no `--root` → exit 2.
- TUI smoke test in tmux at 100×28: renders header, table, estimate, disclaimer, keys; `q`
  exits 0. A `script(1)` harness did **not** deliver keystrokes reliably — that was the harness,
  not the app.
- **Not verified:** no scan of real personal storage, no visual check of colour/theme choices, no
  performance measurement on a large tree.

### Subtasks

- [x] Install Go and record the version
- [x] M1a scanner, policy, text + JSON
- [x] Fixture tests (28)
- [x] M1b Bubble Tea list with estimate + disclaimer
- [x] README and task context
- [ ] One approved real directory, read-only
- [ ] Selection UX, cleanup plan/apply layer (separate approval)

### Follow-up

- The helper subagent's review of the measurement path found no defects on seven checks; one
  known limitation is recorded in the README: an unreadable directory contributes no bytes to its
  ancestors.
- Revisit the reclaim model when a real cleanup operation exists; the estimate is a placeholder.

— Model: DeepSeek V4.1 Flash Free (opencode, provider: opencode)

---

## 11.02.2026 10:45–10:57pm CST — Planning: Bash → Go scanner migration map

### Overview

Perplexity's handoff asked for a compact migration map before any implementation: what the five
Bash storage scripts actually do, which parts of the Duckling context export constrain a port,
what the minimal Go structure should be, and what must not be carried over. This entry records
the plan only. **No application code was written, no script was modified, and no cleanup ran.**

### What changed

- **`.dev/docs/milestone-1-scanner-plan.md`** (new): migration map (22 Bash behaviors → Go
  decisions), the evidence behind each row, the requirements table from the export, the proposed
  Go layout and core types, the M1a/M1b split, 13 acceptance criteria, and the rollback note.
- **`.dev/docs/evidence/bash-script-inventory.md`** (new): raw read-only inventory of the five
  scripts produced by the `helper` subagent, with a header correcting two of its claims.
- **`.dev/WORKLOG.md`** (new): this timeline.
- **`investigation-report.md`** (deleted from the repo root): the helper wrote its report there
  instead of returning it; moved into `.dev/docs/evidence/`.

### Decisions

- **Split the first milestone.** M1a is the CLI scanner with zero dependencies; M1b is the Bubble
  Tea list on top of the same result type. A TUI cannot be verified headlessly, Go is not
  installed yet, and Bubble Tea would add three dependencies before any scan logic exists.
- **Report allocated and logical bytes, both labelled.** The Bash scanner mixes them
  (`du -B1` is allocated, `find %s` is logical) and then prints a single "estimated safe reclaim"
  number. Verified on a fixture, not assumed.
- **Drop the reclaim estimate.** Summing per-target sizes double counts hardlinks across separate
  `du` invocations and says nothing about what a filesystem will actually release.
- **No default root.** `--root` is required so no real storage is ever scanned by accident.
- **Module path `duckling`** (no domain) until GitHub ownership and the command-name collision
  check are resolved; it does not need a decision that has not been made.
- **Policy class explains, it never authorizes.** SAFE/REBUILDABLE/REVIEW/NEVER is a sorting and
  explanation tool, per export §12.1.

### Validation

- Read all five scripts, `protected-paths.txt`, `custom-steps.conf`, `docs/decisions.md`, and the
  571-line context export. No other filesystem location was searched.
- `bash -n` on the five scripts: four parse; `clean-arch.sh` fails with
  `syntax error near unexpected token 'else'` at line 208. It cannot run as-is.
- Measurement semantics checked on a throwaway fixture in `/tmp/opencode`: allocated vs logical,
  sparse file, hardlink dedupe within one `du` call vs triple counting across calls.
- **Blocked:** `go version` → `command not found`; `pacman -Q go` → not installed. No acceptance
  criterion above is verifiable until that changes. Installing Go needs approval.
- **Not verified:** the reported Steam `0.0B` bug, the "printf failed" error, and the Discord
  warning threshold. None reproduce from reading these files.

### Subtasks

- [x] Locate and read the project-context export and the real scripts
- [x] Inventory Bash behavior, targets, and destructive commands with line citations
- [x] Write the migration map and the milestone acceptance criteria
- [ ] **Approval of the M1a scope**
- [ ] Install or locate a Go toolchain
- [ ] M1a: scanner, policy table, text + JSON, fixture tests
- [ ] M1b: Bubble Tea list

### Follow-up

- Decide Go installation (`sudo pacman -S go`) or an existing toolchain path.
- Re-decide later, not now: name, GitHub owner, whether the Gum launcher survives alongside the TUI.
- Execution/dry-run/preview layer is deliberately unbuilt and undesigned beyond the safety rules
  in the plan.

— Model: DeepSeek V4.1 Flash Free (opencode, provider: opencode)
— Helper: `helper` subagent, `openrouter/thinkingmachines/inkling:free` (script inventory only)

---
