// Package policy classifies filesystem paths.
//
// A class explains what a path is and why it is worth looking at. It is never
// authorization to delete anything: the scanner only reports, and any future
// cleanup layer has to re-check a path at execution time regardless of class.
package policy

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Class is a coarse label for a path.
type Class string

const (
	// ClassSafe means machine-generated and expected to be regenerated.
	ClassSafe Class = "safe"
	// ClassRebuildable means fetched or built again on demand.
	ClassRebuildable Class = "rebuildable"
	// ClassReview means potentially valuable; look before acting.
	ClassReview Class = "review"
	// ClassNever means user data or protected state. Never touched.
	ClassNever Class = "never"
	// ClassUnknown means no rule matched.
	ClassUnknown Class = "unknown"
)

// Rule maps a path (or a set of directory names under it) to a class.
//
// When Names is empty the rule matches Path and everything beneath it. When
// Names is set the rule only matches directories whose base name is in Names
// and that live under Path.
type Rule struct {
	Path   string
	Class  Class
	Reason string
	Names  []string
	// Source is "" for a built-in rule and SourceConfig for one that came
	// from the owner's config file.
	Source string
}

// Table is an ordered set of rules. The zero value is not usable; use New.
type Table struct {
	rules []Rule
}

// New copies and orders rules so the most specific match wins: longer paths
// first, name-pattern rules before plain prefix rules on the same path, then
// never before everything else.
func New(rules []Rule) *Table {
	cp := make([]Rule, 0, len(rules))
	for _, r := range rules {
		if r.Path == "" {
			continue
		}
		r.Path = filepath.Clean(r.Path)
		cp = append(cp, r)
	}
	sort.SliceStable(cp, func(i, j int) bool {
		a, b := cp[i], cp[j]
		if len(a.Path) != len(b.Path) {
			return len(a.Path) > len(b.Path)
		}
		if (len(a.Names) > 0) != (len(b.Names) > 0) {
			return len(a.Names) > 0
		}
		// A rule declared in the config wins over a built-in rule on the same
		// path, including one that says "never". WithDeclared only emits such
		// a rule when the owner asked for it.
		if (a.Source == SourceConfig) != (b.Source == SourceConfig) {
			return a.Source == SourceConfig
		}
		if (a.Class == ClassNever) != (b.Class == ClassNever) {
			return a.Class == ClassNever
		}
		return false
	})
	return &Table{rules: cp}
}

// SourceConfig marks a rule that came from the owner's config file.
const SourceConfig = "config"

// Declared is a configured root the owner marked cleanable.
type Declared struct {
	Path string
	// Override allows the declared rule to outrank a built-in "never" rule.
	Override bool
}

// WithDeclared layers the cleanable roots from the config over the built-in
// table.
//
// A root the built-in table calls "never" is left alone unless Override is
// set, and the caller gets a warning explaining why. Deeper "never" rules win
// on their own: path length decides, so a cleanable root still cannot reach a
// protected directory underneath it.
func WithDeclared(base *Table, decl []Declared) (*Table, []string) {
	if len(decl) == 0 {
		return base, nil
	}
	var rules []Rule
	if base != nil {
		rules = append(rules, base.Rules()...)
	}
	var warnings []string
	for _, d := range decl {
		if d.Path == "" || d.Path == "/" {
			continue
		}
		class, _ := base.Classify(d.Path)
		if class == ClassNever && !d.Override {
			warnings = append(warnings, d.Path+" stays protected: the built-in policy marks it never "+
				"(add override_protection in the config to overrule that)")
			continue
		}
		rules = append(rules, Rule{
			Path:   d.Path,
			Class:  ClassSafe,
			Reason: "declared cleanable in the config",
			Source: SourceConfig,
		})
	}
	return New(rules), warnings
}

// Classify returns the class and reason for path, or ClassUnknown.
func (t *Table) Classify(path string) (Class, string) {
	if t == nil {
		return ClassUnknown, ""
	}
	p := filepath.Clean(path)
	base := filepath.Base(p)
	for _, r := range t.rules {
		if len(r.Names) > 0 {
			if !under(p, r.Path) {
				continue
			}
			if contains(r.Names, base) {
				return r.Class, r.Reason
			}
			continue
		}
		if p == r.Path || under(p, r.Path) {
			return r.Class, r.Reason
		}
	}
	return ClassUnknown, ""
}

// Rules returns the ordered rules, for tests and for printing a policy summary.
func (t *Table) Rules() []Rule {
	if t == nil {
		return nil
	}
	out := make([]Rule, len(t.rules))
	copy(out, t.rules)
	return out
}

func under(p, root string) bool {
	return strings.HasPrefix(p, root+string(filepath.Separator))
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// cacheNames are the Chromium/Electron cache directory names carried over from
// storage-scan.sh and storage-clean.sh.
var cacheNames = []string{"Cache", "Code Cache", "GPUCache", "ShaderCache", "GrShaderCache"}

// Default is the policy ported from the Bash watchlist and protected-path
// config. It is deliberately a flat table: no inheritance, no deletion rights.
func Default(home string) *Table {
	localAppData := ""
	if runtime.GOOS == "windows" {
		localAppData = os.Getenv("LOCALAPPDATA")
	}
	return defaultForOS(home, runtime.GOOS, localAppData)
}

func defaultForOS(home, goos, localAppData string) *Table {
	at := func(parts ...string) string {
		return filepath.Join(append([]string{home}, parts...)...)
	}

	rules := []Rule{
		// --- caches -----------------------------------------------------
		{Path: at(".cache", "yay"), Class: ClassSafe, Reason: "yay/AUR build cache"},
		{Path: at(".cache", "spotify"), Class: ClassSafe, Reason: "Spotify cache"},
		{Path: at(".cache", "thumbnails"), Class: ClassSafe, Reason: "thumbnail cache, regenerates"},
		{Path: at(".cache", "sublime-text"), Class: ClassSafe, Reason: "Sublime Text cache"},
		{Path: at(".cache", "zen"), Class: ClassSafe, Reason: "Zen HTTP cache"},
		{Path: at(".config", "Code", "CachedExtensionVSIXs"), Class: ClassSafe, Reason: "VS Code cached VSIX installers"},

		{Path: at(".config", "Slack", "Cache"), Class: ClassSafe, Reason: "Slack cache"},
		{Path: at(".config", "Slack", "Code Cache"), Class: ClassSafe, Reason: "Slack code cache"},
		{Path: at(".config", "Slack", "GPUCache"), Class: ClassSafe, Reason: "Slack GPU cache"},
		{Path: at(".config", "Slack", "Service Worker", "CacheStorage"), Class: ClassSafe, Reason: "Slack service-worker cache"},
		{Path: at(".config", "Slack", "logs"), Class: ClassSafe, Reason: "Slack logs"},

		{Path: at(".config", "discord", "Cache"), Class: ClassSafe, Reason: "Discord cache"},
		{Path: at(".config", "discord", "Code Cache"), Class: ClassSafe, Reason: "Discord code cache"},
		{Path: at(".config", "discord", "GPUCache"), Class: ClassSafe, Reason: "Discord GPU cache"},
		{Path: at(".config", "discord", "discord_asset_cache"), Class: ClassSafe, Reason: "Discord asset cache"},
		{Path: at(".config", "discord", "logs"), Class: ClassSafe, Reason: "Discord logs"},

		{Path: at(".config", "obsidian", "Cache"), Class: ClassSafe, Reason: "Obsidian cache"},
		{Path: at(".config", "obsidian", "Code Cache"), Class: ClassSafe, Reason: "Obsidian code cache"},
		{Path: at(".config", "obsidian", "GPUCache"), Class: ClassSafe, Reason: "Obsidian GPU cache"},

		{Path: at(".local", "share", "Steam", "appcache"), Class: ClassSafe, Reason: "Steam app/HTML cache"},
		{Path: at(".local", "share", "Steam", "config", "htmlcache"), Class: ClassSafe, Reason: "Steam HTML cache"},
		{Path: at(".local", "share", "Steam", "ubuntu12_32", "steam-runtime.old"), Class: ClassSafe, Reason: "obsolete Steam runtime"},

		{Path: "/var/cache/pacman/pkg", Class: ClassSafe, Reason: "system package cache (trimming needs root)"},
		{Path: "/var/cache/yay", Class: ClassSafe, Reason: "system AUR build cache (needs root)"},

		// Browser caches live inside protected profile roots. The name-pattern
		// rule is what lets a cache be labelled without labelling the profile.
		{Path: at(".config", "google-chrome"), Names: cacheNames, Class: ClassSafe, Reason: "Chrome cache subdirectory"},
		{Path: at(".config", "chromium"), Names: cacheNames, Class: ClassSafe, Reason: "Chromium cache subdirectory"},
		{Path: at(".config", "net.imput.helium"), Names: cacheNames, Class: ClassSafe, Reason: "Helium cache subdirectory"},
		{Path: at(".mozilla"), Names: []string{"cache"}, Class: ClassSafe, Reason: "Firefox site cache"},
		{Path: at(".zen"), Names: []string{"cache"}, Class: ClassSafe, Reason: "Zen site cache"},

		// --- toolchains -------------------------------------------------
		{Path: at(".local", "share", "zed", "external_agents", "registry"), Class: ClassRebuildable, Reason: "old Zed agent versions"},
		{Path: at(".local", "share", "zed", "extensions", "work"), Class: ClassRebuildable, Reason: "Zed extension build cache"},
		{Path: at(".local", "share", "zed", "copilot"), Class: ClassRebuildable, Reason: "Zed Copilot cache"},
		{Path: at("go", "pkg", "mod"), Class: ClassRebuildable, Reason: "Go module cache"},
		{Path: at(".cargo", "registry"), Class: ClassRebuildable, Reason: "Cargo registry cache and sources"},

		// --- review only ------------------------------------------------
		{Path: at("Pictures", "Screenshots"), Class: ClassReview, Reason: "screenshots: archive or compress"},
		{Path: at(".rustup", "toolchains"), Class: ClassReview, Reason: "Rust toolchains: older ones may be removable"},
		{Path: at(".nvm", "versions", "node"), Class: ClassReview, Reason: "nvm Node versions"},
		{Path: at(".codex", "packages"), Class: ClassReview, Reason: "downloaded Codex packages"},
		{Path: at(".local", "share", "Trash"), Class: ClassReview, Reason: "trash: emptying is permanent, not a cache"},

		// --- protected --------------------------------------------------
		{Path: at("Documents"), Class: ClassNever, Reason: "protected: user documents"},
		{Path: at("Pictures"), Class: ClassNever, Reason: "protected: user pictures"},
		{Path: at("Videos"), Class: ClassNever, Reason: "protected: user videos"},
		{Path: at("Music"), Class: ClassNever, Reason: "protected: user music"},
		{Path: at("Desktop"), Class: ClassNever, Reason: "protected: desktop"},
		{Path: at("Downloads"), Class: ClassNever, Reason: "protected: review only, never auto-remove"},
		{Path: at("Applications"), Class: ClassNever, Reason: "protected: managed AppImages"},
		{Path: at("dotfiles"), Class: ClassNever, Reason: "protected: dotfiles repo"},
		{Path: at("scripts"), Class: ClassNever, Reason: "protected: scripts"},
		{Path: at("appsgit"), Class: ClassNever, Reason: "protected: project checkouts"},
		{Path: at(".ssh"), Class: ClassNever, Reason: "protected: SSH keys"},
		{Path: at(".gnupg"), Class: ClassNever, Reason: "protected: GPG state"},
		{Path: at(".password-store"), Class: ClassNever, Reason: "protected: password store"},
		{Path: at(".thunderbird"), Class: ClassNever, Reason: "protected: mail data"},
		{Path: at(".var", "app", "com.usebottles.bottles"), Class: ClassNever, Reason: "protected: Wine bottles"},
		{Path: at(".local", "share", "Steam", "steamapps", "common"), Class: ClassNever, Reason: "protected: installed games"},
		{Path: at(".zen"), Class: ClassNever, Reason: "protected: browser profile"},
		{Path: at(".mozilla"), Class: ClassNever, Reason: "protected: browser profile"},
		{Path: at(".config", "google-chrome"), Class: ClassNever, Reason: "protected: browser profile"},
		{Path: at(".config", "chromium"), Class: ClassNever, Reason: "protected: browser profile"},
		{Path: at(".config", "net.imput.helium"), Class: ClassNever, Reason: "protected: browser profile"},
	}

	if goos == "windows" {
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		rules = append(rules,
			Rule{
				Path:   filepath.Join(localAppData, "Temp"),
				Class:  ClassReview,
				Reason: "Windows temporary files: review before removing",
			},
			Rule{
				Path:   filepath.Join(localAppData, "Google", "Chrome", "User Data"),
				Names:  cacheNames,
				Class:  ClassSafe,
				Reason: "Chrome cache subdirectory",
			},
			Rule{
				Path:   filepath.Join(localAppData, "Microsoft", "Edge", "User Data"),
				Names:  cacheNames,
				Class:  ClassSafe,
				Reason: "Edge cache subdirectory",
			},
			Rule{
				Path:   filepath.Join(localAppData, "Chromium", "User Data"),
				Names:  cacheNames,
				Class:  ClassSafe,
				Reason: "Chromium cache subdirectory",
			},
			Rule{
				Path:   filepath.Join(localAppData, "Mozilla", "Firefox", "Profiles"),
				Names:  []string{"cache2"},
				Class:  ClassSafe,
				Reason: "Firefox site cache",
			},
		)
	}

	return New(rules)
}
