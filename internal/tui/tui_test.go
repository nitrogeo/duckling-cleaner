package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"duckling/internal/clean"
	"duckling/internal/policy"
	"duckling/internal/scan"
)

func sampleModel() Model {
	b := &scan.Bundle{
		Roots: []*scan.Result{{
			Root:    "/tmp/fixture",
			Started: time.Now().Add(-time.Second), Finished: time.Now(),
		}},
		Started:  time.Now().Add(-time.Second),
		Finished: time.Now(),
		Entries: []scan.Entry{
			{Path: "/tmp/fixture/cache", Display: "/tmp/fixture/cache", Kind: "dir", Depth: 1, Allocated: 2 << 20, Logical: 1 << 20, Status: scan.StatusMeasured, Class: policy.ClassSafe, Reason: "test cache"},
			{Path: "/tmp/fixture/steam", Display: "/tmp/fixture/steam", Kind: "dir", Depth: 1, Allocated: 4 << 20, Logical: 4 << 20, Status: scan.StatusMeasured, Class: policy.ClassRebuildable, Reason: "test steam"},
			{Path: "/tmp/fixture/docs", Display: "/tmp/fixture/docs", Kind: "dir", Depth: 1, Allocated: 8 << 20, Logical: 8 << 20, Status: scan.StatusMeasured, Class: policy.ClassNever, Reason: "user data"},
		},
		Errors: []scan.Entry{
			{Path: "/tmp/fixture/locked", Display: "/tmp/fixture/locked", Status: scan.StatusUnreadable, Err: "permission denied"},
		},
		Files: 12, Dirs: 3, Logical: 13 << 20, Allocated: 14 << 20,
		TotalErrors: 1, ReclaimEstimate: 6 << 20,
	}
	tbl := policy.New([]policy.Rule{
		{Path: "/tmp/fixture/cache", Class: policy.ClassSafe},
		{Path: "/tmp/fixture/steam", Class: policy.ClassRebuildable},
		{Path: "/tmp/fixture/docs", Class: policy.ClassNever},
	})
	m := New(context.Background(), func() {}, Deps{
		Opts:       scan.Options{Depth: 2, MinSize: 0},
		Roots:      []string{"/tmp/fixture"},
		Table:      tbl,
		ConfigPath: "/tmp/config.json",
	})
	m.mode = modeList
	m.bundle = b
	m.width, m.height = 300, 30
	m.ready = true
	return m
}

func key(m Model, k tea.KeyMsg) Model {
	updated, _ := m.Update(k)
	return updated.(Model)
}

func runeKey(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestListViewShowsRowsAndDisclaimer(t *testing.T) {
	out := sampleModel().View()
	for _, want := range []string{"duckling", "ALLOCATED", "test cache", "Not a promise of freed space"} {
		if !strings.Contains(out, want) {
			t.Errorf("view missing %q\n---\n%s", want, out)
		}
	}
	if strings.Contains(strings.ToLower(out), "safe reclaim") {
		t.Errorf("view says safe reclaim:\n%s", out)
	}
}

func TestSpaceSelectsOnlyEligible(t *testing.T) {
	m := sampleModel()
	m = key(m, tea.KeyMsg{Type: tea.KeySpace})
	if !m.selected["/tmp/fixture/cache"] {
		t.Fatal("space did not select the safe row")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyDown})
	m = key(m, tea.KeyMsg{Type: tea.KeyDown})
	m = key(m, tea.KeyMsg{Type: tea.KeySpace})
	if m.selected["/tmp/fixture/docs"] {
		t.Fatal("a never-class row was selectable")
	}
	if !strings.Contains(m.View(), "not cleanable") {
		t.Errorf("view does not explain why: %s", m.View())
	}
}

func TestSelectAllSkipsNever(t *testing.T) {
	m := sampleModel()
	m = key(m, runeKey("a"))
	if len(m.selected) != 2 {
		t.Fatalf("selected %d rows, want 2", len(m.selected))
	}
	if m.selected["/tmp/fixture/docs"] {
		t.Fatal("select-all included a never-class row")
	}
	m = key(m, runeKey("n"))
	if len(m.selected) != 0 {
		t.Fatal("n did not clear the selection")
	}
}

func TestPlanNeedsYesBeforeApplying(t *testing.T) {
	m := sampleModel()
	m = key(m, tea.KeyMsg{Type: tea.KeySpace})
	m = key(m, runeKey("x"))
	if m.mode != modePlan {
		t.Fatalf("mode = %v, want plan", m.mode)
	}
	if len(m.plan.Targets) != 1 || m.plan.Total != 2<<20 {
		t.Fatalf("plan = %+v", m.plan)
	}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode == modeApplying || cmd != nil {
		t.Fatal("enter applied without typing yes")
	}

	for _, ch := range []string{"y", "e", "s"} {
		m = key(m, runeKey(ch))
	}
	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeApplying || cmd == nil {
		t.Fatalf("yes+enter did not start applying: mode=%v cmd=%v", m.mode, cmd)
	}
}

func TestEscLeavesPlan(t *testing.T) {
	m := sampleModel()
	m = key(m, tea.KeyMsg{Type: tea.KeySpace})
	m = key(m, runeKey("x"))
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.mode != modeList {
		t.Fatalf("esc left mode = %v, want list", m.mode)
	}
}

func TestErrorsToggle(t *testing.T) {
	m := sampleModel()
	m = key(m, runeKey("e"))
	if !m.showErrors {
		t.Fatal("e did not open the errors view")
	}
	if !strings.Contains(m.View(), "permission denied") {
		t.Errorf("errors view missing the error\n%s", m.View())
	}
	m = key(m, runeKey("e"))
	if m.showErrors {
		t.Fatal("e did not return to candidates")
	}
}

func TestDoneViewReportsOutcomes(t *testing.T) {
	m := sampleModel()
	updated, _ := m.Update(appliedMsg{outcomes: []clean.Outcome{
		{Path: "/tmp/fixture/cache", Allocated: 2 << 20, Removed: true},
		{Path: "/tmp/fixture/steam", Allocated: 4 << 20, Err: "permission denied"},
	}})
	m = updated.(Model)
	out := m.View()
	for _, want := range []string{"cleanup finished", "1 removed · 1 failed", "/tmp/fixture/cache", "permission denied"} {
		if !strings.Contains(out, want) {
			t.Errorf("done view missing %q\n%s", want, out)
		}
	}
}

func TestQuitKeyCancels(t *testing.T) {
	cancelled := false
	m := New(context.Background(), func() { cancelled = true }, Deps{
		Opts:  scan.Options{},
		Roots: []string{"/tmp/fixture"},
		Table: policy.New(nil),
	})
	m.ready = true
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	_ = updated
	if cmd == nil {
		t.Fatal("q did not return a command")
	}
	if !cancelled {
		t.Fatal("q did not cancel the scan context")
	}
}

func TestScanningViewMentionsRoots(t *testing.T) {
	m := New(context.Background(), func() {}, Deps{
		Opts:       scan.Options{Depth: 2},
		Roots:      []string{"/tmp/fixture"},
		Table:      policy.New(nil),
		ConfigPath: "/tmp/config.json",
	})
	m.mode = modeScanning
	m.width, m.height = 100, 30
	m.ready = true
	out := m.View()
	if !strings.Contains(out, "scanning") || !strings.Contains(out, "/tmp/fixture") {
		t.Errorf("scanning view = %q", out)
	}
}

func TestCursorMovesAndClamps(t *testing.T) {
	m := sampleModel()
	m = key(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", m.cursor)
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyUp})
	m = key(m, tea.KeyMsg{Type: tea.KeyUp})
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, want 0", m.cursor)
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
