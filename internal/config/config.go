// Package config loads the small on-disk configuration for the default TUI.
//
// It is deliberately boring: a JSON file with a list of roots, scan defaults,
// and the cleanup commands the interface may offer. There is no shell script
// and no string command line; every command in the file is an argv list, so a
// pipe or a $(...) is impossible to express. A missing file is created with
// defaults on first run.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// DefaultDepth and DefaultMinSize mirror the flags used by the Bash workflow.
const (
	DefaultDepth   = 2
	DefaultMinSize = "50M"
	DefaultTop     = 0
)

// Version is the schema version written to new config files. Older files with
// no version field are v1 and still load: a bare string root is accepted.
const Version = 2

// Config is the persisted settings file.
type Config struct {
	// Version is informational; a missing value means 1 (string roots).
	Version int `json:"version,omitempty"`
	// Roots are the directories scanned when `duckling` is run with no
	// arguments. Each is expanded for a leading ~ and made absolute.
	Roots []Root `json:"roots"`
	// Depth is how many directory levels below each root are listed.
	Depth int `json:"depth"`
	// MinSize hides entries below this size in both metrics.
	MinSize string `json:"min_size"`
	// Top limits how many rows are shown; 0 means no limit.
	Top int `json:"top,omitempty"`
	// Commands are the cleanup recipes offered by the interface.
	Commands []Command `json:"commands,omitempty"`
}

// Root is one configured scan root.
//
// Cleanable is what makes a path selectable in the interface. It defaults to
// false: a root added for measurement is not thereby a root you agreed to
// delete from. OverrideProtection is the explicit escape hatch for a path that
// the built-in policy marks "never"; / and ~ are refused even with it set.
type Root struct {
	Path               string `json:"path"`
	Cleanable          bool   `json:"cleanable,omitempty"`
	OverrideProtection bool   `json:"override_protection,omitempty"`
	Note               string `json:"note,omitempty"`
}

// UnmarshalJSON accepts both the v1 string form and the object form, so an
// existing config file keeps working without an edit.
func (r *Root) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*r = Root{Path: s}
		return nil
	}
	type plain Root
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return fmt.Errorf("root must be a path string or an object: %w", err)
	}
	*r = Root(p)
	return nil
}

// MarshalJSON always writes the object form, which is what v2 documents.
func (r Root) MarshalJSON() ([]byte, error) {
	type plain Root
	return json.Marshal(plain(r))
}

// Command is one cleanup recipe.
//
// Measure is a list of paths sized by the scanner — no process is spawned to
// find out how big something is. Check is a read-only argv whose output is
// shown before anything is confirmed. Run is the destructive argv and is only
// executed after the plan screen and a typed yes. NeedsRoot recipes are never
// executed by duckling: the exact command is printed for the owner to run.
type Command struct {
	Name      string   `json:"name"`
	About     string   `json:"about,omitempty"`
	Measure   []string `json:"measure,omitempty"`
	Check     []string `json:"check,omitempty"`
	Run       []string `json:"run,omitempty"`
	NeedsRoot bool     `json:"needs_root,omitempty"`
	Disabled  bool     `json:"disabled,omitempty"`
}

// Enabled reports whether the interface should offer the recipe.
func (c Command) Enabled() bool { return !c.Disabled }

// Default returns the first-run configuration: the user cache only, plus the
// recipes the owner asked for.
func Default(home string) Config {
	at := func(parts ...string) string {
		return filepath.Join(append([]string{home}, parts...)...)
	}
	return Config{
		Version: Version,
		Roots:   []Root{defaultRoot(home)},
		Depth:   DefaultDepth,
		MinSize: DefaultMinSize,
		Top:     DefaultTop,
		Commands: []Command{
			{
				Name:    "Trash",
				About:   "empties the trash; permanent, nothing is recoverable afterwards",
				Measure: []string{at(".local", "share", "Trash")},
				Run:     []string{"trash-empty"},
			},
			{
				Name:    "yay build cache",
				About:   "AUR build directories; regenerated on the next build",
				Measure: []string{at(".cache", "yay")},
				Run:     []string{"yay", "-Sc", "--noconfirm"},
			},
			{
				Name:      "pacman package cache",
				About:     "cached packages no longer installed; needs root",
				Measure:   []string{"/var/cache/pacman/pkg"},
				Run:       []string{"pacman", "-Sc", "--noconfirm"},
				NeedsRoot: true,
			},
			{
				Name:      "systemd journal",
				About:     "archived journal entries older than 14 days; shows recent errors first",
				Check:     []string{"journalctl", "-p", "err", "-b", "--no-pager", "-n", "40"},
				Run:       []string{"journalctl", "--vacuum-time=14d"},
				NeedsRoot: true,
			},
		},
	}
}

func defaultRoot(home string) Root {
	cacheDir := ""
	if runtime.GOOS == "windows" {
		cacheDir, _ = os.UserCacheDir()
	}
	return defaultRootForOS(home, runtime.GOOS, cacheDir)
}

func defaultRootForOS(home, goos, cacheDir string) Root {
	if goos == "windows" {
		if cacheDir == "" {
			cacheDir = filepath.Join(home, "AppData", "Local")
		}
		return Root{
			Path: cacheDir,
			Note: "Windows app data; only recognized cache folders are cleanable",
		}
	}
	return Root{Path: filepath.Join(home, ".cache"), Cleanable: true, Note: "regenerates"}
}

// Path is the default config file location.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate config directory: %w", err)
	}
	return filepath.Join(dir, "duckling", "config.json"), nil
}

// Result describes a load: the effective config, where it came from, and
// anything the user should know about paths that were adjusted.
type Result struct {
	Config  Config
	Path    string
	Created bool
	Warning []string
}

// Load reads path, or the default location when path is empty. A missing file
// is created with defaults, and its absence is reported through Created rather
// than silently invented.
func Load(path, home string) (Result, error) {
	if path == "" {
		p, err := Path()
		if err != nil {
			return Result{}, err
		}
		path = p
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return Result{}, fmt.Errorf("config path: %w", err)
	}
	out := Result{Path: abs}

	data, err := os.ReadFile(abs)
	switch {
	case err == nil:
		var cfg Config
		if err := json.Unmarshal(data, &cfg); err != nil {
			return Result{}, fmt.Errorf("%s: %w — this build reads a version %d config; "+
				"if the file was written for an older binary, rebuild it, and if it was written "+
				"for a newer one, this binary is out of date", abs, err, Version)
		}
		out.Config = cfg
	case errors.Is(err, os.ErrNotExist):
		out.Config = Default(home)
		out.Created = true
		if err := write(abs, out.Config); err != nil {
			return Result{}, err
		}
	default:
		return Result{}, fmt.Errorf("%s: %w", abs, err)
	}

	out.Config, out.Warning = Normalize(out.Config, home)
	return out, nil
}

// Normalize expands roots, fills defaults, drops a root nested inside another
// root (the shallow scan already covers it), and reports recipes that cannot
// run as written.
func Normalize(cfg Config, home string) (Config, []string) {
	var warnings []string

	roots := make([]Root, 0, len(cfg.Roots))
	for _, r := range cfg.Roots {
		p := Expand(r.Path, home)
		if p == "" {
			continue
		}
		if p == "/" {
			if r.Cleanable {
				warnings = append(warnings, "ignoring cleanable root / (too broad)")
			} else {
				warnings = append(warnings, "ignoring root / (too broad)")
			}
			continue
		}
		if r.Cleanable && p == home {
			warnings = append(warnings, "home is scanned but not cleanable: a whole-home root would make ~/.ssh selectable")
			r.Cleanable = false
		}
		r.Path = p
		roots = append(roots, r)
	}
	if len(roots) == 0 {
		fallback := defaultRoot(home)
		roots = []Root{fallback}
		warnings = append(warnings, "no usable roots; falling back to "+fallback.Path)
	}

	// Shallowest first, so a nested root is easy to spot and drop.
	sortByDepth(roots)
	kept := make([]Root, 0, len(roots))
	for _, r := range roots {
		nested := false
		for _, k := range kept {
			if r.Path == k.Path || strings.HasPrefix(r.Path, k.Path+string(filepath.Separator)) {
				warnings = append(warnings, "root "+r.Path+" is inside "+k.Path+"; skipped")
				nested = true
				break
			}
		}
		if !nested {
			kept = append(kept, r)
		}
	}

	if cfg.Depth == 0 {
		cfg.Depth = DefaultDepth
	}
	if cfg.Depth < -1 {
		cfg.Depth = -1
	}
	if strings.TrimSpace(cfg.MinSize) == "" {
		cfg.MinSize = DefaultMinSize
	}
	if cfg.Top < 0 {
		cfg.Top = 0
	}
	cfg.Version = Version
	cfg.Roots = kept

	commands := make([]Command, 0, len(cfg.Commands))
	for i, c := range cfg.Commands {
		c.Name = strings.TrimSpace(c.Name)
		if c.Name == "" {
			warnings = append(warnings, fmt.Sprintf("command %d has no name; ignored", i+1))
			continue
		}
		if len(c.Run) == 0 && len(c.Check) == 0 && len(c.Measure) == 0 {
			warnings = append(warnings, "command "+c.Name+" does nothing; ignored")
			continue
		}
		if c.Enabled() && len(c.Run) == 0 {
			warnings = append(warnings, "command "+c.Name+" has no run step; it can only be measured or checked")
		}
		measure := make([]string, 0, len(c.Measure))
		for _, m := range c.Measure {
			if p := Expand(m, home); p != "" {
				measure = append(measure, p)
			}
		}
		c.Measure = measure
		commands = append(commands, c)
	}
	cfg.Commands = commands
	return cfg, warnings
}

// Paths returns just the root paths, in order.
func (c Config) Paths() []string {
	out := make([]string, 0, len(c.Roots))
	for _, r := range c.Roots {
		out = append(out, r.Path)
	}
	return out
}

// RootFor returns the configured root that is or contains p.
func (c Config) RootFor(p string) (Root, bool) {
	for _, r := range c.Roots {
		if p == r.Path || strings.HasPrefix(p, r.Path+string(filepath.Separator)) {
			return r, true
		}
	}
	return Root{}, false
}

// Expand applies a leading ~ and makes the path absolute. A relative path is
// read relative to home, not the current directory, so config files behave the
// same from any shell.
func Expand(p, home string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if p == "~" {
		p = home
	} else if strings.HasPrefix(p, "~/") {
		p = filepath.Join(home, p[2:])
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(home, p)
	}
	return filepath.Clean(p)
}

// Save writes cfg to path with the standard formatting.
func Save(path string, cfg Config) error {
	return write(path, cfg)
}

func write(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func sortByDepth(paths []Root) {
	// Insertion sort keeps this dependency-free and the lists tiny.
	for i := 1; i < len(paths); i++ {
		for j := i; j > 0 && strings.Count(paths[j].Path, string(filepath.Separator)) < strings.Count(paths[j-1].Path, string(filepath.Separator)); j-- {
			paths[j], paths[j-1] = paths[j-1], paths[j]
		}
	}
}
