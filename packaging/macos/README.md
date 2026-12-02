# macOS tester build status

The unsigned macOS tester build is **not finished**. No DMG has been produced or tested on a Mac. Do not publish the current `build_dmg.py` output: its image-creation path still needs to be corrected and validated.

## What exists

- `launcher.go` is a small app-bundle launcher for the Go TUI. It opens Terminal via AppleScript, so macOS may request permission for Duckling to control Terminal.
- `build_dmg.py` builds universal arm64/amd64 app binaries, creates an `.app` bundle and Finder artwork from the repository's `art-valley.jpg`, then attempts to package it.
- `requirements.txt` lists the Python dependencies for the Finder artwork and `.DS_Store` work.
- The candidate `.DS_Store` background alias and Finder layout have not been tested on macOS.
- The app would be unsigned and not notarized. Its bundled README should explain Gatekeeper's first-launch warning.
- `art-valley.jpg` is user-provided artwork; keep it unchanged.

## Packaging blocker and next steps

The current script makes a hybrid ISO with `mkisofs` and passes it to `libdmg-hfsplus` as though it were a raw HFS+ volume. That is not a reliable way to produce a standard UDIF DMG. The converter's `build` operation expects a raw HFS+ filesystem image.

The next attempt should format a temporary image with `newfs_hfs`, copy the staged files and create the `/Applications` symlink with `hfsplus`, then use `dmg build` to produce the UDIF image. These Linux utilities are experimental; inspect the resulting image and arrange a real Mac mount/launch test before sharing it.

Temporary tools from the paused session (they may no longer exist):

- `mkisofs`: `/tmp/duckling-cdrtools/usr/bin/mkisofs`
- `dmg` and `hfsplus`: `/tmp/duckling-libdmg-build/dmg/dmg` and `/tmp/duckling-libdmg-build/hfs/hfsplus`
- `newfs_hfs`: `/tmp/duckling-hfsprogs-source/diskdev_cmds-540.1.linux3/newfs_hfs.tproj/newfs_hfs`
- Python environment: `/tmp/duckling-dmg-venv`

The HFS+ formatter was built from Debian's `hfsprogs` source with its Linux compatibility patch. `libdmg-hfsplus` built with compiler warnings and describes itself as experimental.

## Windows default scanning

The first-run Windows scan root now uses Go's user cache directory (`%LOCALAPPDATA%`) and is read-only as a whole; unlike Linux's dedicated `~/.cache`, it also contains application data. Known Chrome, Edge, Chromium, and Firefox cache directories inside it are classified as safe, while Windows `Temp` is review-only and unrecognized app data remains unknown. Linux defaults are unchanged.

The Go test suite passed, and the Windows amd64 CLI cross-build succeeded after this change.
