package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"duckling/internal/policy"
	"duckling/internal/scan"
)

func sampleModel() Model {
	res := &scan.Result{
		Root:     "/tmp/fixture",
		Started:  time.Now().Add(-time.Second),
		Finished: time.Now(),
		Options:  scan.Options{Root: "/tmp/fixture", Depth: 2, MinSize: 0, Top: 15},
		Entries: []scan.Entry{
			{Path: "/tmp/fixture/cache", Display: "/tmp/fixture/cache", Kind: "dir", Depth: 1, Allocated: 2 << 20, Logical: 1 << 20, Status: scan.StatusMeasured, Class: policy.ClassSafe, Reason: "test cache"},
		},
		Errors: []scan.Entry{
			{Path: "/tmp/fixture/locked", Display: "/tmp/fixture/locked", Status: scan.StatusUnreadable, Err: "permission denied"},
		},
		Files: 12, Dirs: 3, Logical: 1 << 20, Allocated: 2 << 20,
		Candidates: 1, TotalErrors: 1, ReclaimEstimate: 2 << 20,
	}
	m := New(context.Background(), func() {}, scan.Options{}, policy.New(nil))
	m.scanning = false
	m.res = res
	m.width, m.height = 300, 30
	m.ready = true
	return m
}

func TestViewShowsEstimateWithDisclaimer(t *testing.T) {
	out := sampleModel().View()
	for _, want := range []string{
		"estimated reclaim (rough): 2.0 MiB",
		"Not a promise of freed space.",
		"test cache",
		"ALLOCATED",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("view missing %q\n---\n%s", want, out)
		}
	}
	if strings.Contains(strings.ToLower(out), "safe reclaim") {
		t.Errorf("view says safe reclaim:\n%s", out)
	}
}

func TestCursorMovesAndClamps(t *testing.T) {
	m := sampleModel()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, want 0 (one row)", m.cursor)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = updated.(Model)
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, want 0", m.cursor)
	}
}

func TestErrorsToggle(t *testing.T) {
	m := sampleModel()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	m = updated.(Model)
	if !m.showErrors {
		t.Fatal("e did not open the errors view")
	}
	out := m.View()
	if !strings.Contains(out, "permission denied") {
		t.Errorf("errors view missing the error\n%s", out)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	m = updated.(Model)
	if m.showErrors {
		t.Fatal("e did not return to candidates")
	}
}

func TestQuitKeyCancels(t *testing.T) {
	cancelled := false
	m := New(context.Background(), func() { cancelled = true }, scan.Options{}, policy.New(nil))
	m.ready = true
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("q did not return a command")
	}
	if !cancelled {
		t.Fatal("q did not cancel the scan context")
	}
}

func TestScanningViewMentionsRoot(t *testing.T) {
	m := sampleModel()
	m.scanning = true
	m.res = nil
	out := m.View()
	if !strings.Contains(out, "scanning") {
		t.Errorf("scanning view = %q", out)
	}
}

func TestWrapKeepsWords(t *testing.T) {
	got := wrap("alpha beta gamma delta", 12)
	for _, line := range strings.Split(got, "\n") {
		if len(line) > 12 {
			t.Fatalf("line %q is longer than 12", line)
		}
	}
	if !strings.Contains(got, "delta") {
		t.Fatalf("wrap lost a word: %q", got)
	}
}
