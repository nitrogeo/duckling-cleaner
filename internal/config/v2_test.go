package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A v1 file has bare string roots. It must keep loading after the v2 change,
// because the owner edits this file by hand and nothing rewrites it.
func TestLoadAcceptsV1StringRoots(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "config.json")
	v1 := `{"roots": ["~/.cache", "~/.cache/yay"], "depth": 3}`
	if err := os.WriteFile(path, []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Load(path, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Config.Roots) != 1 {
		t.Fatalf("roots = %v, want the nested one dropped", res.Config.Roots)
	}
	if got, want := res.Config.Roots[0].Path, filepath.Join(home, ".cache"); got != want {
		t.Fatalf("root = %q, want %q", got, want)
	}
	if res.Config.Roots[0].Cleanable {
		t.Fatal("a v1 root was silently marked cleanable")
	}
	if res.Config.Depth != 3 {
		t.Fatalf("depth = %d", res.Config.Depth)
	}
}

func TestLoadV2ObjectRoots(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "config.json")
	v2 := `{"version": 2, "roots": [
		{"path": "~/scratch", "cleanable": true, "note": "disposable"},
		{"path": "~/Downloads", "cleanable": true, "override_protection": true}
	]}`
	if err := os.WriteFile(path, []byte(v2), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Load(path, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Config.Roots) != 2 {
		t.Fatalf("roots = %v", res.Config.Roots)
	}
	if !res.Config.Roots[0].Cleanable || res.Config.Roots[0].Note != "disposable" {
		t.Fatalf("root[0] = %+v", res.Config.Roots[0])
	}
	if !res.Config.Roots[1].OverrideProtection {
		t.Fatalf("root[1] = %+v", res.Config.Roots[1])
	}
}

func TestNormalizeRefusesCleanableHome(t *testing.T) {
	home := "/home/example"
	cfg, warn := Normalize(Config{Roots: []Root{{Path: "~", Cleanable: true}}}, home)
	if cfg.Roots[0].Cleanable {
		t.Fatal("home was left cleanable")
	}
	if len(warn) != 1 {
		t.Fatalf("warnings = %v, want the home refusal", warn)
	}
}

func TestDefaultHasTrashRecipe(t *testing.T) {
	cfg := Default("/home/example")
	var found Command
	for _, c := range cfg.Commands {
		if c.Name == "Trash" {
			found = c
		}
	}
	if found.Name == "" {
		t.Fatalf("default config has no Trash recipe: %+v", cfg.Commands)
	}
	if len(found.Run) == 0 || found.Run[0] != "trash-empty" {
		t.Fatalf("Trash run = %v", found.Run)
	}
	if len(found.Measure) != 1 || found.Measure[0] != filepath.Join("/home/example", ".local", "share", "Trash") {
		t.Fatalf("Trash measure = %v", found.Measure)
	}
	if found.NeedsRoot {
		t.Fatal("Trash is marked as needing root")
	}
}

// Unknown fields are dropped by encoding/json without complaint, which is why
// "just add it to the config" was never enough. Keep that behavior explicit.
func TestUnknownFieldIsIgnored(t *testing.T) {
	var cfg Config
	if err := json.Unmarshal([]byte(`{"roots": ["~/.cache"], "nonsense": 42}`), &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Roots) != 1 {
		t.Fatalf("roots = %v", cfg.Roots)
	}
}

func TestNormalizeDropsNamelessCommand(t *testing.T) {
	cfg, warn := Normalize(Config{Commands: []Command{{Run: []string{"echo"}}}}, "/home/example")
	if len(cfg.Commands) != 0 {
		t.Fatalf("commands = %+v", cfg.Commands)
	}
	if len(warn) == 0 {
		t.Fatal("nameless command was dropped silently")
	}
}

func TestRootForFindsContainingRoot(t *testing.T) {
	cfg, _ := Normalize(Config{Roots: []Root{{Path: "~/.cache", Cleanable: true}}}, "/home/example")
	if r, ok := cfg.RootFor("/home/example/.cache/yay/x"); !ok || !r.Cleanable {
		t.Fatalf("RootFor = %+v %v", r, ok)
	}
	if _, ok := cfg.RootFor("/home/example/other"); ok {
		t.Fatal("RootFor matched an unrelated path")
	}
}
