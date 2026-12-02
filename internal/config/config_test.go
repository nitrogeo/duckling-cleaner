package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCreatesDefaultsWhenMissing(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "cfg", "config.json")
	res, err := Load(path, home)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created {
		t.Fatal("missing file was not reported as created")
	}
	if len(res.Config.Roots) != 1 || res.Config.Roots[0].Path != filepath.Join(home, ".cache") {
		t.Fatalf("roots = %v", res.Config.Roots)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config file was not written: %v", err)
	}

	again, err := Load(path, home)
	if err != nil {
		t.Fatal(err)
	}
	if again.Created {
		t.Fatal("second load recreated the file")
	}
}

func TestWindowsDefaultScansLocalAppDataWithoutMakingItCleanable(t *testing.T) {
	cacheDir := `C:\Users\example\AppData\Local`
	root := defaultRootForOS(`C:\Users\example`, "windows", cacheDir)
	if root.Path != cacheDir {
		t.Fatalf("root path = %q, want %q", root.Path, cacheDir)
	}
	if root.Cleanable {
		t.Fatal("LocalAppData must not be made wholly cleanable")
	}
}

func TestLoadRejectsBadJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path, t.TempDir()); err == nil {
		t.Fatal("bad JSON was accepted")
	}
}

func TestNormalizeExpandsAndDropsNestedRoots(t *testing.T) {
	home := "/home/example"
	cfg, warn := Normalize(Config{
		Roots: []Root{
			{Path: "~/.cache"},
			{Path: "/home/example/.cache/pip"},
			{Path: "/tmp/other"},
			{Path: "relative"},
		},
		Depth:   0,
		MinSize: "",
	}, home)

	want := []string{"/tmp/other", "/home/example/.cache", "/home/example/relative"}
	if len(cfg.Roots) != len(want) {
		t.Fatalf("roots = %v, want %v", cfg.Roots, want)
	}
	for i := range want {
		if cfg.Roots[i].Path != want[i] {
			t.Fatalf("roots = %v, want %v", cfg.Roots, want)
		}
	}
	if len(warn) != 1 {
		t.Fatalf("warnings = %v", warn)
	}
	if cfg.Depth != DefaultDepth || cfg.MinSize != DefaultMinSize {
		t.Fatalf("defaults not filled: %+v", cfg)
	}
}

func TestNormalizeRefusesFilesystemRoot(t *testing.T) {
	cfg, warn := Normalize(Config{Roots: []Root{{Path: "/"}}}, "/home/example")
	if cfg.Roots[0].Path != "/home/example/.cache" {
		t.Fatalf("roots = %v", cfg.Roots)
	}
	if len(warn) != 2 {
		t.Fatalf("warnings = %v", warn)
	}
}
