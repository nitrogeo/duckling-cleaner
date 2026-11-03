# Evidence — Bash storage script inventory

- **Collected:** 11.02.2026 10:50–10:54pm CST
- **By:** `helper` subagent (`.opencode/agents/helper.md`, model
  `openrouter/thinkingmachines/inkling:free`), reviewed by DeepSeek V4.1 Flash Free (opencode).
- **Scope:** `storage-scan.sh`, `storage-clean.sh`, `storage-tui.sh`, `storage-report.sh`,
  `clean-arch.sh` — read only. Nothing was executed.
- **Used for:** [`../milestone-1-scanner-plan.md`](../milestone-1-scanner-plan.md)

Two claims in the raw report are wrong and are corrected in the plan rather than patched in
place, so the evidence stays as produced:

1. `du -s -B1` reports **allocated** bytes, not apparent/logical. `--apparent-size` is required
   for logical. Verified on a fixture: a 1-byte file is 4096 allocated, a 100 MB sparse file is
   0 allocated / 104857600 logical.
2. `do_trash` uses class **REVIEW**, not SAFE (`storage-clean.sh:400`).

The subagent wrote its findings to `investigation-report.md` in the repo root instead of
returning them; that file was moved here.

---

## A. storage-scan.sh (503 lines)

### 1. Sections / paths/globs
- FILESYSTEM: `df -h /` (245), `findmnt` (250)
- LOCAL MOUNTS: `findmnt -t ext4,btrfs,xfs,f2fs,vfat,ntfs` (250)
- ROOT TOP-LEVEL: `scan_dirs "/" 1` (264) with `DU_CMD=(sudo du)` (263); non-sudo `du -x -d1` (269) otherwise
- HOME TOP-LEVEL: `scan_dirs "$HOME" 1` (280)
- USER DATA DIRECTORIES: `scan_each` over Desktop/Downloads/Documents/Music/Pictures/Videos/Applications/appsgit/packettracer/Projects/scripts/dotfiles (282-285)
- `.local` depth 2 (287), `.config` depth 2 (288), `.cache` depth 2 (289), `.var` depth 2 (290)
- BROWSER ROOTS (296-302): `.zen`, `.config/zen`, `.cache/zen`, `.config/net.imput.helium`, `.cache/net.imput.helium`, `.mozilla`, `.cache/mozilla`, `.config/google-chrome`, `.cache/google-chrome`, `.config/chromium`, `.config/BraveSoftware`, `.config/vivaldi`, `.config/microsoft-edge`, `.floorp`, `.config/floorp`
- Deep scans (`! QUICK`, 304-309): Zen profiles (`.zen` 2), Helium (`.config/net.imput.helium` 1), Chrome (`.config/google-chrome` 1), Firefox (`.mozilla/firefox` 1)
- DEV / TOOLCHAINS (314-318): `.nvm`, `.rustup`, `.cargo`, `~/go`, `.vscode`, `.lmstudio`, `.codex`, `.local/share/zed`, `.config/Code`, `.config/opencode`, `.local/share/opencode`, `.jdks`, `.cache/yay`
- Deep dev (320-325): Steam (`.local/share/Steam` 2), Bottles (`.var/app/com.usebottles.bottles` 1), GAMES/APP RUNTIMES (`lutris`, `osu`, `bottles`)
- THUNDERBIRD (331): `.thunderbird` depth 2
- SUBDIRS (336-340): Documents, Pictures, Downloads, Videos, Music
- LARGE FILES (346-350): `find "$HOME" -xdev -type f -size +...` (193)
- SYSTEM DETAIL (`--system`, 355-376): `/var` depth 2, `/opt` depth 2, `/usr` depth 1; journalctl --disk-usage (363); `sudo du -sh /var/cache/pacman/pkg` (366); `flatpak list --columns=application,size` (369); `sudo lsof +L1` (372)
- BLOAT WATCHLIST (381-465): SAFE/REBUILDABLE/REVIEW/PROTECTED; paths listed 387-457; `find ... -prune -print` for browser caches (405-415) and site caches (413)
- SUSPICIOUS / OLD BACKUP DIRS (468-480): `find ... -maxdepth 4 -type d \( -iname '*backup*' ... \)`
- SUMMARY (485-494): `du -s -B1 -- "$HOME"` (486), `df --output=avail` (487), `df --output=pcent` (488); `RECLAIMABLE` sum (226-228, 492)

### 2. How it measures size
- `du -x -d $depth -B1` (bytes, 138); `du -s -B1` (141, 171, 219); `find ... -printf '%s\t%p\n'` (193) — file byte size (apparent), not allocated blocks consistently.
- Apparent vs allocated: `-B1` = apparent bytes; `find '%s'` = apparent file bytes; `du -s` = allocated (or apparent with `-B1`). Not uniform. INFERRED.
- `2>/dev/null` suppresses errors extensively (138, 141, 171, 193, 219, 245, 363, 366, 372, 406, etc.) — masked errors.
- Hardlinks: no `-l` flag; `du` may double-count. UNKNOWN intended.
- Sudo: `DU_CMD=(sudo du)` (263, 356); `sudo -v` (256); `sudo du -sh ...` (366); `sudo lsof +L1` (372). System sections only with `--system`.
- Timeouts: none.
- Find depth: `-maxdepth 4` (470); `-mindepth 1 -maxdepth 1` (291); unbounded `find` over `$HOME` (346).

### 3. Output artifacts
- Report: `REPORT_FILE="$REPORT_DIR/scan-$(date +%F-%H%M%S).txt"` (98); `mkdir -p -- "$REPORT_DIR"` (97).
- Format: plain text + ANSI colors; tab-separated watchlist (`WATCH_TMP`, 385, 461) and backup dirs (470-480).
- Sorting: `sort -t $'\t' -k1,1nr` (largest first) (149, 177, 194, 461, 476).
- Threshold flags: `--min-size` (35/83, default 50MB in bytes); `--top N` (36); `--system`, `--quick` (304 skips slow), `--no-report`, `--report-dir`.

### 4. Unsafe / fragile
- `2>/dev/null` masks permission errors / broken symlinks everywhere.
- Unbounded `find "$HOME" -xdev ...` (346) — no timeout; could hang.
- `-prune -print` (405, 413) prints directories; relies on exact `-name` patterns.
- `sudo -v` (256) prompts interactively; no `-n` for non-interactive. INFERRED fragile.
- `findmnt ... || true` (250) suppresses failure fine.
- No symlink-following guard for backup-dir `find` (470). UNKNOWN loops possible.

---

## B. storage-clean.sh (578 lines)

### 1. Cleanup categories and targets (mutating vs non-mutating)
- `do_caches` (223): mutating (`remove_contents`/`remove_path`)
- `do_dev` (286): mutating
- `do_steam` (341): mutating
- `do_system` (349): mutating (`journalctl`, `paccache`/`pacman`, `flatpak`)
- `do_trash` (398): mutating (`remove_contents` on `.local/share/Trash`, class SAFE)
- `do_review` (403): NON-mutating (lists only)
- `do_custom` (437): mutating (`bash -c`)
- `list` (468): non-mutating

Paths/globs:
- caches: `.cache/yay` (225), `.cache/spotify` (226), `.config/Code/CachedExtensionVSIXs` (227), `.cache/thumbnails` (228), `.cache/sublime-text` (229), Slack/Discord/Obsidian/Helium/Chrome/Chromium/Firefox/Zen via named/site scans (234-283)
- dev: Zed `v_*` registry (290-298), `.local/share/zed/extensions/work` (300), `.local/share/zed/copilot` (301), `.local/share/zed/external_agents/registry/npx` (302), Codex `standalone/releases` + `app-server-daemon/releases` (306-314), `.cargo/registry/cache` (317), `.cargo/registry/src` (318), `~/go/pkg/mod` (321-338)
- steam: `ubuntu12_32/steam-runtime.old` (343), `config/htmlcache` (344), `appcache` (345)
- trash: `.local/share/Trash` (400)
- review: Downloads, Pictures/Screenshots, `.thunderbird`, `.rustup/toolchains`, `.var/app/com.usebottles.bottles`, Steam `steamapps/common`, Documents, big files/suspicious dirs (406-430)
- custom: `config/custom-steps.conf` (439, 445)

### 2. Exact destructive commands
- `rm -rf -- "$path"` (`remove_path`, 169)
- `find ... -mindepth 1 -maxdepth 1 -exec rm -rf -- {} +` (`remove_contents`, 191)
- `sudo journalctl --vacuum-size=200M` (364)
- `sudo paccache -r` (371) or `sudo pacman -Sc --noconfirm` (377)
- `flatpak uninstall --unused --noninteractive` (384)
- `chmod -R u+w ...` then `rm -rf -- ...` for Go (333-334); `go clean -modcache` (331)
- `bash -c "$cmd"` (458)
- Dry-run: `DRY_RUN` (61). Preview pass sets `DRY_RUN=1` (527); `remove_path` skips `rm` (165-167); `remove_contents` skips `find -exec rm` (187-190); `do_system` prints notes (360-385); `do_custom` prints only (453-454). `--apply` (77) required to apply; exits after preview if `! APPLY` (536-539).

### 3. Guard mechanisms
- `load_protected` (122-135): reads `protected-paths.txt`; strips comments; resolves `~`; `realpath -m` (133).
- `path_allowed` (138-148): checks `rp` equals or is under protected path; skips with warning if blocked (160-163, 182-185). `allow=1` overrides for caches (204).
- Running-app checks: `pgrep -f -- "$1"` (199); used for slack (231), discord (241), obsidian (251), helium (259), chrome/chromium (265), firefox (272), zen-bin (278) — skips if running.
- Confirmation: `! ASSUME_YES` prompts `[y/N]` (547-549); `--yes` skips (78).
- Pre-deletion logging: `record()` writes `REMOVE\t...` to `LOG_FILE` (153); called before `rm` (168, 190). Log created at apply time (554).
- Symlink checks: none explicit. `find` default does not follow symlink dirs; `rm -rf` removes symlinks themselves. INFERRED safe for directories, but no explicit guard.
- No revalidation between `path_allowed` and `rm` (race possible, brief).

### 4. Unsafe / fragile spots
- `bash -c "$cmd"` (458): unquoted expansion of user-controlled config command. INFERRED unsafe.
- `rm -rf -- "$path"` (169): empty `$path` protected by `--`; if protected list misses `/`, could delete root. No hardcoded `/` protection visible (124). INFERRED fragile.
- `find ... -exec rm -rf -- {} +` (191): same; if `$path` empty, operates on current dir; concrete paths used in calls.
- `sudo -v` (357) prompts interactively; no `-n`.
- Deleting outside `$HOME`: yes — `journalctl` (system-wide), `paccache`/`pacman -Sc` (`/var/cache/pacman/pkg`), `flatpak uninstall --unused` (system-wide). `--system` required for these (349, 351).
- Nothing destructive in dry-run (only planning and notes); `do_custom` skips execution (453-454).
- `DRY_RUN=0` applied only after preview pass and confirmation (564); no accidental delete before `--apply` + `y`.

### 5. Functions mapping to Go `policy`/`candidate`
- `load_protected` → `policy.LoadProtectedPaths()`
- `path_allowed` → `policy.IsAllowed(candidate, allowOverride bool)`
- `is_running` → `policy.IsAppRunning(name)`
- `remove_path` → `candidate.Remove(class, desc, path, allow)`
- `remove_contents` → `candidate.ClearContents(class, desc, path, allow)`
- `clean_named_caches` → `candidate.ScanNamedCaches(root, desc)`
- `clean_site_caches` → `candidate.ScanSiteCaches(root, desc)`
- `record` → `candidate.Log(action, bytes, path, desc)`
- `do_review` → `candidate.ReviewOnly()` (non-mutating list)
- `do_system` (`journalctl`, `paccache`, `pacman`, `flatpak`) → `policy.SystemCleaner` / `candidate.RunSystemAction()`
- `do_custom` → `policy.RunCustomSteps(confPath)` (high-risk arbitrary command)
- `run_categories` loop → `policy.RunCategory(name)` dispatcher
