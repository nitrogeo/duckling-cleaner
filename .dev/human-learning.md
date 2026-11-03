# human learning — filesystems and a terminal UI, from Duckling

> **Status:** living notes, started 11.03.2026. Written for the owner, not for users.
> If a note disagrees with the code, the code is right — fix the note.
>
> These notes are about **filesystem accounting and a Go terminal app**, not browser
> mechanics. The shape is the same as the web notes: what we hit → simple model →
> what actually happens → the fix → how to prove it.

How to read this: each section starts with something the repo actually does, gives
the one-sentence version, then the real rule and a command that proves it. The point
is to recognize the same shape next time, not to memorize the section.

---

## 1. Allocated vs logical bytes — why a 1-byte file costs 4 KB

**What we hit.** The scanner prints two numbers per row and refuses to collapse them:
`Entry.Allocated` (`st_blocks × 512`) and `Entry.Logical` (`st_size`). The Bash script
mixed them; Duckling does not.

**ELI5.** A parking garage rents whole spaces. A bicycle still takes one space even
though it is much smaller than a car. The filesystem rents whole blocks.

**What actually happens.** A file has a length (how many bytes you wrote) and an
allocation (how many blocks the filesystem reserved). On ext4 and most Linux
filesystems the unit is 4 KiB, so a 1-byte file occupies 4096 bytes of disk. Sparse
files invert it: length can be enormous while only the touched blocks are allocated.

| You ask | You get | Why |
| --- | --- | --- |
| `ls -l` | logical length | it reports the file's byte count |
| `du -B1` | allocated bytes | it sums blocks actually used |
| `du --apparent-size -B1` | logical bytes | it sums lengths instead |

**The fix.** Keep both fields, label both, and sort on allocated because cleanup is
about disk, not length. Never print one number and call it "size".

**How to prove it.**

```sh
printf 'x' > /tmp/one-byte
stat -c 'size=%s blocks=%b' /tmp/one-byte     # size=1 blocks=8 → 8 × 512 = 4096
du -B1 /tmp/one-byte                           # 4096
du --apparent-size -B1 /tmp/one-byte           # 1
truncate -s 100M /tmp/sparse
du -B1 /tmp/sparse                             # 0
du --apparent-size -B1 /tmp/sparse             # 104857600
```

**If you remember one thing.** "How big is this file" has two correct answers, and
deleting frees the allocated one.

**Terms to look up.** block, sparse file, `st_blocks`, apparent size, extent.

---

## 2. Hardlinks — one object, many names

**What we hit.** `scan` deduplicates by `(device, inode)` and reports how many
duplicate inodes it skipped. The Bash scanner ran one `du` per target, so the same
bytes could be counted three times.

**ELI5.** Three doors into one room. Walking through each door and measuring the room
three times does not make the room three times bigger.

**What actually happens.** A directory entry maps a name to an inode. A hardlink is a
second name for the same inode: same bytes, same metadata, no "original". Deleting one
name removes only that link; the data survives until the count reaches zero. `du`
deduplicates within one invocation, but separate invocations start with a fresh memory
of what they have seen.

**The fix.** Key on `(st_dev, st_ino)` for the whole scan, count each inode once, and
report the skipped count rather than silently dropping it.

**How to prove it.**

```sh
printf 'hello' > /tmp/a
ln /tmp/a /tmp/b
ls -li /tmp/a /tmp/b                  # same inode number, link count 2
du -B1 /tmp/a /tmp/b                  # counted once
du -B1 /tmp/a; du -B1 /tmp/b          # same bytes twice, across two calls
stat -c '%d %i %h' /tmp/a             # device, inode, hardlink count
```

**If you remember one thing.** A path is a name; the inode is the thing. Accounting
must use the thing.

**Terms to look up.** inode, link count, `st_nlink`, `(st_dev, st_ino)`, rename vs
unlink.

---

## 3. Symlinks — a path that points somewhere else

**What we hit.** The scanner records a symlink as `symlink` and never walks it, and
`clean` refuses to remove a path that is a symlink. The Bash scripts used `find`
without `-L`, which is also the safe default.

**ELI5.** A signed forwarding address. Reading the note does not give you the house,
and moving the note does not move the house.

**What actually happens.** A symlink is its own inode whose content is a path string.
`stat` follows it; `lstat` does not. `os.RemoveAll` removes the link (and then refuses
to recurse, which is why the guard checks `Lstat` first). Following links during a scan
invites loops and lets a scan of one directory silently measure another filesystem.

**The fix.** `Lstat` before deleting and refuse symlinks; in the walk, skip symlink
entries but still report them with status `symlink`.

**How to prove it.**

```sh
ln -s /etc /tmp/etc-link
stat -c '%F' /tmp/etc-link          # symbolic link
stat -Lc '%F' /tmp/etc-link         # directory (followed)
rm /tmp/etc-link                     # removes the note, not /etc
```

**If you remember one thing.** Follow a symlink only when you have decided that the
target is the thing you meant; a cleanup tool should not decide that for you.

**Terms to look up.** `lstat`, `readlink`, symlink loop, `find -L`, race with `rename`.

---

## 4. Bubble Tea — the app is three pure-ish functions

**What we hit.** The TUI scans asynchronously, redraws on resize, and requires a real
terminal: piping input into it does not work.

**ELI5.** A vending machine. You press a button (message), it updates its internal
state, and it repaints the front panel. It never asks you to hold the door open.

**What actually happens.** Bubble Tea runs a loop:

- `Init()` returns a `tea.Cmd`, which is just a function that runs in a goroutine and
  returns a message. Duckling's command calls `scan.WalkRoots`.
- `Update(msg)` receives that message (or a keypress, or `WindowSizeMsg`) and returns a
  new model plus an optional command. It does not block.
- `View()` turns the current model into a string. It performs no I/O.

That is why the scan can take seconds without freezing the interface, and why `q`
still works while scanning: `q` cancels the context that the scan already holds. It is
also why `script(1)` was a bad test harness — Bubble Tea wants a terminal for key
input, and tmux provides one.

**The fix.** Keep scanning out of `Update`: everything slow is a `Cmd`. Keep
filesystem and policy rules out of `View`: it only formats.

**How to prove it.**

```sh
go test ./internal/tui -run TestPlanNeedsYesBeforeApplying -v
go test ./internal/tui -run TestQuitKeyCancels -v
```

The first test drives real key messages through `Update`; the second proves `q`
returns a quit command and cancels the context.

**If you remember one thing.** Message in, new state out, no I/O in the view.

**Terms to look up.** Elm architecture, MVU, `tea.Cmd`, context cancellation, raw
terminal mode.

---

## 5. A class is an explanation, not a permission

**What we hit.** `policy` labels paths `safe`, `rebuildable`, `review`, `never`,
`unknown`. The cleaner still re-checks the class at apply time, refuses symlinks,
demands the path sit strictly inside a configured root, and asks for the word `yes`.

**ELI5.** A "recyclable" sticker on a bin tells you what kind of waste it is. It does
not authorize you to empty someone else's bin.

**What actually happens.** A label computed at time T can be wrong at time T+1: the
config changed, a path was replaced, a directory was swapped for a symlink. So the
plan is not the authority; the recheck immediately before `RemoveAll` is. This narrows
the window but cannot close it — another process can still win the race.

**The fix.**

```text
plan (class + containment) → user confirms by typing yes → recheck everything → remove
```

No `--yes` flag, no noninteractive mode, one path failure does not stop the rest.

**How to prove it.** `internal/clean/clean_test.go` builds a plan by hand with a
`never` path and asserts it is not removed; it does the same for a symlink and for a
path outside the roots. The end-to-end tmux run removed two caches and left an
unrelated `docs/` directory alone.

**If you remember one thing.** Check the thing again at the moment you act on it; the
label you read earlier is only a hint.

**Terms to look up.** TOCTOU, capability vs label, idempotence, defense in depth.

---

## 6. Config file vs flag — why `duckling` alone now works

**What we hit.** With no arguments Duckling reads
`~/.config/duckling/config.json`; `--root` still overrides it for one run.

**ELI5.** A saved preset on a washing machine. You can still turn the dial by hand,
but you do not have to every time.

**What actually happens.** Flags are per-invocation; a config is the state you do not
want to retype. The parser expands a leading `~`, makes relative paths relative to
home, drops a root that sits inside another root, and fills defaults. First run
creates the file instead of failing, and says so.

**The fix.** Keep the format boring (JSON, stdlib), validate loudly on bad JSON, and
never let config replace an explicit flag.

**How to prove it.**

```sh
duckling config                         # path + effective values
duckling tui --min-size 0               # flag overrides the configured value
```

**If you remember one thing.** Config is for defaults; flags are for the run you are
doing right now.

**Terms to look up.** XDG base directory spec, `os.UserConfigDir`, precedence order.

---

## Map: what we built → what it teaches

| Artifact | Concept |
| --- | --- |
| `internal/scan/stat_linux.go` | allocated vs logical (1) |
| `internal/scan/scan.go` hardlink map | inode identity (2) |
| `internal/scan/scan.go` symlink branch | `lstat` vs follow (3) |
| `internal/tui/tui.go` `Init`/`Update`/`View` | MVU loop (4) |
| `internal/clean/clean.go` `recheck` | revalidation before acting (5) |
| `internal/config/config.go` | defaults vs per-run flags (6) |
| `.dev/docs/cleanup-layer.md` | the deletion design, in full |

— Model: DeepSeek V4.1 Flash Free (opencode, provider: opencode)
