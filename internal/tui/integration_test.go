package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"duckling/internal/config"
	"duckling/internal/policy"
	"duckling/internal/recipe"
	"duckling/internal/scan"
)

// This drives the real scanner and the real cleaner over a temporary fixture:
// menu -> scan -> select -> plan -> yes -> removed -> menu. No terminal needed.
func TestEndToEndDeclaredRootIsCleanable(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "cache")
	doomed := filepath.Join(root, "sub")
	if err := os.MkdirAll(doomed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(doomed, "blob"), make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{
		Version: 2,
		Roots:   []config.Root{{Path: root, Cleanable: true}},
		Depth:   2,
		MinSize: "0",
	}
	table, _ := policy.WithDeclared(policy.Default(home), []policy.Declared{{Path: root}})

	m := New(context.Background(), func() {}, Deps{
		Opts:       scan.Options{Depth: 2, MinSize: 0},
		Roots:      []string{root},
		Table:      table,
		Config:     cfg,
		ConfigPath: filepath.Join(home, "config.json"),
		Sudo:       &recipe.Sudo{},
	})
	m.width, m.height = 110, 40
	m.ready = true

	if m.mode != modeMenu || m.View() == "" {
		t.Fatalf("menu did not render: mode %v", m.mode)
	}

	msg := m.scanCmd()()
	updated, _ := m.Update(msg)
	m = updated.(Model)
	if m.mode != modeList {
		t.Fatalf("mode = %v, want modeList", m.mode)
	}
	out := m.View()
	if !strings.Contains(out, "sub") {
		t.Fatalf("scan list missing the fixture row:\n%s", out)
	}

	// The row must be selectable, which is the whole point of "cleanable".
	var found bool
	for _, e := range m.entries() {
		if e.Path == doomed {
			found = true
			if e.Class != policy.ClassSafe {
				t.Fatalf("declared root row classed %s", e.Class)
			}
		}
	}
	if !found {
		t.Fatalf("fixture dir not in entries: %+v", m.entries())
	}

	updated, _ = m.Update(runeKey("a"))
	m = updated.(Model)
	updated, _ = m.Update(runeKey("x"))
	m = updated.(Model)
	if m.mode != modePlan {
		t.Fatalf("mode = %v, want modePlan", m.mode)
	}

	for _, r := range "yes" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(Model)
	}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeApplying || cmd == nil {
		t.Fatalf("mode = %v", m.mode)
	}

	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if m.mode != modeDone {
		t.Fatalf("mode = %v, want modeDone", m.mode)
	}
	if _, err := os.Stat(doomed); !os.IsNotExist(err) {
		t.Fatalf("fixture was not removed: %v", err)
	}
	if out := m.View(); !strings.Contains(out, "1 removed") {
		t.Fatalf("done view:\n%s", out)
	}

	updated, _ = m.Update(runeKey("q"))
	m = updated.(Model)
	if m.mode != modeMenu {
		t.Fatalf("q from the result screen went to %v, want the menu", m.mode)
	}
}

// Every screen must render without panicking, before and after a scan.
func TestEveryScreenRenders(t *testing.T) {
	m := menuModel()
	screens := []struct {
		mode mode
		name string
	}{
		{modeMenu, "menu"},
		{modeSudo, "sudo"},
		{modeCommands, "commands"},
		{modeCommandPlan, "command plan"},
		{modeCommandRunning, "running"},
		{modeCommandDone, "done"},
		{modeScanning, "scanning"},
		{modePlan, "plan"},
		{modeApplying, "applying"},
		{modeFailed, "failed"},
	}
	m.cmdChosen = map[string]bool{"Trash": true, "Journal": true}
	m.running = "Trash"
	m.lastName = "Trash"
	m.lastRun = recipe.Result{Output: "line\nline", ExitCode: 0}
	m.scanErr = os.ErrPermission
	for _, s := range screens {
		m.mode = s.mode
		out := m.View()
		if out == "" {
			t.Errorf("%s rendered an empty view", s.name)
		}
		if strings.Contains(out, "s3cret") {
			t.Errorf("%s leaked a password", s.name)
		}
	}
}
