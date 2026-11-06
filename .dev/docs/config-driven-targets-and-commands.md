# Plan: config-driven targets, cleanup commands, main menu

- **Goal:** the owner edits one JSON file to control which directories are scanned, which of
  those are cleanable, and which cleanup commands the interface offers — plus a main menu so
  the modes are visible instead of implied.
- **Status:** shipped 11.05.2026 — implemented as D1 = (b) plus an opt-in sudo unlock.
- **Asked by:** owner, 11.03.2026 10:41am and 11:46pm CST.
- **Author:** DeepSeek V4.1 Flash Free (opencode, provider: opencode)
- **Related:** `internal/config/config.go`, `internal/policy/policy.go`, `internal/clean/clean.go`,
  `internal/tui/tui.go`, `.dev/docs/cleanup-layer.md`, `README.md` §Safety properties.

---

## 1. What the owner actually asked for

Three requests, one hidden conflict:

1. **A main menu** for the main modes (`10:41am`).
2. **More and custom directories** to scan, editable in config; **everything scanned should be
   cleanable** (`11:46pm`).
3. **Cleanup commands** in config — yay cache autoclean, `trash-empty`, journal vacuum *with a
   recent-errors check first*, and selecting which of those to run (`10:41am`, refined `11:46pm`).

The conflict is in (2) and (3): both are described as "just config", and neither is.

- **(2) cannot be config-only.** Eligibility is decided in three code paths that all hardcode the
  same two classes: `internal/tui/tui.go:287` (`eligible`), `internal/clean/clean.go:75`
  (`Build`), `internal/clean/clean.go:143` (`recheck`). Adding `"cleanable": true` to JSON today
  would be **silently ignored** — Go's `json.Unmarshal` skips unknown fields without complaint.
  You would edit the file, see nothing change, and have no error to explain why.
- **Adding a root today can produce zero usable rows.** `Classify` matches a rule against the path
  *and everything beneath it* (`policy.go:96`). So `~/Downloads` as a root is `never` top to
  bottom, and `~/dev` matches no rule at all (`unknown`). Both render as an unscannable list —
  which is exactly the complaint behind "all scanned directories should be cleanable".

## 2. What I found (evidence)

| Fact | Where |
| --- | --- |
| Eligibility is `safe` or `rebuildable`, checked in three places | `tui.go:287`, `clean.go:75`, `clean.go:143` |
| Policy rules are prefix-subtree; `never` covers children | `policy.go:76-99` |
| `~/Downloads` is hardcoded `never`; `~/dev` matches nothing | `policy.go:193` (and no rule for `dev`) |
| Config is a flat struct; unknown JSON keys are dropped silently | `config.go:27-38`, standard `json.Unmarshal` |
| Roots are deduped shallow-first; nested roots dropped with a warning | `config.go:113-137` |
| Relative paths resolve against **home**, not cwd | `config.go:156-176` |
| Nothing imports `os/exec`; it is a stated property | `scan.go:4` comment, `README.md` §Safety properties |
| TUI starts scanning immediately; no menu state exists | `tui.go:26-33`, `tui.go:92-100` |
| Class is already table-driven, so a policy rule is enough to make a row selectable | `policy.go:76`, `tui.go:286-288` |

Inference (not yet measured): `pacman -Sc` and both `journalctl --vacuum-*` variants need root;
`yay -Sc` prompts for confirmation, so it would block or default under a non-tty child process.
Those need checking at implementation time, per recipe.

## 3. Assumptions and unknowns

- **Assumption:** the owner is the only writer of this config, so "config is executable content" is
  acceptable *if it is documented and gated*. This is the load-bearing assumption for D1.
- **Assumption:** commands should re-use the existing scanner for sizing (`measure`) rather than
  spawning `du`.
- **Unknown:** whether the owner wants the journal vacuum at all, given it needs root and duckling
  refuses elevation. Answerable by D1's `needs_root` handling.
- **Unknown (needs a probe):** whether `yay`/`pacman` honour `--noconfirm` for the specific `-Sc`
  form on this machine.

## 4. Plan

Ordered by dependency. Each step is independently shippable and testable.

### Step 1 — config schema v2, backward compatible

`internal/config/config.go`. New shape; v1 files keep working.

```json
{
  "version": 2,
  "roots": [
    {"path": "~/.cache", "cleanable": true, "note": "regenerates"},
    {"path": "~/dev/archive", "cleanable": true},
    {"path": "~/Downloads", "cleanable": true, "override_protection": true}
  ],
  "depth": 2, "min_size": "50M", "top": 0,
  "commands": [
    {
      "name": "yay build cache",
      "about": "AUR build dirs; regenerates on the next build",
      "measure": ["~/.cache/yay"],
      "run": ["yay", "-Sc", "--noconfirm"],
      "needs_root": false, "enabled": true
    },
    {
      "name": "systemd journal",
      "about": "drops archived journal entries older than 14 days",
      "check": ["journalctl", "-p", "err", "-b", "--no-pager", "-n", "40"],
      "run": ["journalctl", "--vacuum-time=14d"],
      "needs_root": true
    }
  ]
}
```

- `Root` unmarshals from either `"~/.cache"` (v1) or the object form. `version` absent means 1.
- `measure` is sized by the existing scanner — no process spawned, no `du` parsing.
- `check` is a read-only argv preview; `run` is the destructive argv. Both are **argv arrays**, never
  a shell string, so pipes and `$(...)` are impossible by construction.
- Validate on load: `run` must be non-empty when `enabled`; `needs_root` set on a recipe that is
  also run is reported, not corrected.
- **Validate:** table test for v1→v2 (old `roots: ["~/.cache"]` still scans `~/.cache`), a test for
  the object form, and a test that an unknown key still loads (forward compatibility).

### Step 2 — make "cleanable" real, without losing the `never` guard

`internal/policy` gains `Source` on `Rule` (`builtin` / `config`) and a constructor that takes the
config roots. `config.Normalize` keeps doing path shaping; a new `policy.FromConfig(defaults, roots, home)`
layers them.

Rules of precedence, in this order:

1. A root declared `cleanable` adds a `safe` rule for its subtree — reason `"declared cleanable in
   config"`.
2. If that root **contains** a builtin `never` path (e.g. `~` contains `~/.ssh`) or **is** one
   (e.g. `~/Downloads`), the builtin wins and the root loads with a warning — unless
   `override_protection: true`, which lets the config rule sit above the builtin and is echoed
   loudly at load and on the plan screen.
3. `/` and `~` are refused as `cleanable` even with `override_protection`; the warning says why.

**Validate:** tests for each branch; one asserting that a `cleanable` root produces selectable rows
(the current bug), one asserting `~/.ssh` stays `never` under a cleanable `~`, one asserting the
override is reported.

Steps 1–2 are the whole of "edit the directories I scan and what's cleanable".

### Step 3 — main menu

`internal/tui/tui.go`: insert `modeMenu` **before** `modeScanning`, and stop auto-scanning from
`New`. Menu items: **Scan & clean**, **Cleanup commands**, **Config**, **Quit**. Selecting a mode
starts the existing flow, so nothing below the menu changes. `Config` shows the path, the effective
roots, and each root's class and warnings — read-only, no editor.

**Validate:** extend `internal/tui/tui_test.go` state-transition table: menu is the first mode, scan
is not started until chosen, `q` from the menu quits, cancelling a scan returns to the menu rather
than the process exiting.

### Step 4 — command recipes (the trust-boundary step)

New package `internal/recipe`, the **only** place that imports `os/exec`.

- `Measure` → existing scanner over the recipe's paths.
- `Check` → runs the read-only argv, captures combined output, shows it on a scrollable screen
  before anything is confirmed. This is what makes "vacuum the journal, but show me recent errors
  first" work: `journalctl -p err -b -n 40` is the `check`, `journalctl --vacuum-time=14d` is the `run`.
- `Run` → requires the plan screen and the literal word `yes`, same as path deletion. Output is
  captured and displayed with the exit code.
- `needs_root: true` → the `check` still runs (it may succeed unprivileged); `run` is never executed.
  The screen prints the exact command to paste instead, which keeps the no-elevation promise honest.
- No shell: `exec.Command(name, args...)`, no `sh -c`, no stdin piping. A recipe that needs a pipe
  is two recipes or an `sh -c` the owner runs by hand.

**Validate:** tests against `/bin/echo` and `/bin/false` for run/exit-code capture, a
`needs_root` refusal test, a no-shell test (an argument containing `;` is passed literally to the
child rather than interpreted), and a golden test for the screen.

### Step 5 — documentation that stops lying

`README.md` currently promises "No subprocesses: neither the scanner nor the cleaner imports
`os/exec`" and "no shell execution". Step 4 makes the first false and keeps the second true. The
safety section is rewritten to state the new boundary in those words: *duckling runs argv arrays
from your own config, never a shell, never with elevation, never without a typed `yes`.* Plus a
`TODO.md` update (see below) and a worklog entry.

**Validate:** read the README against the code; every claim in it must still be true.

## 5. Risks and rollback

| Risk | Detect | Roll back |
| --- | --- | --- |
| Config becomes code; a malicious or careless edit deletes more than intended | The plan screen shows exact argv; nothing runs without `yes` | Drop `commands` back to `check`-only by config alone; the package stays unused |
| Interactive command hangs the TUI (`yay -Sc` without `--noconfirm`) | Child has no TTY; test captures it | Add `--noconfirm` recipes, or a per-recipe timeout (not in this plan) |
| `override_protection: true` on `~` deletes real data | Refused by rule 3 above, plus plan screen | Remove the flag; builtin `never` returns immediately |
| v2 schema breaks an existing config | `Load` returns a parse error naming the file | Keep v1 accepted; the field is additive |
| Journal vacuum destroys evidence of the very errors you wanted to read | `check` runs and is shown *before* `run` | Vacuum by time (`--vacuum-time`) not `--vacuum-size`; the check screen is the audit |

## 6. Decision points

**D1 — how far should a configured command go?** This is the one that changes the design, and it is
the whole reason this is a plan and not a patch.

- **(a) Show, don't run.** Duckling sizes the target and prints the exact command; you paste it.
  Keeps every current safety property true. Cheapest. Does not actually save you the typing.
- **(b) Run, gated** *(recommended)*. `check` executes read-only and is shown; `run` needs the plan
  screen plus `yes`; `needs_root` is printed, never executed. This is what replaces
  `storage-clean.sh`'s custom-step behaviour. Cost: config is executable content, and the README's
  "no subprocesses" claim dies.
- **(c) Hybrid.** Reads run, writes are printed. Honest middle, but you will still paste
  `journalctl --vacuum-time=14d` by hand, so it mostly fails request (3).

**Recommendation: (b).** You asked for a tool that saves you time, and (a)/(c) leave the most
valuable half — journal and package cache — as copy-paste. The gate that matters is not "does
duckling spawn a process", it is "can it destroy anything without showing you exactly what and
requiring `yes`". (b) keeps that gate and drops the weaker promise.

**D2 — who wins between your config and the builtin `never` list?** Recommended: builtin wins
unless a root says `override_protection: true`, and `/` and `~` are refused regardless. This is
what prevents "scan home, everything cleanable" from putting `~/.ssh` one keystroke from deletion.

**D3 — menu scope.** Recommended: menu is navigation only (Scan / Commands / Config / Quit);
no nested per-root menus, no settings editor. The config file stays the single source of truth.

## Not in this plan

History and growth graphs (P6), trash/quarantine and the audit log (P5 hardening), and any
privileged target (`/var`, pacman with sudo, flatpak). Each stays its own decision.
