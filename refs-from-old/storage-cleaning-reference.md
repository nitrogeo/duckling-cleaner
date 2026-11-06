# Storage-cleaning reference — what was actually done (source of bounds for duckling)

Source project: `~/Documents/(01)-dev-git/@projects/storage-management-megafix`
Machine: Arch Linux, root FS `/dev/nvme0n1p5` ext4, 128G, home on same fs. Free space cycled between ~100% full and a few GB free; the floor is ~120G of baseline installs plus 1–3G of daily churn. There is no single runaway directory — the disk stays one normal day away from 100%.

Purpose of this file: exact paths, sizes, commands, and safety rules that were actually executed, so `duckling` can automate them without an AI in the loop. Nothing here is "cleared 4GB of cache" — every row is a real path with real bytes and a real reason it was safe.

This doc is intentionally narrow: the **logistics** of cleaning (paths, sizes, commands, categories, rules). Duckling's own design lives in this repo (`internal/`, `README.md`, `.dev/`).

---

## 1. Exact deletions that ran (from real logs)

### App caches — user space, regenerate, cleaned while app NOT running

| Path | Size | Class | Why safe | Log |
|---|---:|---|---|---|
| `/home/nitro/.cache/yay` | 1,278,488,576 B (~1.2G) | REBUILDABLE | yay AUR package downloads + build scratch; packages themselves are kept | `clean-2026-10-26-170853.log` |
| `/home/nitro/.cache/yay` | 627,933,184 B (~628M) | REBUILDABLE | same as above | `clean-2026-11-02-160414.log` |
| `/home/nitro/.cache/thumbnails` | 88,334,336 B (~77M) | SAFE | thumbnail cache, regenerates | `clean-2026-10-26-234350.log` |
| `/home/nitro/.cache/thumbnails` | 60,493,824 B (~60M) | SAFE | same | `clean-2026-11-04-100853.log` |
| `/home/nitro/.cache/sublime-text` | 69,931,008 B (~67M) | SAFE | regenerates | `clean-2026-10-26-234350.log` |
| `/home/nitro/.config/Code/CachedExtensionVSIXs` | 672,673,792 B (~642M) | REBUILDABLE | cached VSIX installers only; installed extensions stay | `clean-2026-10-26-170853.log` |
| `/home/nitro/.config/discord/Cache` | 79,532,032 B (~76M) | SAFE | Discord HTTP/app cache | `clean-2026-10-26-170853.log` |
| `/home/nitro/.config/discord/Cache` | 106,102,784 B (~106M) | SAFE | same | `clean-2026-11-04-100853.log` |
| `/home/nitro/.config/Slack/Cache` | 61,317,120 B (~61M) | SAFE | Slack cache | `clean-2026-11-01-165032.log` |
| `/home/nitro/.config/Slack/Service Worker/CacheStorage` | 199,417,856 B (~199M) | SAFE | Slack service-worker cache | `clean-2026-11-01-165032.log` |
| `/home/nitro/.local/share/zed/extensions/work` | 224,497,664 B (~214M) | REBUILDABLE | Zed extension build cache | `clean-2026-10-26-200931.log` |
| `/home/nitro/.local/share/zed/extensions/work` | 169,172,992 B (~161M) | REBUILDABLE | same | `clean-2026-11-01-165032.log` |
| `/home/nitro/.local/share/zed/extensions/work` | 224,284,672 B (~224M) | REBUILDABLE | same | `clean-2026-11-04-100853.log` |

### Dev toolchains — rebuildable/re-downloadable

| Path | Size | Class | Why safe | Log |
|---|---:|---|---|---|
| `/home/nitro/.cargo/registry/cache` | 81,240,064 B (~77M) | REBUILDABLE | Cargo registry cache, re-downloadable | `clean-2026-10-26-200931.log` |
| `/home/nitro/.cargo/registry/src` | 121,286,656 B (~116M) | REBUILDABLE | Cargo registry sources, re-downloadable | `clean-2026-10-26-200931.log` |
| `/home/nitro/go/pkg/mod` | 247,222,272 B (~247M) | REBUILDABLE | Go module cache | `clean-2026-11-04-100853.log` |

Old first pass (`cleanup-log.txt`, 2026-10-20, estimates from that log):
- Go module cache `~/go/pkg/mod`: ~1,030M then completed +653M (~1.68G total)
- Zed Copilot cache: ~523M
- Zed npx agent cache `github-copilot-cli`: ~363M
- Zed old opencode agent registry versions `v_1.17.13`/`v_1.18.7`/`v_1.18.8`/`v_1.18.9` (~160–172M each; newest `v_1.18.10` kept)
- Codex old standalone 0.142.2: ~280M (newer 0.160.1 kept)

### Steam — never games

| Path | Size | Why safe | Log |
|---|---:|---|---|
| `/home/nitro/.local/share/Steam/steam-runtime.old` | ~225M | obsolete runtime only | `cleanup-log.txt` |
| `/home/nitro/.local/share/Steam/config/htmlcache` | ~233M | Steam HTML cache | `cleanup-log.txt` |
| `/home/nitro/.local/share/Steam/appcache` | ~52M | Steam app cache | `cleanup-log.txt` |

### Trash — explicit only

| Path | Size | Why safe | Log |
|---|---:|---|---|
| `/home/nitro/.local/share/Trash` | 688,119,808 B (~656M, 22 items) | user already trashed these; emptied on request | `clean-2026-10-26-235939.log` |

### One-off installs / pending updates — app not running

| Path | Size | Why safe | Log |
|---|---:|---|---|
| `/home/nitro/.cache/anytype-updater/pending` | 285,757,440 B (~286M) | pending Anytype 0.57.4 AppImage update, re-downloadable | `clean-2026-10-26-235943.log` |

### AI-tool backups (copies, not live state) — removed 2026-11-02

| Path | Size | Why safe | Source |
|---|---:|---|---|
| `~/dev/@backups/opencode-backups/opencode-backup-20261102-183705/config/node_modules` | 453M | npm-install output copied into a backup; live tree untouched | `docs/sessions/2026-11-02-opencode-backup-audit/status.md` |
| `~/dev/@backups/opencode-backups/opencode-stopped-backup-20261102-184416/config/node_modules` | 453M | same | same |
| `~/dev/@backups/opencode-backups/opencode-recovery-20261020/config/node_modules` | 58M | same | same |

Total: 964M of a 1.4G tree (71%). The live `~/.config/opencode/node_modules` (453M, in-use) was deliberately NOT touched.

### First pass 2026-10-20 (estimates, from `cleanup-log.txt`)
- VS Code CachedExtensionVSIXs ~1,007M
- yay cache ~453M
- Slack caches+logs ~423M (Cache 88M, Code Cache 18M, GPUCache 3M, Service Worker/CacheStorage 297M, logs 16M, more)
- Discord caches+logs ~237M
- Steam runtime+htmlcache+appcache ~510M
- Firefox per-site `storage/*/cache` dirs ~350M (cookies/logins/history untouched)
- Helium/Chrome shader+GPU caches ~40M
- `~/packettracer` untracked build output ~1,870M (repo kept, `.deb` sha256-identical to a school-docs copy)
- First-pass total ~5.4G reclaimed

Second pass (user-approved, same day): Zed Copilot ~523M + Zed npx ~363M + Go modcache ~1,680M = ~2.6G.

---

## 2. Commands actually used, and how they differ

**`storage-clean.sh`** (the project cleaner, dry-run by default; `--apply` to mutate)
- `./storage-clean.sh --category caches` — preview only
- `./storage-clean.sh --category caches --apply` — preview then ask
- `./storage-clean.sh --category caches --apply --yes` — no prompt
- `./storage-clean.sh --all-safe --apply` — caches + dev + steam + trash
- `./storage-clean.sh --category system --system --apply` — needs sudo
- `./storage-clean.sh --category review` — lists, deletes nothing
- `./storage-clean.sh --category custom --apply` — runs audited lines from `config/custom-steps.conf`

Logistics it enforces: dry-run by default, `--min-size 50M` default, reads `config/protected-paths.txt`, skips caches while the app is running (`pgrep -f`), logs every removal (size + path + description) **before** deleting, `df` before/after.

**Package-manager caches — `yay`**
- Old script `~/scripts/clean-arch.sh` ran `yay -Sc --noconfirm` (keeps DB + latest package versions, drops old ones) **and** `sudo rm -rf /home/nitro/.cache/yay/*` (wipes everything including the DB — not the same thing).
- The new cleaner removes `~/.cache/yay` contents directly (`remove_contents`), no `yay` invocation.
- `yay -Scc` was discussed but **never enabled** — it removes all cached packages and the DB, more destructive than `-Sc`. Duckling should treat `-Sc` (old versions only) and `-Scc` (everything) as different operations, not aliases.

**Pacman cache**
- Old script used `sudo rm -rf /var/cache/pacman/pkg/*` (nuclear). New cleaner uses `sudo paccache -r` (keeps latest versions), falling back to `sudo pacman -Sc --noconfirm` only if paccache is missing.

**Systemd journal**
- New cleaner: `sudo journalctl --vacuum-size=200M`. Old script: `sudo journalctl --vacuum-time=2weeks`. Different units (size vs time), both need sudo.

**Flatpak runtimes**
- `flatpak uninstall --unused --noninteractive` (new cleaner) / `flatpak uninstall --unused` (old script). Found nothing unused on this machine.

**Trash**
- New cleaner: `--category trash` empties `~/.local/share/Trash` via `rm -rf` on contents (explicit only).
- `config/custom-steps.conf` has a commented-out `trash-empty 30` (trash-cli, items older than 30 days) — not enabled, waiting for audit.

**Go module cache**
- `go clean -modcache` when `go` is available; fallback `chmod -R u+w` then `rm -rf` (read-only module files broke a plain `rm`).

**One-off removals outside the cleaner**
- `rm -rf` on `~/.cache/anytype-updater/pending` (logged as a one-off removal).
- `rm -rf` on `~/.cache/thumbnails`, `~/.cache/sublime-text`, etc. are done through `remove_contents` in the cleaner.

---

## 3. Directory-type categories (bounds for what duckling may automate)

### AUTO — machine-made, regenerates; duckling may delete after preview + approval

| Type | Example paths |
|---|---|
| Package/build cache | `~/.cache/yay/*`, yay `src/` extracted trees |
| App installer cache | `~/.config/Code/CachedExtensionVSIXs` |
| Thumbnail / app cache | `~/.cache/thumbnails`, `~/.cache/sublime-text` |
| App HTTP/cache subdirs | Slack/Discord/Obsidian `Cache`, `Code Cache`, `GPUCache`, `Service Worker/CacheStorage` |
| Browser cache subdirs only | Helium/Chrome/Chromium `Cache`/`Code Cache`/`GPUCache`/`ShaderCache`/`GrShaderCache`; Firefox `storage/*/cache`; Zen `storage/default/*/cache` + `~/.cache/zen` (browser fully quit first) |
| Dev toolchains | `~/.cargo/registry/{cache,src}`, `~/go/pkg/mod`, old Zed opencode agents, old Codex releases (keep newest), Zed Copilot/npx |
| Steam non-game | `steam-runtime.old`, `config/htmlcache`, `appcache` |
| Trash | `~/.local/share/Trash` (explicit category) |
| Rebuildable backups | copied `node_modules` trees inside old backups (not the live tree) |

### REVIEW — list with size+age, never auto-delete; user decides

| Type | Example paths |
|---|---|
| User downloads | `~/Downloads` (old installers/exports, `*_Export-*.zip` 739M) |
| Screenshots | `~/Pictures/Screenshots/hypr-screenshots` 4.8G |
| Documents | `~/Documents` incl. `(@) offline wifi`, `(02) creative insp` ~4.8G |
| Clipboard DB | `~/.cache/cliphist/db` 132M — clipboard **content**, not cache |
| Live AI state | `~/.config/opencode/node_modules` 453M — breaks the running session until `npm ci` |
| Rust toolchains | `~/.rustup/toolchains/1.95-...` 614M |
| Browser profile backups | `~/.mozilla/.../chrome-20260312-160611` 420M ("stupid ultima") |
| Steam games | `~/.local/share/Steam/steamapps/common` 4.2G |
| Bottles/Wine | `~/.var/app/com.usebottles.bottles` 3.1G |
| Thunderbird mail | `INBOX` 716M — compact in Thunderbird, never delete |

### NEVER / PROTECTED — duckling must refuse (from `config/protected-paths.txt`)

`~/Documents`, `~/Pictures`, `~/Videos`, `~/Music`, `~/Desktop`, `~/Downloads` (review only), `~/Applications` (real AppImages), `~/dotfiles`, `~/scripts`, `~/appsgit`, `~/.ssh`, `~/.gnupg`, `~/.password-store`, browser profile roots (`~/.config/net.imput.helium`, `~/.config/google-chrome`, `~/.zen`, `~/.mozilla`), `~/.thunderbird`, Steam games, Bottles.

Plus standing rules from the project: never delete user data without explicit approval; never AppImages; never browser profile data (cookies/logins/history/IndexedDB/extensions); never git-tracked files; log before deleting; prefer `gio trash` for anything the user might want back; never kill apps; verify duplicates by hash before removing a "duplicate"; `df` before and after every pass.

---

## 4. What was deliberately NOT done (still pending / needs human decision)

- Close Zen fully (~2.1G: `~/.zen/.../storage/default/*/cache` 1.9G + `~/.cache/zen` ~167M) — needs app quit + approval.
- `sudo journalctl --vacuum-size=200M` + `sudo paccache -r` (~320M) — needs password.
- `~/Downloads` old exports/installers — user must identify keepers.
- `~/.mozilla` "stupid ultima" backup 420M — ask user.
- Rust 1.95 toolchain 614M — only if nothing pins it.
- `~/.cache/cliphist/db` 132M — clipboard content, needs a real decision.
- `~/.config/opencode/node_modules` 453M (live) — may break running OpenCode.
- `~/dev/@backups/opencode-backups/...-20261023/opencode.db` 57M + two 48M `opencode.log` — Tier 2, left in place.
- Browser profile consolidation (Helium 3.0G + Chrome 2.3G multiple profiles) — via browser UI only, never blind-delete.
- Weekly scan-only timer — planned, not built.

---

## 5. Bounds / actionables for duckling (no AI in the loop)

1. **Preview first.** Every run shows exact paths + sizes + class + why-safe + risk, then asks. `--apply`/`--yes` only after explicit approval. `--all-safe` still previews.
2. **One batch at a time.** Do not mix caches with user data, browser profiles, or package removals.
3. **Enforce the protected list.** `config/protected-paths.txt` wins; cache subdirectories inside protected roots are allowlisted separately. Refuse, do not work around.
4. **Skip running apps.** `pgrep -f` guard; ask the user to quit, never `pkill`. Zen needs a full quit (not just window close).
5. **Log before deleting.** Every removal: size + path + description, written to `logs/clean-<timestamp>.log` before the delete.
6. **Use the right command per job.** `paccache -r` for pacman (never `rm -rf /var/cache/pacman/pkg/*`); `yay -Sc` keeps old versions, `-Scc` wipes everything — treat as distinct; `journalctl --vacuum-size=200M` for journal (needs sudo); `trash-empty 30` only after audit; `go clean -modcache` with chmod+rm fallback.
7. **Categories:** `caches`, `dev`, `steam`, `system` (needs `--system`/sudo), `trash` (explicit), `review` (deletes nothing), `custom` (audited config lines only).
8. **Verify.** `df` before and after; delta must match the batch estimate. If not, stop and explain — do not delete more to "make it work".
9. **No sudo password in chat.** State what needs sudo; let the user authenticate in their own terminal.
10. **Record the session.** One folder per round (`docs/sessions/YYYY-MM-DD-<slug>/status.md`): disk before/after, candidate table, approvals, deleted paths+sizes, validation, what was not checked, next candidates. Then a worklog entry.

Known gap to close before full automation: duckling currently has no snapshot/delta phase (the `storage-scan.sh --snapshot` + `storage-delta.sh` plan was draft-only), so its target list is still the hardcoded set above rather than "what actually grew since last time." That is the next thing worth automating.

---

## 6. Safety incidents recorded here (why the bounds matter)

- **2026-10-25 truncated ELF:** a full disk (100%, 464M free) silently truncated a 229MB Electron binary during `makepkg`; the package installed cleanly and segfaulted on launch. `pacman -Qkk` passed because `.MTREE` was generated from the same truncated tree. Rule: never build/extract with less than ~2.5× payload free; check `df -h /` **before**, not after.
- **2026-10-26 emergency:** disk hit 32M free / 100%. Cleaned `~/.cache/yay` (~1.2G) + VS Code VSIX (~642M) + Discord Cache (~76M) → ~1.9G reclaimed, out of emergency.
- Repeated refills: 464M → 7.4G → 609M → 1.6G → 32M → 2.0G → 1.3G across 10.20–10.31. Reclaiming churn keeps you alive but never stops the 99%; only shrinking the floor does.

— Model: DeepSeek V4.1 Flash Free (opencode, provider: opencode)
