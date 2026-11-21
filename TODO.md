# TODO

Working list for Duckling. Two parts: the project plan (derived from the Perplexity
roadmap), then the current task with enough context to pick it up cold.

---

## 11.16.2026 09:45pm CST — Detectors: a directory that keeps rebuilding itself

**Status:** backlog · **Evidence:** `storage-management-megafix/docs/sessions/2026-11-16-oscillator-and-deep-sweep/status.md`
· **Context:** free space swung 0 ↔ 500M every 20–30 min. The culprit was not a growing directory at
all — it was a *failing retry loop*: Zen's scheduled backup rebuilt a 501M profile copy into
`backups/snapshots/staging-0` on every attempt, failed with `errorCode 9`, and tried again. The tell
was that **every file inside the staging dir shared one mtime second**, and that second equalled
`browser.backup.backup-debug-info.lastBackupAttempt`.

| # | Item | Why it matters |
| --- | --- | --- |
| 1 | **Retry-loop detector** — if a directory's files all share a single mtime second (or one mtime within ±2s), and the directory is >100M, flag it as "rebuilt in one pass, likely a failing job" | this class of churn is invisible to size-ranked scans, which is why three sessions of `du` never found it |
| 2 | **Oscillation watcher** — sample free space every 60s for 30 min, report peak→trough amplitude and period | turns "it keeps going to zero" into a measured cycle instead of a guess |
| 3 | **`editors` category** — `{Code,VSCodium,Cursor,desktop-plus}/CachedExtensionVSIXs` and its `.trash/` | 402M hid in `~/.config/Code/CachedExtensionVSIXs` while the script reported nothing; the big files sit in `.trash/` |
| 4 | **`lang` category** — npm `_cacache`, bun `install`, `~/.nvm/versions/*/lib/node_modules`, `~/.rustup/toolchains/*` | a single Node version carried 2.3G of global AI CLIs (`openclaw` 1.2G, `@google/gemini-cli` 954M) |
| 5 | **Browser CRX caches** — `extensions_crx_cache` (228M) and `component_crx_cache` (72M) | regenerable extension installers Chrome keeps forever |
| 6 | **Deep-tree breakdown for `~/.config` and `~/.local`** | both were 11G and had never been ranked; `du` at home top level hides the whole story |
| 7 | **"Repo parked inside a profile" detector** — flag `.git/objects/pack/*.pack` files found outside normal project roots | a 420M Firefox theme clone sat inside the browser profile; **376M of it was one git packfile**, invisible to any cache-based rule |
| 8 | **Pending decisions to encode as flags:** `~/.codex/packages` (851M, holds live releases — needs a "keep newest per family" rule), `~/.wine` (575M), stale Firefox `chrome-* = stupid ultima` (420M, a theme git repo not the live profile), `~/.local/delta.app` (211M duplicate), `~/.gemini` (260M separate install) | each needs a per-item approval prompt, not a category |
| 9 | **Never touch:** `~/.config/opencode/node_modules` (453M) while a session is live; `~/Applications` AppImages; `~/.local/share/Steam/steamapps/common` (4.2G of games) | documented so a future scan does not "find" them again |

**Not verified:** that disabling Zen's scheduled backup ends the churn; the retry loop is inferred from
matching timestamps and an empty destination.

Model: DeepSeek V4.1 Flash Free (opencode, provider: opencode)

---

## 11.12.2026 08:47pm CST — What actually refills the disk + selectable per-directory cleanup

**Status:** backlog · **Evidence:** `storage-management-megafix/docs/sessions/2026-11-12-dev-tooling-refill/status.md`
· **Context:** the disk went from 2.0G to 5.0M free in 48h. None of it was browser cache. Duckling's
target model should reflect what actually grows, and the cleanup UX should let the owner pick
individual directories rather than whole categories.

**The refill (measured):** `/opt/vscodium-bin` 612M installed 11.10 22:22 · `~/.npm/_cacache` 604M ·
`~/.bun/install` 183M · duplicated VS Code/VSCodium extension downloads ~380M ·
`~/.local/share/opencode/opencode.db` 117M and growing.

| # | Item | Where it belongs | Notes |
| --- | --- | --- | --- |
| 1 | **Selectable per-directory cleanup** — a Q&A/menu that lists each candidate with size, class and the effect of removing it, instead of only category presets | cleanup UI | owner explicitly asked for the "old Gemini script" style; categories stay as shortcuts on top |
| 2 | `~/.npm/_cacache` (604M) | `lang` category, `rebuildable` | `npm cache clean --force` |
| 3 | `~/.bun/install` (183M) | `lang` | `bun pm cache rm` |
| 4 | Rust `target/` dirs (554M in `~/bzmenu` alone, untouched since Feb) | `dev` | only directories literally named `target` that sit next to a `Cargo.toml`; never guess |
| 5 | `~/.config/{Code,VSCodium,desktop-plus}/CachedExtensionVSIXs` incl. `.trash/` (138M) | `editors` | the `.trash/` subdir is where the big files hide |
| 6 | `~/software/delta-app` + `~/.local/delta.app` | review | two copies of the same app, 210M each |
| 7 | `~/.config/ai.opencode.desktop/cli` (230M) | review | old CLI payload; confirm against the running desktop app |
| 8 | **Retention limits** the owner wants (mechanism TBD by the owner): Rust `target/`, npm, bun, `~/.cache/cliphist/db`, systemd coredumps | policy/config | Duckling should read a limit and report/suggest, not silently delete |
| 9 | **`/opt` and `/usr/lib/electron*` in the scanner** | scan roots | the current scan skips `/opt` without `--system`, which hid the 612M VSCodium install |
| 10 | **Do not treat these as reclaimable:** flatpak 4.7G object store (all live GTK/Wine deps), system Electron 1.44G (one pinned runtime per app), VS Code forks (each bundles its own Electron — cannot share) | documentation | prevents a future "why didn't you clean 6G" round |

**Not verified:** that cliphist has no retention configured (DB is 224M and grows every minute) and
whether `~/software/delta-app` duplicates `~/.local/delta.app`.

Model: DeepSeek V4.1 Flash Free (opencode, provider: opencode)

---

## 11.10.2026 10:19pm CST — Rules learned from a live bash-script cleanup

**Status:** backlog · **Source:** `storage-management-megafix/docs/sessions/2026-11-10-batch-c-zed-steam/status.md`
· **Context:** the owner is staying on `storage-clean.sh` until they have time to learn Go, so these
came out of a real 1.3G reclaim rather than a design session. Each one is a rule Duckling should
already know, not a feature to invent.

| # | Rule | Where it belongs | Why it matters |
| --- | --- | --- | --- |
| 1 | **Zed keeps one full agent binary per update and never prunes.** Keep the newest `v_*` per agent; delete the rest. Must span **both** `external_agents/registry/<agent>/` and the legacy `external_agents/<agent>/<agent>/` tree. | a builtin cleanup recipe / rule set | 285M of dead binaries on this machine; a registry-only check misses half of them |
| 2 | `~/.local/share/zed/languages` is a **download cache**, not an install. Safe on a full disk; re-fetched when a file of that language is opened. | new builtin target, class `rebuildable` | 505M |
| 3 | `~/.local/share/Steam/package` is a **download cache** (runtime zips/patches). Installed runtimes live in `ubuntu12_32` / `ubuntu12_64` / `steamrt64` and must never be confused with it. | Steam recipe | 486M, and it is the part that looks risky but is not |
| 4 | **`--min-size 50` hides real wins on a full disk.** On this machine it skipped Sublime (37M) and Go (26M). A 100%-full disk should lower the default threshold automatically, or say loudly what it skipped. | threshold policy | a "nothing to do" result that is actually 60M is the failure mode that makes the user distrust the tool |
| 5 | **Ignore-nothing contract:** a front-end must not silently drop CLI arguments. `storage --category caches --apply` opened a menu and exited "Cancelled." | TUI/arg parsing | silent no-op reads as a bug and wastes a 100%-full-disk emergency round |

**Not yet verified:** that Zed re-downloads a language server on demand, and that Steam launches
cleanly after `package/` is emptied. Both are re-download paths, but neither was exercised.

Model: DeepSeek V4.1 Flash Free (opencode, provider: opencode)

---

## Backlog — M3: config-driven targets, cleanup commands, main menu

**Status:** shipped 11.04–11.05.2026 · **Requested:** 11.03.2026 10:41am and 11:46pm CST ·
**Plan:** [`.dev/docs/config-driven-targets-and-commands.md`](.dev/docs/config-driven-targets-and-commands.md)
· **Decision:** D1 = (b), run gated, plus an opt-in sudo unlock

What the owner asked for, in their words: a main menu for the main modes; more and custom
directories to scan, editable in config, with **everything scanned cleanable**; and
**cleanup commands** in config — yay cache autoclean, `trash-empty`, journal vacuum *with
a recent-errors check first*, and choosing which of those to run — exposed as another
option in the interface.

| # | Item | Status |
| --- | --- | --- |
| 1 | `roots` as objects: `path`, `cleanable`, `note`, `override_protection`; v1 string roots still load | ✅ `internal/config`, tests for both shapes |
| 2 | a `cleanable` root produces selectable rows | ✅ `policy.WithDeclared` adds a `safe` rule for the subtree |
| 3 | builtin `never` still wins inside a cleanable root, with explicit override; `/` and `~` refused | ✅ `policy.WithDeclared`, tests |
| 4 | `commands` array: `measure`, `check`, `run`, `needs_root`, `disabled` | ✅ `internal/recipe`, the only `os/exec` importer |
| 5 | main menu: Scan / Cleanup commands / Unlock root / Quit | ✅ `modeMenu`, no auto-scan |
| 6 | README safety section rewritten | ✅ elevation and subprocess wording corrected |
| 7 | sudo unlock for root-only recipes and root scanning | ✅ password → `sudo -S -v` once, wiped; root steps via `sudo -n`; scan re-execs `duckling scan --bundle-json` as root |
| 8 | Trash recipe: size with the scanner, then `trash-empty` | ✅ default config, `measure` + `run`, no root needed |

**D1 — decided:** (b). `check` runs read-only and its output is shown; `run` needs the
plan screen and a typed `yes`. `needs_root` is printed rather than executed *until*
root is unlocked with `u`, and then it runs through `sudo -n`.

**Still open:** whether `yay -Sc --noconfirm` is correct on this machine, and whether
`journalctl --vacuum-time` accepts an unprivileged call (both recipes default to
`needs_root` for accuracy). A real cleanup has still not been run.

Model: DeepSeek V4.1 Flash Free (opencode, provider: opencode)

---

## Project plan — the main tasks

**Source:** `.docs/px plan and response.md` (Priorities 0–6), reconciled with
`.dev/WORKLOG.md` and the code that actually exists.
**Status as of:** 11.03.2026 12:35am CST.

| # | Task | Status |
| --- | --- | --- |
| P0 | Prerequisites: toolchain, disk headroom, scope agreed | ✅ done |
| P1 | M1a — read-only scanner, stdlib only | ✅ done |
| P2 | M1b — minimal Bubble Tea interface | ✅ done |
| P3 | First real-world read-only trial | ☐ next |
| P4 | Expand analysis targets, one at a time | ◐ config roots exist; no new target added yet |
| P5 | Cleanup execution design + implementation | ◐ first slice shipped; trash/audit/recovery not |
| P6 | History, growth visualization, packaging | ☐ not started |

### What each stage means

**P0 — Prerequisites.** Go installed, version recorded, disk headroom checked, the
thirteen M1a criteria enumerated, conflicts with the roadmap written down. Complete:
Go 1.27.3, 128 GB disk with ~1.5 GB free, plan in `.dev/docs/`.

**P1 — M1a scanner.** One explicit root, logical and allocated bytes recorded
separately, hardlinks deduplicated by `(dev, ino)`, unreadable/missing/symlink
states distinct from zero, deterministic text and JSON output, no subprocess or
elevation. Complete and covered by tests.

**P2 — M1b TUI.** Lists the scanner's result, selection/navigation, errors view,
cancel, quit, resizes. Complete, smoke-tested in a terminal.

**P3 — First real trial.** The owner names one directory; scan it read-only with
explicit depth and limits; compare a few entries against `du`; record performance
and anything confusing. **No deletion in this stage.** Gate: results understandable,
limitations visible, no scope expansion.

**P4 — More targets.** Add targets only from measured usage, one at a time. Each
needs documented ownership and eligibility rules, why it matters, whether it
reproduces, exclusions, accounting limits, fixture tests, and a read-only trial.
"Cache" is never automatically safe. Complete when every target has a policy entry
and evidence. Config-driven roots now exist, but no additional target has been
added beyond the ported watchlist.

**P5 — Cleanup execution.** A separate approval boundary, not a scanner extension.
Decide eligible object types and operations, selection and confirmation, revalidation
before operating, symlink/path containment, hardlink effects, failure reporting,
trash/quarantine, and audit/recovery. Constraints: no arbitrary `rm -rf`, no
elevation, no noninteractive destructive mode, one narrow target first, fixtures only,
explicit approval before any real cleanup.

**P6 — History and polish.** Versioned measurement history, incompatibility rules,
retention, growth graphs, packaging, deliberate platform support. Only after
scanning is trustworthy.

### Definition of done for every milestone

The worklog must contain: approved scope, changed files, the actual commands and
results, known limitations and untested cases, a review of the diff, an explicit
verdict (PASS / CHANGES REQUIRED / UNVERIFIED), and the next bounded task.

### Scope decisions that diverge from the roadmap

- **The reclaim estimate ships early.** The roadmap defers it; the owner asked for
  the Bash-compatible number with a visible disclaimer. Recorded in the plan doc's
  amendment.
- **P5 partly precedes P3/P4.** The owner asked for a usable `duckling` command that
  can select and clean paths before the first real read-only trial. The first slice
  is built and fixture-tested, but **no real cleanup has been run** and the P3 trial
  is still outstanding.

### Next up, in order

1. **P3:** run `duckling scan` read-only against one approved directory and compare
   a few lines with `du`. No deletion.
2. **P5 hardening:** decide whether deleted paths go to a trash/quarantine instead
   of permanent removal, and whether to write an audit log.
3. **P4:** add the next target only after the trial shows it matters.

---

## Task: default TUI, config roots, selection and cleanup (M2)

**Status:** shipped 11.03.2026 · **Scope:** config + multi-root scan + selection +
guarded removal · **Design:** `.dev/docs/cleanup-layer.md`

**Context.** `duckling` with no arguments now opens the interface over the roots in
`~/.config/duckling/config.json`, lists candidates, lets the user select
safe/rebuildable paths, shows an exact plan, and removes only after typing `yes`.
Selection, classification, and execution stay in separate packages.

### Guards (each has a test)

| Guard | Behavior |
| --- | --- |
| Root containment | a target must be strictly inside a configured root |
| Policy re-check | the class is recomputed at apply time; only safe/rebuildable pass |
| Symlinks | a symlink target is refused, never followed |
| Nested selection | a parent wins; its children are not deleted twice |
| Confirmation | plan screen, then the literal word `yes` plus enter |
| Filesystem root | `/` is rejected at plan and at apply time |
| Failure isolation | one failed path is reported; the rest still run |

### Steps

- [x] `internal/config` — JSON config, `~` expansion, nested-root dedupe, first-run create
- [x] `internal/scan.WalkRoots` — merge several roots into one bundle
- [x] `internal/clean` — plan, apply, revalidation, outcomes
- [x] TUI rewrite — selection, plan, typed confirmation, result view, rescan
- [x] `duckling` with no arguments opens the TUI; `config` subcommand added
- [x] Fixture tests for config, clean, and TUI state transitions
- [x] End-to-end tmux test: scan → select 2 → plan → yes → both removed → rescan
- [ ] P3 real read-only trial
- [ ] Trash/quarantine and audit log (P5 hardening)

---

## Task: Port the Bash storage workflow to Duckling (M1)

**Status:** M1a + M1b shipped 11.02.2026 · **Scope:** read-only scanner + TUI ·
**Plan:** `.dev/docs/milestone-1-scanner-plan.md` · **Evidence:**
`.dev/docs/evidence/bash-script-inventory.md`

**Context.** Duckling is a Go + Bubble Tea storage scanner/cleaner. The existing
workflow is `storage-scan.sh` (read-only report), `storage-clean.sh` (dry-run by
default), `storage-tui.sh` (Gum menu), plus two older scripts. The first milestone
was a read-only scanner with an explicit `--root`, a policy table, text + JSON
output, and fixture tests.

### Bash → Go mapping

The scanner's math is the part that must not be copied silently. Measured on a
throwaway fixture, not assumed:

| Case | `du -s -B1` | `stat` / `%s` |
| --- | --- | --- |
| 1-byte file | 4096 (allocated) | 1 (logical) |
| 100 MB sparse file | 0 (allocated) | 104857600 (logical) |
| hardlink trio | 4096 in one call; 3 × 4096 across three calls | 1 per path |

What the Bash scanner actually does:

- `du -B1` at `storage-scan.sh:138,141,171,219` → **allocated** bytes. `-B1` sets the
  unit, not the metric; `--apparent-size` would be needed for logical bytes.
- `find -printf '%s'` at `storage-scan.sh:193` and `storage-clean.sh:416` → **logical**
  bytes.
- So one report mixes both units, unlabelled.
- `du` deduplicates hardlinks *within one invocation*, but `watch_item` runs one
  `du -s` per target (`storage-scan.sh:214-229`), so hardlinked content inside two
  watch targets is counted twice.
- `RECLAIMABLE` (`storage-scan.sh:226-228`) sums those per-target results and prints
  it as "Estimated safe reclaim" (`:492`).
- Every measurement is wrapped in `2>/dev/null` and then `${b:-0}`
  (`storage-scan.sh:138,171,219-220`), so an unreadable path and an empty path look
  identical.

Go behavior:

| Metric | Go field | Rule |
| --- | --- | --- |
| Logical bytes | `Entry.Logical` | `st_size`, summed per entry |
| Allocated bytes | `Entry.Allocated` | `st_blocks × 512` on Linux; sort key |
| Inode identity | `devino{dev, ino}` | Count each inode once per scan; report duplicates skipped |
| Reclaim total | `Result.ReclaimEstimate` | **Same rough math as Bash**, on purpose, for now — sum of allocated bytes of `safe` + `rebuildable` candidates. Not deduplicated across targets, not a promise. |
| Status | `Entry.Status` | `measured`, `unreadable`, `missing`, `symlink` — never `0` |

The reclaim total is a deliberate compromise, not a correctness claim:

- It is shown in the **TUI** with a one-line disclaimer under it: an estimate, may
  double-count shared/hardlinked data, does not account for compression, snapshots,
  or overlay filesystems, and is not a promise of freed space.
- The CLI prints per-entry numbers; `--json` carries `reclaim_estimate` as a number
  plus `"reclaim_is_estimate": true`.
- Wording never says "safe", "guaranteed", or "will free". The number is labelled
  `estimated reclaim (rough)`.

### Steps

- [x] Install Go (`sudo pacman -S --needed go`) and record `go version` — go1.27.3
- [x] M1a: `go.mod`, `cmd/duckling`, `internal/scan`, `internal/policy`, `internal/report`
- [x] M1a tests: temporary fixtures only
- [x] M1a README: honest status + real commands
- [x] M1b: Bubble Tea list over the same `Result`, with the reclaim estimate + disclaimer
- [x] Manual terminal smoke test on a fixture, not real storage
- [ ] Onward: one approved real directory, read-only

### Not in this task

Sudo/system targets, history/deltas, growth graphs, the Gum launcher, and any
`bash -c` custom-step equivalent.
