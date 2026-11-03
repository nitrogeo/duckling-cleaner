// Package config loads the small on-disk configuration for the default TUI.
//
// It is deliberately boring: a JSON file with a list of roots and scan
// defaults. There is no shell code, no custom command, and no privilege
// escalation. A missing file is created with defaults on first run.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultDepth and DefaultMinSize mirror the flags used by the Bash workflow.
const (
	DefaultDepth   = 2
	DefaultMinSize = "50M"
	DefaultTop     = 0
)

// Config is the persisted settings file.
type Config struct {
	// Roots are the directories scanned when `duckling` is run with no
	// arguments. Each is expanded for a leading ~ and made absolute.
	Roots []string `json:"roots"`
	// Depth is how many directory levels below each root are listed.
	Depth int `json:"depth"`
	// MinSize hides entries below this size in both metrics.
	MinSize string `json:"min_size"`
	// Top limits how many rows are shown; 0 means no limit.
	Top int `json:"top,omitempty"`
}

// Default returns the first-run configuration: the user cache only.
func Default(home string) Config {
	return Config{
		Roots:   []string{filepath.Join(home, ".cache")},
		Depth:   DefaultDepth,
		MinSize: DefaultMinSize,
		Top:     DefaultTop,
	}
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
			return Result{}, fmt.Errorf("%s: %w", abs, err)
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

// Normalize expands roots, fills defaults, and drops a root nested inside
// another root (the shallow scan already covers it).
func Normalize(cfg Config, home string) (Config, []string) {
	var warnings []string

	roots := make([]string, 0, len(cfg.Roots))
	for _, r := range cfg.Roots {
		p := Expand(r, home)
		if p == "" {
			continue
		}
		if p == "/" {
			warnings = append(warnings, "ignoring root / (too broad)")
			continue
		}
		roots = append(roots, p)
	}
	if len(roots) == 0 {
		roots = []string{filepath.Join(home, ".cache")}
		warnings = append(warnings, "no usable roots; falling back to ~/.cache")
	}

	// Shallowest first, so a nested root is easy to spot and drop.
	sortByDepth(roots)
	kept := make([]string, 0, len(roots))
	for _, p := range roots {
		nested := false
		for _, k := range kept {
			if p == k || strings.HasPrefix(p, k+string(filepath.Separator)) {
				warnings = append(warnings, "root "+p+" is inside "+k+"; skipped")
				nested = true
				break
			}
		}
		if !nested {
			kept = append(kept, p)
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
	cfg.Roots = kept
	return cfg, warnings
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

func sortByDepth(paths []string) {
	// Insertion sort keeps this dependency-free and the lists tiny.
	for i := 1; i < len(paths); i++ {
		for j := i; j > 0 && strings.Count(paths[j], string(filepath.Separator)) < strings.Count(paths[j-1], string(filepath.Separator)); j-- {
			paths[j], paths[j-1] = paths[j-1], paths[j]
		}
	}
}
