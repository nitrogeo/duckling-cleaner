package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"duckling/internal/config"
	"duckling/internal/policy"
	"duckling/internal/recipe"
	"duckling/internal/scan"
)

func menuModel() Model {
	m := New(context.Background(), func() {}, Deps{
		Opts:  scan.Options{Depth: 2, MinSize: 0},
		Roots: []string{"/tmp/fixture"},
		Table: policy.New(nil),
		Config: config.Config{Commands: []config.Command{
			{Name: "Trash", About: "empty it", Measure: []string{"/tmp/fixture"}, Run: []string{"/bin/echo", "trash"}},
			{Name: "Journal", About: "vacuum", Check: []string{"/bin/echo", "err"}, Run: []string{"/bin/echo", "vac"}, NeedsRoot: true},
		}},
		ConfigPath: "/tmp/config.json",
		Sudo:       &recipe.Sudo{},
	})
	m.width, m.height = 120, 40
	m.ready = true
	return m
}

func TestMenuIsTheFirstScreen(t *testing.T) {
	m := menuModel()
	if m.mode != modeMenu {
		t.Fatalf("mode = %v, want modeMenu", m.mode)
	}
	if cmd := m.Init(); cmd != nil {
		t.Fatal("the interface started a scan before the user chose one")
	}
	out := m.View()
	for _, want := range []string{"duckling", "scan & clean", "cleanup commands", "unlock root"} {
		if !strings.Contains(out, want) {
			t.Errorf("menu missing %q\n%s", want, out)
		}
	}
}

func TestMenuStartsScanOnOne(t *testing.T) {
	m := menuModel()
	updated, cmd := m.Update(runeKey("1"))
	m = updated.(Model)
	if m.mode != modeScanning {
		t.Fatalf("mode = %v, want modeScanning", m.mode)
	}
	if cmd == nil {
		t.Fatal("choosing scan returned no command")
	}
}

func TestCommandsScreenListsRecipesAndNeverDeletes(t *testing.T) {
	m := menuModel()
	m.mode = modeCommands
	out := m.View()
	for _, want := range []string{"Trash", "Journal", "run: /bin/echo trash", "root"} {
		if !strings.Contains(out, want) {
			t.Errorf("commands view missing %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "type yes and press enter") {
		t.Fatalf("the command list must not offer a delete path: %s", out)
	}
}

func TestCommandPlanNeedsTypedYes(t *testing.T) {
	m := menuModel()
	m.mode = modeCommands
	m.cmdCursor = 0
	m.cmdChosen = map[string]bool{"Trash": true}

	updated, _ := m.Update(runeKey("x"))
	m = updated.(Model)
	if m.mode != modeCommandPlan {
		t.Fatalf("mode = %v, want modeCommandPlan", m.mode)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeCommandPlan {
		t.Fatal("enter alone left the plan screen")
	}

	for _, r := range "yes" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(Model)
	}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeCommandRunning || cmd == nil {
		t.Fatalf("mode = %v, cmd nil = %v", m.mode, cmd == nil)
	}
}

func TestSudoPromptMasksThePassword(t *testing.T) {
	m := menuModel()
	updated, _ := m.Update(runeKey("u"))
	m = updated.(Model)
	if m.mode != modeSudo {
		t.Fatalf("mode = %v, want modeSudo", m.mode)
	}
	for _, r := range "s3cret" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(Model)
	}
	out := m.View()
	if strings.Contains(out, "s3cret") {
		t.Fatal("the password was rendered")
	}
	if !strings.Contains(out, "••••••") {
		t.Errorf("mask missing\n%s", out)
	}
	if m.pwLen != 6 {
		t.Fatalf("pwLen = %d", m.pwLen)
	}
}

func TestNeedsRootRecipeIsSkippedWhileLocked(t *testing.T) {
	m := menuModel()
	c := m.cfg.Commands[1]
	msg := m.runCmd(c)()
	got, ok := msg.(commandMsg)
	if !ok {
		t.Fatalf("msg = %T", msg)
	}
	if got.err == nil {
		t.Fatal("a needs_root recipe ran while root was locked")
	}
	if !strings.Contains(got.err.Error(), "unlock") {
		t.Fatalf("error should say to unlock: %v", got.err)
	}
}

func TestCommandDoneShowsOutputAndExit(t *testing.T) {
	m := menuModel()
	m.mode = modeCommandDone
	m.lastName = "Trash"
	m.lastRun = recipe.Result{Command: []string{"trash-empty"}, Output: "emptied", ExitCode: 0}
	out := m.View()
	for _, want := range []string{"command finished", "Trash", "emptied", "exit 0"} {
		if !strings.Contains(out, want) {
			t.Errorf("done view missing %q\n%s", want, out)
		}
	}
}
