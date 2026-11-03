# px: Duckling — Storage Cleaner TUI: Project Context & Handoff (2026-11-02)

**Exported:** 2026-11-02 (from a Perplexity thread started 2026-11-01)
**Purpose:** Portable project context for ellis + other AI assistants (ChatGPT, Gemini, OpenCode). Designed to export cleanly as Markdown.

**Label legend** — every non-obvious item is tagged so an AI doesn't treat brainstorming as requirements:

- **[USER]** — ellis's original idea/request
- **[AI]** — AI suggestion, NOT a decision
- **[CONFIRMED]** — actually decided
- **[PROPOSED]** — leading direction, not final
- **[DEFERRED]** — intentionally postponed
- **[UNRESOLVED]** — open question
- **[UNVERIFIED]** — reported by the DeepSeek transcript, never audited

---

## 1. Project Overview

Duckling (working name) is a Linux storage **scanning + cleaning + managing TUI**, positioned between a simple cleaner script and semi-bloated cleaners like CleanMyMac, Kudu, or Diskzy. **[USER concept]**

Key constraints from ellis:

- **TUI specifically so it's usable even at super-low storage** (can't count on a GUI/browser when the disk is full). **[USER]**
- **Needs to work NOW** — replace "yo deepseek/opencode model clean storage plz" plus a current semi-broken Gemini script that cleans the same dirs. **[USER]**
- **Avoid "nitrox-level" feature creep** — balance functionality vs startup/work cost right now. **[USER]**
- Long-term: ellis wants to eventually develop this **without significant AI input**, learning things actually wanted to learn (Rust especially). **[USER]**
- Background: ellis's experience is raw HTML/CSS + Java from CS classes; not much with "real" stateful apps. **[USER]**

## 2. Identity & Naming

### Working names

| Surface | Name | Status |
| --- | --- | --- |
| App / product | Duckling | **[USER idea, leading candidate — not locked]** |
| GitHub repo | duckling-cleaner | **[AI recommendation]** |
| Executable / command | duckling | **[PROPOSED — collision check not done]** |
| Tagline | "See what grew. Review what can go." | **[AI suggestion]** |
| README title | "Duckling — storage insight and cleanup for Linux" | **[AI suggestion]** |

### Origin story

"Dawn duckling = clean" (detergent association). **[USER]** Keep this as a private origin story — don't imitate Dawn's brand or packaging publicly. **[AI]**

### Caveats

- "Duckling" already has established software uses: Facebook's natural-language parsing library (duckling) and a document-processing UI. Fine as a personal product name; not globally distinctive as a software identifier. **[AI]**
- Command/package-name collisions for `duckling` have NOT been checked (package registries, domains, trademark). **[UNRESOLVED]**

### Alternatives considered

**[AI ideation — none chosen]**

| Name | Why it was liked | Hesitation |
| --- | --- | --- |
| Duckling | Warm, memorable, already meaningful to ellis | Existing software uses |
| Ebblet | Coined feel, "ebbing usage" + small/friendly | Invented word, spelling needs explaining |
| Roomlet | "A little room" / breathing room | Could sound like a room-planning app |
| Wisp | Light, quiet, unobtrusive | Abstract, no storage connection |
| Loam | Earthy, calm, compact identity | More "accumulating" than "reclaiming" |
| Unburrow | Uncovering what's hidden | Longer; risks burrowing-animal motif |
| Driftdown | Accumulated material reducing | Weak as a terminal command |
| Skimlet | Light, selective removal | Whimsical/invented |

**Rejected after research:**

- **Silt** — almost perfect metaphor for "stuff quietly accumulates," but an existing project already uses it for disk attribution, historical growth tracking, and guided cleanup. Too close to this project's concept.
- **Preen** — great duck-adjacent maintenance word, but already used by Linux cleaning/system-monitoring projects.

**[AI taste ranking: 1. Duckling, 2. Ebblet, 3. Roomlet]**

### GitHub ownership: personal vs Nitrox **[UNRESOLVED]**

- ellis's tension: putting it under the Nitrox org would "finally add something real under the nitrox brand," but unsure whether every software thing should be Nitrox or only flagship apps. **[USER]**
- **[AI recommendation]** Personal account initially. Proposed brand policy: Nitrox = curated umbrella — "projects I intend other people to use and that I'm willing to maintain" — not flagship-only, not everything. Experiments and one-offs stay personal.
- Repo transfers between personal account and org are possible later (GitHub redirects links + git operations; caveats: Pages URLs aren't redirected, and reusing the old repo location destroys the redirect).
- Don't let org ownership become a scope promise (website, branding, cross-platform, launch campaign).

## 3. Product Vision & Design

**Vision statement [AI, PROPOSED]:** "A disk-usage explorer with explainable, explicitly reviewed cleanup — not a general-purpose file manager."

**Core workflow (from ellis's Obsidian doc — keep this):** scan → review → clean, with discovery strictly separate from deletion.

### First-release scope **[AI proposal — pending ellis confirmation]**

**Include now:**

- Free/used disk summary
- Scan a short, explicitly configured list of locations
- Candidates shown with location, size, cleanup method
- Selection + cleanup-plan preview (dry run)
- Explicit confirmation, then cleanup
- Report of successes, failures, and measured free-space change

**Defer (don't build yet):**

- Bento dashboard / Filelight-style visualization
- History database, scheduled snapshots, growth graphs (graph comes last)
- Largest-file tracking
- Arch update helper (pacman cache / update-space prediction)
- Duplicate detection
- App uninstaller
- Automatic/background cleanup
- Plugins
- Whole-disk classification
- General file-manager operations (copy/sync/etc.)

The scope problem identified: ellis's Obsidian doc's "core/now" already included dashboard, visualization, history DB, scheduled snapshots, largest-file tracking, and an Arch helper — several milestones disguised as one MVP. **[AI assessment]**

### UX direction

- ellis wants the growth graph/dashboard ("the more cool stuff") — this is what pushed the framework choice toward Bubble Tea. **[USER]**
- Diskzy as inspiration for explanatory category presentation (what each category contains, consequence of removal) without copying its feature set.
- "Affected size" and "space actually reclaimed" must be distinct concepts in the UX. Trash ≠ reclaimed space; a low-storage workflow needs a clearly explained final-removal step.
- Earlier 3-view concept **[AI, PROPOSED]**: Explore / Cleanup Candidates / Review.
- Minimal first Bubble Tea screen: one growth **table** first, chart later:

```
Storage                         [Refresh]

Free: …     Used: …

Change since previous snapshot
Location                  Change       Current
…                         …            …

[Review cleanup]   [Snapshot]   [Quit]
```

### Low-storage requirements **[AI, PROPOSED — make these acceptance criteria]**

- No mandatory on-disk scan database
- No persistent cache required to start
- No large temporary scan exports
- No mandatory thumbnails/content previews
- Bounded scan concurrency, throttled UI updates
- A read-only mode
- No requirement to index the whole filesystem before being useful

## 4. Current State & Existing Assets

**Per the DeepSeek transcript [UNVERIFIED — Perplexity never audited this code]:**

- `storage-scan.sh` — read-only reporting
- `storage-clean.sh` — dry-run + cleanup categories + guards; paths hardcoded
- `storage-tui.sh` — Gum menu over the scripts
- Protected-path handling, dry-run behavior, and logging exist
- Growth-graph menu entry is a placeholder; snapshot/delta tracking is missing
- Scan output is human-readable only (no machine-readable mode)
- Transcript's measurements suggested "high baseline plus churn"; no proven runaway directory. An aggregate shrinking number does NOT rule out one subdirectory growing while another shrinks. Treat as a hypothesis to investigate, not a diagnosis.

Also existing: a semi-broken Gemini script that cleans the same dirs every time (useful but needs more). **[USER]**

**Work completed:** the scripts + Gum menu above. **Work remaining:** everything in the roadmap (section 7).

## 5. Stack & Framework Research

### The three layers **[AI framing]**

```
Interface       menus, panes, selection, search, keyboard handling
Application     scan state, filters, cleanup plans, cancellation
Storage engine  filesystem traversal, size accounting, actual operations
```

Gum addresses only the interface layer (shell commands: choose/filter/confirm/spin/style/table/pager).

### Framework comparison

| Route | What it is | Assessment for this project |
| --- | --- | --- |
| Existing scripts + Gum | Shell workflow with pickers/confirms/tables | Fine as prototype/launcher; not a stateful app framework |
| Go + Bubble Tea (+ Bubbles, Lip Gloss) | Model/update/view terminal app framework | **Current leading choice [USER leaning + AI agree, 11.02.2026]** |
| Rust + Ratatui | Rust TUI widget/rendering library | Deferred — Rust is a wanted later learning project, not this deadline |
| Python + Textual | Higher-level Python UI framework | Fallback if rapid UI dev beats learning goals |
| Java (existing skill) | CLI in known language | Valid low-overhead option; not the direction ellis is excited about |

Reference apps researched: lazygit & lazydocker (Go + gocui), yazi (Rust + Ratatui + async I/O), superfile (Go + Bubble Tea), Textual (Python). "hyprmonitors" was ambiguous — HyprDynamicMonitors uses Bubble Tea; a similarly named hypr-monitor-tui is Bash+ANSI.

### Go vs. Rust **[USER analogy + AI assessment]**

- **[USER]**: "go seems like rust but faster dev cycle bc simpler syntax, but rust if complete control and squeezing out every last drop of efficiency but higher learning curve — kinda like making ur own hyper optimized linux kernel from scratch in a cave like tony stark vs buying a macbook and using macos/asahi"
- **[AI]**: the analogy is a bit extreme (Rust isn't kernel-from-scratch; Go isn't a locked appliance), but the underlying tradeoff is real. Go reduces bookkeeping (GC, simpler syntax, fast compile); Rust exposes more resource-management decisions.
- **Direction taken:** Go + Bubble Tea for speed to the graph/dashboard **[PROPOSED, leaning confirmed 11.02.2026]**; Rust deferred as a separate later learning project for light desktop apps. **Rust rewrite is NOT a requirement of this project.**

### Gum nuances (corrected understanding)

- Gum CAN display a graph generated by another command — the earlier "can't graph with gum" framing was too absolute. What Gum doesn't provide is an integrated, stateful dashboard around the data.
- Using Gum does NOT start a Go app; moving to Bubble Tea still means writing the Go application.
- Gum and Bubble Tea share the Charm ecosystem aesthetics (Bubbles components, Lip Gloss styling), so Gum prototype work isn't thrown away visually.
- For charts in Bubble Tea, evaluate `ntcharts` (terminal charting library in the Charm ecosystem).

### "Do all real apps use state?" **[ellis question, answered]**

Yes, interactive apps have state — but state ≠ database. Three kinds:

| Kind | Cleaner example |
| --- | --- |
| Temporary UI state | Highlighted row, open confirmation dialog |
| Temporary app state | Current scan results, progress, cleanup plan |
| Persistent state | Saved config, historical snapshots |

First release can keep scan/selection state in memory and exit. A database is only needed by the deferred history feature. Bubble Tea's model/update/view is the pattern: events update the model, the view reflects it.

## 6. Architecture

### Proposed structure **[AI, PROPOSED]**

```
Go + Bubble Tea frontend
  ├── reads snapshot / growth data
  └── invokes existing scripts (scan / preview / clean)
```

**Correction to an earlier Obsidian note:** the TUI is NOT the engine. Engine underneath, interfaces on top:

```
              cleaning / scanning core
                         │
            ┌────────────┼─────────────┐
            │            │             │
         plain CLI   Ratatui/Bubble Tea TUI   JSON output
                                      │
                               future popup / GUI
```

Future Quickshell/Waybar integration should not depend on a terminal screen being open.

### Required addition to existing scripts **[AI, PROPOSED]**

A machine-readable output mode exposing at least:

```
candidate ID
display name
measured size
cleanup category
warning / unavailable reason
```

The frontend passes explicit arguments to supported commands — it must NEVER concatenate selected paths into a shell command. Keep human-readable output too.

### Deletion safety requirements **[AI — review before exposing deletion through ANY UI]**

- Default to scanning and previewing, not deleting
- Only clean explicitly supported targets; "large" ≠ "safe to delete"
- Per-target cleanup methods, not one generic recursive delete rule
- Revalidate targets before acting; reject unexpected paths and symlink substitutions
- Do NOT follow symlinks during recursive deletion
- Do NOT run the app with elevated privileges
- Test deletion behavior against temporary fixture directories, never the real home dir
- Require fresh review when a candidate changes materially after scanning

### Data model concepts **[from DeepSeek design, endorsed by AI]**

Three distinct responsibilities:

1. **Snapshot** — what occupies space now
2. **Delta** — what changed between measurements
3. **Cleanup policy** — which of those things MAY be removed

Growth detection produces a review candidate, not deletion permission. Snapshots do NOT need to be a day apart — that was an observation-strategy suggestion, not a technical requirement (before/after a build or update works; what matters is what interval the comparison represents).

## 7. Roadmap **[AI recommendation — not decisions]**

1. Make snapshot output reliable (machine-readable)
2. Bubble Tea screen: current sizes + deltas (growth table)
3. Connect the existing preview → confirmation → cleanup workflow
4. Add ONE graph using the same stored measurements
5. Stop before the rest of the dashboard

Vertical slice to validate first: scan one chosen directory, browse by size, select an item, generate a dry-run plan.

## 8. AI-Assisted Development Notes

### Model strategy (OpenRouter free-tier)

- ellis's idea: have DeepSeek v4.1 flash free act as supervisor over higher-limited but worse free models as subagents, to stretch the good model's usage. **[USER]**
- **[AI assessment]:** supervisor/worker is viable (OpenCode supports per-agent model config; subagents use configured model or inherit parent), BUT it doesn't necessarily save quota:
    - OpenRouter free variants are capped at 20 requests/min and 50 requests/day (1000/day after a qualifying credit purchase); other zero-priced models skip those caps but may have their own provider limits.
    - Delegation can spend a SHARED daily budget faster: 1 supervisor plan + 3 worker runs + 1 supervisor review = 5 requests, not 2.
    - Whether this helps depends on which limit is actually being hit (model-specific vs shared free-variant cap). **[UNRESOLVED: exact model ID behind "DeepSeek v4.1 flash free" and which allowance it uses — check the error message and whether the ID ends in `:free`]**
- Recommended split: workers do narrow tasks (read-only formatters, fixture-based tests, compiler-error explanations, a scan-result type); strong model + ellis review cleanup policy, path validation, deletion behavior, and destructive edge-case tests.
- Don't build an agent-orchestration project in order to build the storage project.

### Constraint to give OpenCode models **[AI-suggested prompt]**

> Preserve the existing scanner and cleanup logic where practical. Do not add features or rewrite the entire project yet. Evaluate a Go/Bubble Tea interface with three views: Explore, Cleanup Candidates, Review. Keep filesystem scanning and cleanup execution independent of the UI. Prioritize cancellable scanning, persistent selection, incomplete-scan reporting, and explicit target review. No plugins, duplicate finder, automatic cleaning, or general file-manager features in this milestone.
> 

**Important [USER, from the handoff requirements]:** OpenCode should use this document as context for investigating the actual repository and developing an implementation plan — NOT as permission to immediately rewrite or implement everything. Distinguish confirmed decisions from brainstorming.

## 9. Confirmed vs Proposed vs Unresolved

**Actually confirmed (very little):**

- Project concept: storage scan/clean/manage TUI, usable at super-low storage
- Immediate goal: replace ad-hoc AI cleaning requests + the semi-broken Gemini script
- Core workflow: scan → review → clean with discovery/deletion separation
- TUI form factor

**Proposed / leading (not locked):**

- Name "Duckling", repo `duckling-cleaner`, command `duckling`
- Go + Bubble Tea frontend wrapping the existing scripts
- Machine-readable script output mode
- Roadmap in section 7
- All scope tables above

**Unresolved:**

- Final name (Duckling is leading, not confirmed)
- Nitrox org vs personal GitHub ownership
- Exact OpenRouter model ID / which limit is being hit
- Command & package-name collisions for `duckling`
- Whether the Gum launcher stays alongside the TUI
- Contents of ellis's Obsidian doc (not fully captured — see gaps)

**Deferred:**

- Rust/Ratatui version (learning project, not this deadline)
- Every item in the "Defer" list in section 3

## 10. References

- Diskzy — [https://diskzy.app/](https://diskzy.app/) (found via Oliur's newsletter) **[USER]**
- Charm Gum — [https://github.com/charmbracelet/gum](https://github.com/charmbracelet/gum)
- Bubble Tea — [https://github.com/charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea)
- Bubbles — [https://github.com/charmbracelet/bubbles](https://github.com/charmbracelet/bubbles)
- Lip Gloss — [https://github.com/charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss)
- ntcharts (terminal charts) — [https://github.com/NimbleMarkets/ntcharts](https://github.com/NimbleMarkets/ntcharts)
- gdu (disk usage analyzer — study for scan semantics: allocated vs apparent size, hard links, read-only mode, memory characteristics) — [https://github.com/dundee/gdu](https://github.com/dundee/gdu)
- lazygit — [https://github.com/jesseduffield/lazygit](https://github.com/jesseduffield/lazygit)
- lazydocker — [https://github.com/jesseduffield/lazydocker](https://github.com/jesseduffield/lazydocker)
- yazi — [https://github.com/sxyazi/yazi](https://github.com/sxyazi/yazi)
- superfile — [https://github.com/yorukot/superfile](https://github.com/yorukot/superfile)
- OpenRouter rate limit docs — [https://openrouter.ai/docs](https://openrouter.ai/docs)
- Product inspirations: CleanMyMac, Kudu, Mole, Dawn (naming origin only)

## 11. Gaps — What Could NOT Be Recovered

- **The full Obsidian doc** (updated ~2026-11-01 after ~1.5h of Diskzy/Mole research) is not in this export — it lives in ellis's Obsidian and was never uploaded to the thread. Its high points (scope categories, core workflow) are reflected above as reported.
- **The full DeepSeek transcript** was referenced but only its summary points are captured (section 4).
- **A lost user message** (typed ~2026-11-01 near midnight, lost to a Perplexity UI draft failure) — partially remembered content is reflected in the Go/Rust section.
- **No actual script code** was ever shared in the thread — OpenCode must read the real repository rather than trusting this document's description of it.

---

## 12. 2026-11-02 Addendum — DeepSeek/OpenCode Engineering Context & Latest User Feedback

This addendum supplements the earlier Perplexity export. It captures the supplied DeepSeek/OpenCode session export (session ses_e6f98c5adffeNN6X04Dqi0JcXM, 2026-10-31 00:20–01:22) and the 2026-11-02 handoff summary. It does not claim that the repository has been independently inspected in this Notion session.

### 12.1 Latest product and UX feedback

**Testing feedback reported in the Perplexity handoff summary — [USER feedback, 2026-11-02]:**

- The current script is “actually pretty close to Duckling.”
- Steam cleanup displayed a 0.0B size bug.
- Choosing “no” in a confirmation path exited instead of returning to the menu.
- A “printf failed” error appeared.
- Discord cache warning threshold needs attention.
- The cleanup experience should let the user select which parts/categories to clean.
- Categories should organize information, not themselves act as the selection model.

**Important UX interpretation — [USER direction]:**

Keep three concepts distinct:

1. **Organization:** categories explain what a target is and why it exists.
2. **Selection:** the user chooses the specific cleanup targets or parts they want included.
3. **Execution:** the app presents the resulting plan and asks for explicit confirmation.

Do not make category labels do double duty as both explanatory groupings and coarse all-or-nothing selection controls unless the user explicitly chooses that behavior.

The overview should make cleanable items discoverable and actionable, but this does not mean the overview itself should silently clean everything or bypass review.

### 12.2 Original Obsidian feature ideas — [USER ideas, not all MVP commitments]

The Perplexity handoff reports that the Obsidian feature specification was integrated into its local draft, but that draft did not sync to this Notion page. The following is the feature inventory recoverable from the handoff summary; it is not a verbatim copy of the original Obsidian document.

**Core feature ideas:**

- Dashboard plus a compact Waybar mini-popup.
- Storage-usage graph.
- User-directory and system-directory views.
- Quick clean and detailed clean modes.
- Twice-daily snapshots stored in a database.
- Identify the heaviest files/directories per snapshot.
- Git worktree awareness/management.
- Arch Linux update helper.

**Extended ideas:**

- Uninstaller, with pacman -Rs mentioned as a possible Arch removal mechanism.
- RAM cleaner.
- Firefox tab-usage information.
- Full filesystem tree visualization.

**Four-view concept:** The original Obsidian notes reportedly specified four views. The exact four names and descriptions are not present in the supplied handoff excerpt; do not invent them. Recover them from the original Obsidian source before treating the view model as specified.

**Technical notes:** The original notes reportedly contained additional technical details that were not reproduced in the handoff excerpt. OpenCode must inspect the repository and the original Obsidian document if available; this addendum is not a substitute for either.

**AI scope counter-proposal — [AI proposal, not a user decision]:** Keep the first working milestone small: reliable scanning, explainable candidates, selection, dry-run preview, explicit confirmation, cleanup, and a result report. Defer the dashboard/graph/history database and other extended features until the core workflow is reliable.

### 12.3 Current repository and script state — [DeepSeek session report; verify against disk]

The DeepSeek session described the project as storage-management-megafix, located in:

~/Documents/(01)-dev-git/@projects

Files and documentation reported:

- [README.md](http://README.md) — current state and session index.
- [WORKLOG.md](http://WORKLOG.md) — chronological work log.
- [storage-megadoc.md](http://storage-megadoc.md) — long-form project documentation.
- docs/[decisions.md](http://decisions.md) — approval/decision log.
- docs/[plan-self-service-cleaner.md](http://plan-self-service-cleaner.md) — self-service automation plan.
- config/protected-paths.txt — protected-path configuration.
- docs/sessions/ — evidence folders for individual cleanup rounds.
- Three scan reports were reported for 2026-10-20, 2026-10-25, and 2026-10-26.
- Five cleanup logs were reported.

Scripts reported:

- [storage-scan.sh](http://storage-scan.sh) — read-only scan/report script.
- [storage-clean.sh](http://storage-clean.sh) — dry-run by default; categories reported as caches, dev, steam, system, trash, and review; protected-path enforcement, running-app checks, and pre-deletion logging were reported.
- ~/scripts/[storage-tui.sh](http://storage-tui.sh) — Gum-based menu: preview → confirm → apply.

The session reported that the copies under ~/scripts and the project were byte-identical at the time. It also reported that ~/scripts is a symlink into the dotfiles repository, specifically ~/dotfiles/scripts/scripts/[storage-tui.sh](http://storage-tui.sh). Therefore, changes to the live script should be checked and committed from the dotfiles repository rather than assuming ~/scripts is an independent copy.

**Specific 2026-10-31 TUI change:** The user explicitly asked for the live file in ~/scripts to be edited. DeepSeek reported fixing its malformed grouped menu by using a single gum choose list with visual divider rows and a loop that redraws the menu when a heading is selected. It reported routing for review, quick safe clean, caches-only, dev-only, Steam-cache-only, heading rows, cancellation, and invalid input. The Growth graph row remains a placeholder that reports the feature is not built yet. bash -n and a routing test were reported clean; visual styling was not verified by the user.

### 12.4 What the prior cleanup measurements actually suggested

The DeepSeek session challenged the earlier assumption that one hidden runaway directory was necessarily responsible for the recurring low-storage problem.

Reported comparison since 2026-10-26:

- Home directory shrank by about 1.5 GB.
- Downloads reportedly fell from 2.6 GB to 1.5 GB.
- ~/.cache reportedly fell from 2.8 GB to 788 MB.
- Despite that, free disk space reportedly fell from 2.0 GB to 1.3 GB.
- The session estimated roughly 120 GB of installed/wanted baseline content on a 128 GB disk, with around 1–3 GB of ordinary daily churn.

The session's interpretation was **high baseline plus ordinary churn**, not a proven runaway leak. It identified browser-profile storage, AUR builds, app updates, AI downloads, and screenshots as possible sources of churn, but these were hypotheses pending per-directory measurements.

Reported large baseline areas included:

- Four browser profiles totaling approximately 10.2 GB.
- Steam approximately 7.9 GB.
- /opt IntelliJ approximately 4.3 GB.
- Flatpak approximately 4.7 GB.
- Screenshots approximately 4.9 GB.

These are dated measurements from the session, not current live readings. Do not use them as current disk state without rescanning.

**Key implication:** More storage may postpone the problem but does not answer which locations regrow or why. The project should make recurring growth visible and make safe cleanup self-service. However, a cleaner cannot solve a baseline-capacity problem by itself.

The session reported that **nothing was deleted during that 2026-10-31 session**.

### 12.5 Self-service automation architecture — [AI proposal under discussion]

The core objective is to stop requiring an AI or a manual investigation every time storage fills up. The tool should measure recurring growth, explain what changed, and offer reviewed cleanup actions.

The DeepSeek proposal has five pieces:

1. **Snapshots:** Extend scanning to save a timestamped, machine-readable record of measured sizes for selected top-level directories. Proposed initial scan roots included ~/.cache, ~/.config, ~/.local/share, ~/.var/app, /opt, and /var/lib. The proposal estimated a lightweight scan could take roughly 2–5 seconds, but this must be benchmarked. A snapshot is an observation, not permission to delete.
2. **Deltas:** Compare snapshots and rank directories by absolute and relative growth. This replaces guesses with evidence. Comparisons must show their time interval and handle missing/inaccessible paths explicitly; a directory that shrank elsewhere must not conceal a different directory's growth.
3. **Rules file:** Move cleanup policy out of hardcoded Bash into a readable configuration file, proposed as config/regrow-rules.tsv. Suggested policy classes:
    - AUTO — only explicitly approved, machine-generated, regenerable content.
    - REPORT — user data or potentially valuable material; report it with size/age but never delete it automatically.
    - NEVER — profiles, session stores, mail, clipboard history, and other protected state.
    
    These labels are a proposal, not yet an approved policy. A growth rule must never grant deletion permission merely because a path grew.
    
4. **One command (dfix):** Proposed workflow: snapshot → calculate delta → show eligible cleanup candidates → preview exact targets and effects → ask for one explicit confirmation → apply only approved operations → log results → take a post-clean snapshot. dfix --report should remain read-only.
5. **Scheduled reporting:** A weekly report-only timer was proposed. It should notify/show what grew without deleting anything. Unattended deletion is not the default direction.

**Important architecture distinction:** snapshot data, growth analysis, and cleanup authorization are separate concerns. Growth detection can prioritize investigation, but it cannot decide that data is safe to remove. Cleanup rules require independent safety review.

### 12.6 Five design decisions discussed — [AI recommendations, not confirmed user choices]

The DeepSeek session framed the decisions as two underlying questions: how autonomous should the tool be, and how much of the installed baseline should be in scope?

- **D1 — Measure first or build the full automation immediately?** Recommended direction: start with read-only snapshots and deltas, collect real growth data, then write cleanup rules from evidence rather than assumptions. A week of measurements was suggested as a useful observation period, not a technical prerequisite.
- **D2 — Should scheduled jobs delete unattended?** Recommended direction: no. Keep scheduled work report-only; require a person to review destructive actions.
- **D3 — Where should the command live, and what happens to the Gum TUI?** Proposed direction: one reusable engine/CLI command (suggested name dfix) with the Gum TUI as a front end, rather than burying the useful report behind a menu. Respect the dotfiles symlink arrangement.
- **D4 — How should browser caches be handled when browsers are running?** The existing running-app guard can make browser cleanup unavailable while the browser is open. A possible opt-in dfix --with-browser flow could ask the user to close the browser and wait before cleaning. This is only a proposal; do not terminate apps or interrupt work without explicit consent.
- **D5 — Is reducing the installed baseline in scope?** Churn reporting/cleanup and baseline reduction are separate tracks. Browser consolidation and reviewing large installed applications were suggested as possible high-impact choices, but those are personal decisions and should not be automated.

The DeepSeek session asked the user to decide D1 first. **No answer to D1 is included in the supplied transcript.** Do not treat any of D1–D5 as approved.

### 12.7 Scope control: avoid feature creep without discarding the vision

Two ideas were flagged as especially likely to expand the project beyond a useful first release:

- “Quick clean scans for repeated directories that should be added to quick clean.”
- “Everything cleanable from the overview.”

Keep these as user ideas, but define them carefully.

A safe interpretation of the first is **discovery-assisted rule suggestions**: repeated growth can suggest a candidate path for the user to inspect and explicitly classify. It must not silently add new paths to destructive quick-clean behavior.

A safe interpretation of the second is **visibility and navigation**: the overview can show all known cleanable candidates and let the user select which parts to review. It does not mean “select all and delete” or make every discovered large directory eligible.

A useful boundary:

- Overview = visibility.
- Categories = explanation and organization.
- Selection = explicit user choice.
- Preview = exact operation plan.
- Confirmation = authorization for that plan.
- Cleanup = execution of only the authorized plan.
- Report = what actually happened and how much space was reclaimed.

This preserves the ambition of a comprehensive overview without turning it into an unsafe universal cleaner.

### 12.8 References and competitor inspiration added in the latest handoff

The Perplexity summary reported these references as newly added:

- Mole
- WinDirStat
- WizTree
- TreeSize
- Filelight
- QDirStat
- Revo Uninstaller

Use them as references for particular interaction patterns or capabilities, not as a mandate to reproduce their feature sets. Mole and the Linux disk-usage tools are especially relevant to cleanup/discovery comparisons; Revo is relevant only to the uninstaller idea, which remains outside the proposed first milestone.

### 12.9 Immediate engineering sequence — recommendation, not approval

Before adding the graph, scheduled snapshots, uninstaller, RAM cleaner, or other expanded features:

1. Inspect the actual repository, symlinks, scripts, docs, and current working tree. Confirm which copy is authoritative.
2. Reproduce and fix the known current UX/runtime issues: Steam 0.0B, “no” exiting instead of returning to the menu, “printf failed”, and Discord-cache warning threshold.
3. Add regression tests for menu routing, cancellation, invalid choices, size formatting, and warning thresholds.
4. Define a stable machine-readable scan result format while preserving the existing human-readable output.
5. Implement read-only snapshots and delta reporting, with clear timestamps, path identity, unavailable/error states, and bounded resource use.
6. Only after real observations, propose cleanup-rule candidates for human review.
7. Keep deletion dry-run-first, narrowly scoped, revalidated at execution time, and explicitly confirmed.
8. Add a report-only scheduled run only after manual reporting is reliable.
9. Treat the Bubble Tea dashboard and graph as a later interface milestone built on stable data and operations.

Do not begin by rewriting the entire project or building every Obsidian idea. First make the existing path reliable and establish evidence about what is growing.

### 12.10 OpenCode implementation handoff — current instructions

When using this document as repository context, OpenCode should:

- Read the real project files and current Git status before proposing edits.
- Verify all paths, symlinks, script copies, dependencies, and current behavior rather than trusting historical descriptions.
- Read [README.md](http://README.md), [WORKLOG.md](http://WORKLOG.md), [storage-megadoc.md](http://storage-megadoc.md), docs/[decisions.md](http://decisions.md), docs/[plan-self-service-cleaner.md](http://plan-self-service-cleaner.md), config/protected-paths.txt, and relevant session evidence.
- Separate confirmed behavior from reported-but-unverified behavior.
- Produce an implementation plan with dependencies, files to change, tests, risks, and a staged rollout.
- Explain trade-offs in plain language without hiding important technical details.
- Ask before destructive changes, broad rewrites, policy changes, or baseline-removal decisions.
- Preserve the user's ability to understand and maintain the project; avoid introducing unnecessary frameworks or orchestration.

**Do not assume the current stack decision is final.** Go + Bubble Tea is the leading direction in the earlier document, while the current Gum scripts remain useful and should be audited before deciding how much to preserve or replace.

### 12.11 Sources, confidence, and remaining gaps

- The 2026-10-31 DeepSeek session export supplied by the user is the source for the storage measurements, script inventory, automation proposal, five decisions, and TUI implementation report.
- The 2026-11-02 Perplexity handoff summary supplied by the user is the source for the Obsidian feature inventory, latest testing feedback, and additional product references.
- The Notion page's earlier sections contain the previous Perplexity project handoff and framework research.
- No repository files or script source code were inspected during this Notion update. All code-state descriptions above remain reported historical context until OpenCode verifies them.
- The exact original Obsidian document, its complete four-view specification, and its full technical notes are still needed to make this handoff exhaustive.
- The DeepSeek transcript is compacted; omitted portions cannot be reconstructed from this export. Treat the included session summary as a partial record, not a full transcript.