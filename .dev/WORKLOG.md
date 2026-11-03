# duckling-cleaner — development worklog

Timeline for this repo: what was asked, what changed, what was checked, and what is still open.
Newest entries first, older entries untouched. New entries go above the `---`.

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
