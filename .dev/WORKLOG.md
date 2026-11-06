# duckling-cleaner — development worklog

Timeline for this repo: what was asked, what changed, what was checked, and what is still open.
Newest entries first, older entries untouched. New entries go above the `---`.

## 11.05.2026 12:28pm CST — Storage-cleaning reference doc from old project logs

### Overview

The user asked to review the old storage-cleaning logs from other AI threads under
`~/Documents/(01)-dev-git/@projects/` and produce a new reference file in
`duckling-cleaner/refs-from-old/` describing the logistical work that was actually done — exact
paths, sizes, commands, and directory-type categories — as bounds for what duckling should be able
to automate without an AI.

### What changed

- **`refs-from-old/storage-cleaning-reference.md`** (new): compiles exact deletions from the real
  clean logs (`clean-*.log`) and the 2026-10-20 `cleanup-log.txt`, plus the 11.02 backup audit and
  the storage-megadoc decisions. Grouped by directory type (app cache, dev toolchain, Steam
  non-game, trash, one-off installs, AI-tool backups), by command used (storage-clean.sh categories,
  `yay -Sc` vs `rm -rf ~/.cache/yay/*`, `paccache -r` vs `rm -rf /var/cache/pacman/pkg/*`,
  `journalctl --vacuum-size=200M`, `trash-empty 30`, `go clean -modcache`), with REVIEW/NEVER
  categories and the protected-paths list, pending human decisions, and the safety incidents
  (truncated-ELF 10.25, 32M-free emergency 10.26) that justify the bounds.

### Decisions

- Logistics only, not duckling design: this file records paths/sizes/commands/rules so the duckling
  design (in `internal/`) has an evidence base instead of a guessed target list.
- Distinguishes `yay -Sc` (old versions only) from `yay -Scc` (wipes DB too) and from `rm -rf
  ~/.cache/yay/*` — they are not interchangeable.
- Flags the known gap: duckling still has no snapshot/delta phase, so its target list is the
  hardcoded set above rather than "what actually grew since last time."

### Human actually learned

- None recorded this session (logistics review only).

### Validation

- Every path+size in §1 traced to a real log file (`clean-*.log`, `cleanup-log.txt`, backup-audit
  status.md); sizes marked "~" are session-doc estimates, everything else is exact bytes from logs.
- Not verified: nothing — this is a documentation compile, no code was executed against the machine.

### Subtasks

- [x] Review old storage-cleaning logs
- [x] Write `refs-from-old/storage-cleaning-reference.md`

### Follow-up

- Snapshot/delta phase for duckling (still draft in the old project's plan doc).

— Model: DeepSeek V4.1 Flash Free (opencode, provider: opencode)

## 11.05.2026 02:10am CST — Main menu, config roots with `cleanable`, cleanup commands, sudo unlock

### Overview

Implemented the M3 backlog from the plan of the same name: the interface opens on a
menu, roots in the config carry a `cleanable` flag, and the config holds cleanup
commands (trash, yay, pacman, journal) that the interface previews and runs. Root-only
steps run through an opt-in sudo unlock. The owner's real config was migrated from v1
to v2 by hand.

— Model: DeepSeek V4.1 Flash Free (opencode, provider: opencode)

### What changed

- **`internal/config/config.go`**: `Root` accepts the v1 string form and the v2 object
  form (`cleanable`, `override_protection`, `note`); new `commands` array
  (`name`, `about`, `measure`, `check`, `run`, `needs_root`, `disabled`) using argv
  lists only; `Normalize` refuses a cleanable `/` or home, drops nameless commands,
  and reports a command with no run step; `Default` seeds Trash, yay, pacman, journal.
- **`internal/policy/policy.go`**: `Rule.Source`, `Declared`, `WithDeclared`. A declared
  root becomes a `safe` rule; a builtin `never` rule at the same path still wins unless
  the root sets `override_protection`; deeper `never` rules keep winning on path length.
- **`internal/recipe/recipe.go`** (new): `Measure` (sizes paths with the scanner, no `du`),
  `Check`, `Run`, `RunAsRoot`, `Missing`, `Sudo`, `ScanAsRoot`. The only `os/exec` user.
- **`internal/tui/tui.go`**: `modeMenu`, `modeCommands`, `modeCommandPlan`,
  `modeCommandRunning`, `modeCommandDone`, `modeSudo`; `Deps` replaces the argument list;
  no scan until the owner asks; scans go through `sudo -n` when root is unlocked.
- **`cmd/duckling/main.go`**: builds the declared policy table from the config; `--root`
  on the command line counts as cleanable; `scan --bundle-json` / `--roots` / `--home` /
  `--min-size-bytes` are the internal path used by the root scan.
- **`README.md`**, **`TODO.md`**, usage text: the "no subprocesses / no elevation"
  claims replaced with the boundary that actually holds.
- **`~/.config/duckling/config.json`** (outside the repo): migrated to v2, keeping the
  existing `~/.cache` root. Now carries `cleanable: true` and the four recipes.

### Decisions

- **The password never touches the app's own state.** It is typed into a `secret` behind
  a pointer (Bubble Tea copies the model on every message, so a value field would copy
  the bytes), sent once to `sudo -S -v`, and zeroed. Every later root step uses `sudo -n`
  with sudo's own timestamp. Nothing is written to config, report, or screen.
- **`sudo -k` is not called on exit.** The timestamp belongs to the owner, not to
  duckling; expiring it would break the sudo they just typed for another shell.
- **Root scanning re-execs the binary** (`scan --bundle-json` through `sudo -n`) instead
  of opening files as root inside the TUI. One code path measures both cases, and the
  classifier stays in the parent's home rather than sudo's.
- **A `--root` argument is cleanable, a config root is not unless it says so.** The CLI
  form is an explicit action; the config form is a standing permission.
- **`override_protection` exists but is loud.** `/` and `~` are refused regardless, so
  "scan home, everything cleanable" cannot put `~/.ssh` one keystroke from deletion.

### Validation

- `go vet ./...`, `go test ./...` — pass (8 packages), including new tests:
  `policy/declared_test.go` (declared root, nested `never`, override, `/` refusal),
  `config/v2_test.go` (v1 strings still load, v2 objects, home refusal, default Trash
  recipe, unknown-field behavior), `recipe/recipe_test.go` (argv is not a shell, output
  and exit-code capture, `needs_root` refusal, `sudo -n` needs an unlock, password
  wiping, `Missing`), `tui/menu_test.go` (menu is first, no auto-scan, commands list,
  typed `yes` gate, masked password, `needs_root` skipped while locked),
  `tui/integration_test.go` (real scan of a temp fixture → select → plan → yes →
  removed → back to the menu; every screen renders).
- Real pty smoke test: `script -q` rendered the menu with 1 root, depth 2, 50 MiB, and
  "4 configured". The key injection did not reach the program under `script`, so the
  interactive loop itself was **not** driven in a terminal.
- `duckling scan --bundle-json --roots a,b` round-trips into a `scan.Bundle`
  (verified by parsing the output).
- **Not verified:** any real cleanup, any real `sudo` unlock, `yay -Sc --noconfirm`,
  and `journalctl --vacuum-time` privilege requirements. Everything deletion-shaped
  used `t.TempDir()` fixtures.

### Follow-up

- **02:12am: a stale binary, not a bad config.** `duckling` on `PATH` resolved to
  `~/.local/bin/duckling` from 11.03 05:40 — the pre-v2 build — so it rejected the v2
  config with `cannot unmarshal object into Config.roots.0 of type string`. Rebuilding
  into `~/.local/bin` fixed it. The parse error now names the expected version, so the
  next drift says which side is stale.
- Drive the interactive loop once in a real terminal: menu → commands → check → run the
  111 MB trash; then the P3 read-only trial is still outstanding.

---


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
