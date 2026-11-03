// Package tui is the interactive Duckling interface.
//
// It scans the roots from the config file, lets the user select cleanable
// paths, shows an exact plan, and only then removes anything. All measurement
// lives in internal/scan, classification in internal/policy, and execution in
// internal/clean; this package owns presentation and key handling.
package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"duckling/internal/clean"
	"duckling/internal/policy"
	"duckling/internal/report"
	"duckling/internal/scan"
)

type mode int

const (
	modeScanning mode = iota
	modeList
	modePlan
	modeApplying
	modeDone
	modeFailed
)

type scanDoneMsg struct {
	bundle *scan.Bundle
	err    error
}

type appliedMsg struct {
	outcomes []clean.Outcome
}

// Model is the whole TUI state.
type Model struct {
	ctx    context.Context
	cancel context.CancelFunc

	opts       scan.Options
	roots      []string
	table      *policy.Table
	configPath string

	width  int
	height int
	ready  bool

	mode    mode
	bundle  *scan.Bundle
	scanErr error
	started time.Time

	cursor   int
	offset   int
	selected map[string]bool

	showErrors bool

	plan     clean.Plan
	confirm  string
	outcomes []clean.Outcome
	freed    int64
	status   string
}

// New builds a model that scans roots when the program starts.
func New(ctx context.Context, cancel context.CancelFunc, opts scan.Options, roots []string, table *policy.Table, configPath string) Model {
	return Model{
		ctx:        ctx,
		cancel:     cancel,
		opts:       opts,
		roots:      roots,
		table:      table,
		configPath: configPath,
		mode:       modeScanning,
		selected:   map[string]bool{},
		started:    time.Now(),
	}
}

// Run starts the terminal program. It returns when the user quits.
func Run(ctx context.Context, opts scan.Options, roots []string, table *policy.Table, configPath string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	p := tea.NewProgram(New(ctx, cancel, opts, roots, table, configPath), tea.WithAltScreen())
	_, err := p.Run()
	cancel()
	return err
}

func (m Model) Init() tea.Cmd {
	return m.scanCmd()
}

func (m Model) scanCmd() tea.Cmd {
	return func() tea.Msg {
		b, err := scan.WalkRoots(m.ctx, m.opts, m.roots, m.table)
		return scanDoneMsg{bundle: b, err: err}
	}
}

func (m Model) applyCmd() tea.Cmd {
	plan := m.plan
	roots := m.roots
	table := m.table
	return func() tea.Msg {
		return appliedMsg{outcomes: clean.Apply(plan, roots, table)}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ready = true
		m.clamp()
		return m, nil

	case scanDoneMsg:
		m.bundle = msg.bundle
		m.scanErr = msg.err
		m.selected = map[string]bool{}
		if msg.err != nil {
			m.mode = modeFailed
		} else {
			m.mode = modeList
		}
		m.cursor, m.offset = 0, 0
		m.clamp()
		return m, nil

	case appliedMsg:
		m.outcomes = msg.outcomes
		m.freed = clean.Freed(msg.outcomes)
		m.mode = modeDone
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Ctrl-C always leaves, from any screen.
	if msg.Type == tea.KeyCtrlC {
		m.cancel()
		return m, tea.Quit
	}

	switch m.mode {
	case modeScanning, modeApplying:
		if msg.String() == "q" {
			m.cancel()
			return m, tea.Quit
		}
		return m, nil

	case modeFailed:
		if msg.String() == "q" || msg.String() == "esc" {
			return m, tea.Quit
		}
		return m, nil

	case modePlan:
		switch msg.Type {
		case tea.KeyEsc:
			m.mode = modeList
			m.confirm = ""
			return m, nil
		case tea.KeyBackspace:
			if len(m.confirm) > 0 {
				m.confirm = m.confirm[:len(m.confirm)-1]
			}
			return m, nil
		case tea.KeyEnter:
			if m.confirm == "yes" {
				m.mode = modeApplying
				m.status = ""
				return m, m.applyCmd()
			}
			m.status = "type yes, then press enter"
			return m, nil
		case tea.KeyRunes:
			if len(m.confirm) < 12 {
				m.confirm += string(msg.Runes)
			}
			return m, nil
		}
		return m, nil

	case modeDone:
		switch msg.String() {
		case "q", "esc":
			m.cancel()
			return m, tea.Quit
		case "r":
			m.mode = modeScanning
			m.started = time.Now()
			m.outcomes = nil
			m.freed = 0
			m.status = ""
			return m, m.scanCmd()
		}
		return m, nil

	case modeList:
		switch msg.String() {
		case "q", "esc":
			m.cancel()
			return m, tea.Quit
		case "up", "k":
			m.cursor--
		case "down", "j":
			m.cursor++
		case "g", "home":
			m.cursor = 0
		case "G", "end":
			m.cursor = m.rowCount() - 1
		case " ":
			m.toggle()
		case "a":
			for _, e := range m.entries() {
				if m.eligible(e) {
					m.selected[e.Path] = true
				}
			}
		case "n":
			m.selected = map[string]bool{}
		case "e":
			if m.bundle != nil && len(m.bundle.Errors) > 0 {
				m.showErrors = !m.showErrors
				m.cursor, m.offset = 0, 0
			}
		case "x":
			if m.showErrors {
				m.status = "switch back to candidates before cleaning"
				break
			}
			m.plan = m.buildPlan()
			if len(m.plan.Targets) == 0 {
				m.status = "nothing selected"
				break
			}
			m.confirm = ""
			m.status = ""
			m.mode = modePlan
		}
		m.clamp()
		return m, nil
	}
	return m, nil
}

func (m *Model) toggle() {
	if m.bundle == nil || m.showErrors {
		return
	}
	rows := m.bundle.Entries
	if m.cursor < 0 || m.cursor >= len(rows) {
		return
	}
	e := rows[m.cursor]
	if !m.eligible(e) {
		m.status = fmt.Sprintf("%s is %s — not cleanable", e.Display, e.Class)
		return
	}
	if m.selected[e.Path] {
		delete(m.selected, e.Path)
	} else {
		m.selected[e.Path] = true
	}
}

func (m Model) eligible(e scan.Entry) bool {
	return e.Class == policy.ClassSafe || e.Class == policy.ClassRebuildable
}

func (m Model) entries() []scan.Entry {
	if m.bundle == nil {
		return nil
	}
	return m.bundle.Entries
}

func (m Model) buildPlan() clean.Plan {
	cands := make([]clean.Candidate, 0, len(m.selected))
	for _, e := range m.entries() {
		if !m.selected[e.Path] {
			continue
		}
		cands = append(cands, clean.Candidate{
			Path:      e.Path,
			Allocated: e.Allocated,
			Class:     e.Class,
			Reason:    e.Reason,
		})
	}
	return clean.Build(cands, m.roots, m.table)
}

func (m Model) View() string {
	if !m.ready {
		return "starting…"
	}
	switch m.mode {
	case modeScanning:
		return m.scanningView()
	case modeFailed:
		return m.boxed("scan failed", errorText(m.scanErr))
	case modePlan:
		return m.planView()
	case modeApplying:
		return m.applyingView()
	case modeDone:
		return m.doneView()
	}
	return m.listView()
}

func (m Model) scanningView() string {
	lines := []string{
		titleStyle.Render("duckling — scanning"),
		"",
	}
	for _, r := range m.roots {
		lines = append(lines, dimStyle.Render("  "+scan.DisplayPath(r)))
	}
	lines = append(lines,
		"",
		dimStyle.Render(fmt.Sprintf("depth %d · min %s · %s",
			m.opts.Depth, report.HumanBytes(m.opts.MinSize), scan.DisplayPath(m.configPath))),
		"",
		dimStyle.Render("ctrl+c cancels and quits"),
	)
	return strings.Join(lines, "\n")
}

func (m Model) listView() string {
	b := m.bundle
	if b == nil {
		return m.boxed("no result", "the scan returned nothing")
	}
	var out strings.Builder

	out.WriteString(titleStyle.Render("duckling"))
	out.WriteString("  ")
	rootWord := "roots"
	if len(b.Roots) == 1 {
		rootWord = "root"
	}
	out.WriteString(dimStyle.Render(fmt.Sprintf("%d %s · %d files · %d dirs · %s allocated",
		len(b.Roots), rootWord, b.Files, b.Dirs, report.HumanBytes(b.Allocated))))
	out.WriteString("\n")

	meta := fmt.Sprintf("scanned in %s · rough reclaim %s · %d errors",
		b.Finished.Sub(b.Started).Round(10*time.Millisecond),
		report.HumanBytes(b.ReclaimEstimate), b.TotalErrors)
	out.WriteString(dimStyle.Render(meta))
	out.WriteString("\n")
	for _, r := range b.Roots {
		out.WriteString(dimStyle.Render("  " + scan.DisplayPath(r.Root)))
	}
	out.WriteString("\n\n")

	if m.showErrors {
		out.WriteString(m.errorsView())
	} else {
		out.WriteString(m.entriesView())
	}

	out.WriteString("\n\n")
	selCount, selBytes := m.selectionTotal()
	out.WriteString(warnStyle.Render(fmt.Sprintf("%d selected · %s allocated", selCount, report.HumanBytes(selBytes))))
	if m.status != "" {
		out.WriteString("\n" + dimStyle.Render(m.status))
	}
	out.WriteString("\n")
	out.WriteString(dimStyle.Render(wrap(report.ReclaimNote, m.innerWidth())))
	out.WriteString("\n")
	out.WriteString(dimStyle.Render(m.listFooter()))
	return out.String()
}

func (m Model) entriesView() string {
	entries := m.entries()
	if len(entries) == 0 {
		return dimStyle.Render(fmt.Sprintf("nothing at or above %s within depth %d",
			report.HumanBytes(m.opts.MinSize), m.opts.Depth))
	}
	var b strings.Builder
	b.WriteString(dimStyle.Render(fmt.Sprintf("  %11s %11s  %-11s %s", "ALLOCATED", "LOGICAL", "CLASS", "PATH")))
	b.WriteString("\n")

	height := m.listHeight()
	end := min(len(entries), m.offset+height)
	for i := m.offset; i < end; i++ {
		e := entries[i]
		box := " "
		if m.eligible(e) {
			if m.selected[e.Path] {
				box = "x"
			} else {
				box = "·"
			}
		}
		line := fmt.Sprintf("[%s] %11s %11s  %-11s %s",
			box, report.HumanBytes(e.Allocated), report.HumanBytes(e.Logical), e.Class, e.Display)
		if e.Reason != "" {
			line += "  " + dimStyle.Render("("+e.Reason+")")
		}
		if i == m.cursor {
			line = selectedStyle.Render(truncate(line, m.innerWidth()))
		} else {
			line = truncate(line, m.innerWidth())
		}
		b.WriteString(line)
		b.WriteString("\n")
	}

	if len(entries) > height {
		b.WriteString(dimStyle.Render(fmt.Sprintf("  %d of %d paths, %d shown",
			m.cursor+1, len(entries), end-m.offset)))
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m Model) errorsView() string {
	b := m.bundle
	if b == nil || len(b.Errors) == 0 {
		return dimStyle.Render("no errors")
	}
	var out strings.Builder
	out.WriteString(dimStyle.Render(fmt.Sprintf("%d errors", b.TotalErrors)))
	out.WriteString("\n")
	height := m.listHeight()
	end := min(len(b.Errors), m.offset+height)
	for i := m.offset; i < end; i++ {
		e := b.Errors[i]
		line := truncate(fmt.Sprintf("%-11s %s  %s", e.Status, e.Display, e.Err), m.innerWidth())
		if i == m.cursor {
			line = selectedStyle.Render(line)
		}
		out.WriteString(line)
		out.WriteString("\n")
	}
	return strings.TrimRight(out.String(), "\n")
}

func (m Model) planView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("cleanup plan"))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render(fmt.Sprintf("%d targets · %s allocated",
		len(m.plan.Targets), report.HumanBytes(m.plan.Total))))
	b.WriteString("\n\n")

	height := max(3, m.height-12)
	for i, t := range m.plan.Targets {
		if i >= height {
			b.WriteString(dimStyle.Render(fmt.Sprintf("  … %d more", len(m.plan.Targets)-i)))
			b.WriteString("\n")
			break
		}
		line := fmt.Sprintf("  %11s  %-11s %s", report.HumanBytes(t.Allocated), t.Class, scan.DisplayPath(t.Path))
		b.WriteString(truncate(line, m.innerWidth()))
		b.WriteString("\n")
	}

	if len(m.plan.Skipped) > 0 {
		b.WriteString("\n")
		b.WriteString(dimStyle.Render("skipped:"))
		b.WriteString("\n")
		for i, s := range m.plan.Skipped {
			if i >= 4 {
				break
			}
			b.WriteString(truncate(dimStyle.Render("  "+scan.DisplayPath(s.Path)+" — "+s.Reason), m.innerWidth()))
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(dimStyle.Render(wrap("Allocated bytes, not a promise of freed space. The plan is re-checked when it runs.", m.innerWidth())))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("type yes and press enter to delete · esc cancels"))
	b.WriteString("\n")
	b.WriteString(warnStyle.Render("> " + m.confirm + "▌"))
	if m.status != "" {
		b.WriteString("\n" + dimStyle.Render(m.status))
	}
	return b.String()
}

func (m Model) applyingView() string {
	return titleStyle.Render("removing…") + "\n\n" +
		dimStyle.Render(fmt.Sprintf("%d targets · %s allocated", len(m.plan.Targets), report.HumanBytes(m.plan.Total))) +
		"\n\n" + dimStyle.Render("ctrl+c quits")
}

func (m Model) doneView() string {
	removed, failed := 0, 0
	for _, o := range m.outcomes {
		if o.Removed {
			removed++
		} else {
			failed++
		}
	}
	var b strings.Builder
	b.WriteString(titleStyle.Render("cleanup finished"))
	b.WriteString("\n")
	b.WriteString(warnStyle.Render(fmt.Sprintf("%d removed · %d failed · %s allocated removed",
		removed, failed, report.HumanBytes(m.freed))))
	b.WriteString("\n\n")
	b.WriteString(dimStyle.Render("Allocated bytes of the removed paths. Actual free space can differ (shared extents, snapshots, compression)."))
	b.WriteString("\n\n")

	height := max(3, m.height-12)
	for i, o := range m.outcomes {
		if i >= height {
			b.WriteString(dimStyle.Render(fmt.Sprintf("  … %d more", len(m.outcomes)-i)))
			b.WriteString("\n")
			break
		}
		mark, style := "✓", dimStyle
		if !o.Removed {
			mark = "✗"
			style = warnStyle
		}
		line := fmt.Sprintf("  %s %11s  %s", mark, report.HumanBytes(o.Allocated), scan.DisplayPath(o.Path))
		if o.Err != "" {
			line += " — " + o.Err
		}
		b.WriteString(style.Render(truncate(line, m.innerWidth())))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("r rescan · q quit"))
	return b.String()
}

func (m Model) selectionTotal() (int, int64) {
	var total int64
	count := 0
	for _, e := range m.entries() {
		if m.selected[e.Path] {
			count++
			total += e.Allocated
		}
	}
	return count, total
}

func (m Model) listFooter() string {
	keys := "↑↓ move · space select · a all · n none · x clean · q quit"
	if m.showErrors {
		keys = "↑↓ move · e candidates · q quit"
	}
	if m.bundle != nil && len(m.bundle.Errors) > 0 && !m.showErrors {
		keys += " · e errors"
	}
	if m.bundle != nil && len(m.bundle.Warnings) > 0 {
		keys += " · " + m.bundle.Warnings[0]
	}
	return keys
}

func (m Model) boxed(head, body string) string {
	return titleStyle.Render(head) + "\n\n" + body + "\n\n" + dimStyle.Render("q quits")
}

// innerWidth is the usable text width, or 0 before the first resize (in which
// case nothing is truncated or wrapped).
func (m Model) innerWidth() int {
	if m.width <= 0 {
		return 0
	}
	return max(20, m.width-2)
}

func (m Model) listHeight() int {
	return max(3, m.height-10)
}

func (m Model) rowCount() int {
	if m.bundle == nil {
		return 0
	}
	if m.showErrors {
		return len(m.bundle.Errors)
	}
	return len(m.entries())
}

func (m *Model) clamp() {
	n := m.rowCount()
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor > n-1 {
		m.cursor = max(0, n-1)
	}
	height := m.listHeight()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+height {
		m.offset = m.cursor - height + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

var (
	titleStyle    = lipgloss.NewStyle().Bold(true)
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	warnStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
	selectedStyle = lipgloss.NewStyle().Reverse(true)
)

func errorText(err error) string {
	if err == nil {
		return "unknown error"
	}
	return err.Error()
}

func truncate(s string, width int) string {
	if width <= 0 || lipgloss.Width(s) <= width {
		return s
	}
	runes := []rune(s)
	if len(runes) <= width {
		return s
	}
	return string(runes[:width-1]) + "…"
}

func wrap(s string, width int) string {
	if width <= 0 {
		return s
	}
	var out []string
	line := ""
	for _, word := range strings.Fields(s) {
		if line == "" {
			line = word
			continue
		}
		if len(line)+1+len(word) > width {
			out = append(out, line)
			line = word
			continue
		}
		line += " " + word
	}
	if line != "" {
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
