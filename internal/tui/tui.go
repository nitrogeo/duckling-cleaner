// Package tui renders one scan result in a terminal.
//
// It owns presentation only: scanning, measuring, and classification all happen
// in internal/scan and internal/policy. There is no selection-for-deletion and
// no execution in this package.
package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"duckling/internal/policy"
	"duckling/internal/report"
	"duckling/internal/scan"
)

type scanDoneMsg struct {
	res       *scan.Result
	err       error
	cancelled bool
}

// Model is the whole TUI state.
type Model struct {
	ctx    context.Context
	cancel context.CancelFunc

	opts  scan.Options
	table *policy.Table

	width  int
	height int
	ready  bool

	scanning bool
	res      *scan.Result
	err      error
	started  time.Time

	cursor     int
	offset     int
	showErrors bool
}

// New builds a model that scans opts when the program starts.
func New(ctx context.Context, cancel context.CancelFunc, opts scan.Options, table *policy.Table) Model {
	return Model{
		ctx:      ctx,
		cancel:   cancel,
		opts:     opts,
		table:    table,
		scanning: true,
		started:  time.Now(),
	}
}

// Run starts the terminal program. It returns when the user quits.
func Run(ctx context.Context, opts scan.Options, table *policy.Table) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	p := tea.NewProgram(New(ctx, cancel, opts, table), tea.WithAltScreen())
	_, err := p.Run()
	cancel()
	return err
}

func (m Model) Init() tea.Cmd {
	return func() tea.Msg {
		res, err := scan.Walk(m.ctx, m.opts, m.table)
		return scanDoneMsg{res: res, err: err, cancelled: res != nil && res.Cancelled}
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
		m.scanning = false
		m.res = msg.res
		m.err = msg.err
		m.clamp()
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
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
		case "e":
			if m.res != nil && len(m.res.Errors) > 0 {
				m.showErrors = !m.showErrors
				m.cursor = 0
			}
		}
		m.clamp()
		return m, nil
	}
	return m, nil
}

func (m Model) View() string {
	if !m.ready {
		return "starting…"
	}
	switch {
	case m.err != nil:
		return m.boxed("scan failed", m.err.Error())
	case m.scanning:
		return m.scanningView()
	case m.res == nil:
		return m.boxed("no result", "the scan returned nothing")
	}
	return m.resultView()
}

func (m Model) scanningView() string {
	lines := []string{
		titleStyle.Render("duckling — read-only scan"),
		dimStyle.Render("scanning " + scan.DisplayPath(m.opts.Root) + " …"),
		"",
		dimStyle.Render("ctrl+c cancels, q quits"),
	}
	return strings.Join(lines, "\n")
}

func (m Model) resultView() string {
	res := m.res
	var b strings.Builder

	b.WriteString(titleStyle.Render("duckling — read-only scan"))
	b.WriteString("\n")
	meta := fmt.Sprintf("%d files · %d dirs · %s · %s allocated · %s logical",
		res.Files, res.Dirs,
		res.Finished.Sub(res.Started).Round(10*time.Millisecond),
		report.HumanBytes(res.Allocated), report.HumanBytes(res.Logical))
	if res.DuplicateInodes > 0 {
		word := "inodes"
		if res.DuplicateInodes == 1 {
			word = "inode"
		}
		meta += fmt.Sprintf(" · %d hardlinked %s counted once", res.DuplicateInodes, word)
	}
	b.WriteString(dimStyle.Render(meta))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("root " + scan.DisplayPath(res.Root)))
	b.WriteString("\n\n")

	if m.showErrors {
		b.WriteString(m.errorsView())
	} else {
		b.WriteString(m.entriesView())
	}

	b.WriteString("\n\n")
	b.WriteString(warnStyle.Render("estimated reclaim (rough): " + report.HumanBytes(res.ReclaimEstimate)))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render(wrap(report.ReclaimNote, m.innerWidth())))
	b.WriteString("\n")

	if res.Cancelled {
		b.WriteString(dimStyle.Render("scan cancelled — partial results"))
		b.WriteString("\n")
	}
	b.WriteString(dimStyle.Render(m.footer()))
	return b.String()
}

func (m Model) entriesView() string {
	if len(m.res.Entries) == 0 {
		return dimStyle.Render(fmt.Sprintf("nothing at or above %s within depth %d",
			report.HumanBytes(m.res.Options.MinSize), m.res.Options.Depth))
	}
	var b strings.Builder
	b.WriteString(dimStyle.Render(fmt.Sprintf("%11s %11s  %-11s %s", "ALLOCATED", "LOGICAL", "CLASS", "PATH")))
	b.WriteString("\n")

	height := m.listHeight()
	end := min(len(m.res.Entries), m.offset+height)
	for i := m.offset; i < end; i++ {
		e := m.res.Entries[i]
		line := fmt.Sprintf("%11s %11s  %-11s %s",
			report.HumanBytes(e.Allocated), report.HumanBytes(e.Logical), e.Class, e.Display)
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

	if m.res.Candidates > len(m.res.Entries) {
		b.WriteString(dimStyle.Render(fmt.Sprintf("  %d of %d paths, top %d shown",
			len(m.res.Entries), m.res.Candidates, len(m.res.Entries))))
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m Model) errorsView() string {
	if len(m.res.Errors) == 0 {
		return dimStyle.Render("no errors")
	}
	var b strings.Builder
	b.WriteString(dimStyle.Render(fmt.Sprintf("%d errors", m.res.TotalErrors)))
	b.WriteString("\n")
	height := m.listHeight()
	end := min(len(m.res.Errors), m.offset+height)
	for i := m.offset; i < end; i++ {
		e := m.res.Errors[i]
		line := truncate(fmt.Sprintf("%-11s %s  %s", e.Status, e.Display, e.Err), m.innerWidth())
		if i == m.cursor {
			line = selectedStyle.Render(line)
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	if m.res.ErrorsTruncated {
		b.WriteString(dimStyle.Render(fmt.Sprintf("  %d of %d shown", len(m.res.Errors), m.res.TotalErrors)))
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m Model) footer() string {
	keys := "↑↓ move · e errors · q quit"
	if m.showErrors {
		keys = "↑↓ move · e candidates · q quit"
	}
	if m.res != nil && len(m.res.Errors) == 0 {
		keys = "↑↓ move · q quit"
	}
	if m.res != nil && len(m.res.Warnings) > 0 {
		keys += " · " + m.res.Warnings[0]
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
	return max(3, m.height-9)
}

func (m Model) rowCount() int {
	if m.res == nil {
		return 0
	}
	if m.showErrors {
		return len(m.res.Errors)
	}
	return len(m.res.Entries)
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
