package policy

import (
	"path/filepath"
	"testing"
)

func TestLongestMatchWins(t *testing.T) {
	home := "/home/x"
	table := Default(home)

	cases := []struct {
		path string
		want Class
	}{
		{filepath.Join(home, ".cache", "yay"), ClassSafe},
		{filepath.Join(home, ".cache", "yay", "pkg"), ClassSafe},
		{filepath.Join(home, ".cache", "something-else"), ClassUnknown},
		{filepath.Join(home, "go", "pkg", "mod"), ClassRebuildable},
		{filepath.Join(home, "Documents"), ClassNever},
		{filepath.Join(home, "Documents", "taxes"), ClassNever},
		{filepath.Join(home, ".config", "google-chrome"), ClassNever},
		{filepath.Join(home, ".config", "google-chrome", "Default", "Cache"), ClassSafe},
		{filepath.Join(home, ".config", "google-chrome", "Default", "Cookies"), ClassNever},
	}
	for _, c := range cases {
		got, _ := table.Classify(c.path)
		if got != c.want {
			t.Errorf("%s: class = %q, want %q", c.path, got, c.want)
		}
	}
}

func TestNameRuleDoesNotMatchTheRootItself(t *testing.T) {
	root := "/home/x/.config/google-chrome"
	table := New([]Rule{
		{Path: root, Names: []string{"Cache"}, Class: ClassSafe},
		{Path: root, Class: ClassNever},
	})
	if got, _ := table.Classify(root); got != ClassNever {
		t.Fatalf("profile root = %q, want never", got)
	}
	if got, _ := table.Classify(filepath.Join(root, "Cache")); got != ClassSafe {
		t.Fatalf("cache dir = %q, want safe", got)
	}
}

func TestNilTableIsUnknown(t *testing.T) {
	var table *Table
	if got, _ := table.Classify("/anything"); got != ClassUnknown {
		t.Fatalf("class = %q, want unknown", got)
	}
}

func TestNewSkipsEmptyRules(t *testing.T) {
	table := New([]Rule{{Path: "", Class: ClassSafe}, {Path: "/ok", Class: ClassReview}})
	if got := len(table.Rules()); got != 1 {
		t.Fatalf("rules = %d, want 1", got)
	}
}
