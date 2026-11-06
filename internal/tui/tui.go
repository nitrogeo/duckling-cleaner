// Package tui is the interactive Duckling interface.
//
// It scans the roots from the config file, lets the user select cleanable
// paths, shows an exact plan, and only then removes anything. All measurement
// lives in internal/scan, classification in internal/policy, and execution in
// internal/clean; this package owns presentation and key handling.
package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"duckling/internal/clean"
	"duckling/internal/config"
	"duckling/internal/policy"
	"duckling/internal/recipe"
	"duckling/internal/report"
	"duckling/internal/scan"
)

type mode int

const (
	modeMenu mode = iota
	modeScanning
	modeList
	modePlan
	modeApplying
	modeDone
	modeFailed

	modeCommands
	modeCommandPlan
	modeCommandRunning
	modeCommandDone
	modeSudo
)

type scanDoneMsg struct {
	bundle *scan.Bundle
	asRoot bool
	err    error
}

type appliedMsg struct {
	outcomes []clean.Outcome
}

type sudoMsg struct {
	err error
}

type checkMsg struct {
	name string
	res  recipe.Result
	err  error
}

type commandMsg struct {
	name string
	res  recipe.Result
	err  error
}

type measuredMsg struct {
	name    string
	entries []scan.Entry
}

// Deps is everything the interface needs, assembled by the command.
type Deps struct {
	Opts       scan.Options
	Roots      []string
	Table      *policy.Table
	Config     config.Config
	ConfigPath string
	Home       string
	Exe        string
	Sudo       *recipe.Sudo
}

// Model is the whole TUI state.
type Model struct {
	ctx    context.Context
	cancel context.CancelFunc

	opts       scan.Options
	roots      []string
	table      *policy.Table
	cfg        config.Config
	configPath string
	home       string
	exe        string
	sudo       *recipe.Sudo

	width  int
	height int
	ready  bool

	mode    mode
	bundle  *scan.Bundle
	asRoot  bool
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

	// commands screen
	cmdCursor  int
	cmdOffset  int
	cmdChosen  map[string]bool
	cmdChecks  map[string]recipe.Result
	cmdCheckOK map[string]bool
	cmdSizes   map[string][]scan.Entry
	running    string
	done       map[string]bool
	lastName   string
	lastRun    recipe.Result
	lastRunErr error

	// sudo prompt
	pw     *secret
	pwLen  int
	pwMany bool
}

// secret keeps the typed password behind a pointer so copying the model (which
// Bubble Tea does on every message) does not copy the bytes around, and so no
// view can print them by accident.
type secret struct{ b []byte }

// New builds a model on the main menu. It does not scan: scanning is a choice.
func New(ctx context.Context, cancel context.CancelFunc, d Deps) Model {
	chosen := map[string]bool{}
	for _, c := range d.Config.Commands {
		chosen[c.Name] = true
	}
	return Model{
		ctx:        ctx,
		cancel:     cancel,
		opts:       d.Opts,
		roots:      d.Roots,
		table:      d.Table,
		cfg:        d.Config,
		configPath: d.ConfigPath,
		home:       d.Home,
		exe:        d.Exe,
		sudo:       d.Sudo,
		mode:       modeMenu,
		selected:   map[string]bool{},
		cmdChosen:  chosen,
		cmdChecks:  map[string]recipe.Result{},
		cmdCheckOK: map[string]bool{},
		cmdSizes:   map[string][]scan.Entry{},
		done:       map[string]bool{},
		started:    time.Now(),
	}
}

// Run starts the terminal program. It returns when the user quits.
func Run(ctx context.Context, d Deps) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	if d.Sudo == nil {
		d.Sudo = &recipe.Sudo{}
	}
	p := tea.NewProgram(New(ctx, cancel, d), tea.WithAltScreen())
	_, err := p.Run()
	cancel()
	return err
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) scanCmd() tea.Cmd {
	opts, roots, table := m.opts, m.roots, m.table
	asRoot := m.sudo.Unlocked()
	exe, home, sudo := m.exe, m.home, m.sudo
	return func() tea.Msg {
		if asRoot {
			b, err := recipe.ScanAsRoot(m.ctx, sudo, exe, home, opts, roots)
			return scanDoneMsg{bundle: b, asRoot: true, err: err}
		}
		b, err := scan.WalkRoots(m.ctx, opts, roots, table)
		return scanDoneMsg{bundle: b, err: err}
	}
}

func (m Model) measureCmd() tea.Cmd {
	var names []string
	for _, c := range m.cfg.Commands {
		if len(c.Measure) > 0 {
			names = append(names, c.Name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	cmds := m.cfg.Commands
	opts := m.opts
	return func() tea.Msg {
		var batch []tea.Msg
		for _, c := range cmds {
			if len(c.Measure) == 0 {
				continue
			}
			entries, _ := recipe.Measure(m.ctx, c, opts)
			batch = append(batch, measuredMsg{name: c.Name, entries: entries})
		}
		if len(batch) == 0 {
			return nil
		}
		return batch[0]
	}
}

func (m Model) sudoCmd(password []byte) tea.Cmd {
	sudo := m.sudo
	return func() tea.Msg {
		return sudoMsg{err: sudo.Unlock(m.ctx, password)}
	}
}

func (m Model) checkCmd(c config.Command) tea.Cmd {
	return func() tea.Msg {
		res, err := recipe.Check(m.ctx, c)
		return checkMsg{name: c.Name, res: res, err: err}
	}
}

func (m Model) runCmd(c config.Command) tea.Cmd {
	sudo := m.sudo
	return func() tea.Msg {
		var res recipe.Result
		var err error
		if c.NeedsRoot {
			if sudo.Unlocked() {
				res, err = recipe.RunAsRoot(m.ctx, c.Run, sudo)
			} else {
				err = errors.New("needs root: unlock first with u on the menu, then run " +
					recipe.CommandLine(c.Run) + " yourself")
			}
		} else {
			res, err = recipe.Run(m.ctx, c, sudo)
		}
		return commandMsg{name: c.Name, res: res, err: err}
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
		m.asRoot = msg.asRoot
		m.selected = map[string]bool{}
		if msg.err != nil {
			m.mode = modeFailed
		} else {
			m.mode = modeList
		}
		m.cursor, m.offset = 0, 0
		m.clamp()
		return m, nil

	case sudoMsg:
		m.pw = nil
		m.pwLen = 0
		if msg.err != nil {
			m.mode = modeSudo
			m.status = msg.err.Error()
			return m, nil
		}
		m.mode = modeMenu
		m.status = "root unlocked: scans read everything, and root-only recipes can run"
		return m, nil

	case measuredMsg:
		m.cmdSizes[msg.name] = msg.entries
		return m, nil

	case checkMsg:
		m.cmdChecks[msg.name] = msg.res
		m.cmdCheckOK[msg.name] = msg.err == nil && msg.res.OK()
		return m, nil

	case commandMsg:
		m.done[msg.name] = true
		m.lastName = msg.name
		m.running = ""
		m.lastRun = msg.res
		m.lastRunErr = msg.err
		m.mode = modeCommandDone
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
	case modeMenu:
		switch msg.String() {
		case "q":
			m.cancel()
			return m, tea.Quit
		case "enter", "1", "s":
			m.mode = modeScanning
			m.started = time.Now()
			m.status = ""
			return m, m.scanCmd()
		case "2", "c":
			m.mode = modeCommands
			m.cmdCursor, m.cmdOffset = 0, 0
			m.status = ""
			return m, m.measureCmd()
		case "3":
			m.status = ""
			m.mode = modeMenu
			return m, nil
		case "u":
			m.mode = modeSudo
			m.pw = &secret{}
			m.pwLen = 0
			m.status = ""
			return m, nil
		}
		return m, nil

	case modeSudo:
		switch msg.Type {
		case tea.KeyEsc:
			m.pw, m.pwLen = nil, 0
			m.mode = modeMenu
			m.status = ""
			return m, nil
		case tea.KeyBackspace:
			if m.pw != nil && len(m.pw.b) > 0 {
				m.pw.b = m.pw.b[:len(m.pw.b)-1]
				m.pwLen--
			}
			return m, nil
		case tea.KeyEnter:
			if m.pw == nil || len(m.pw.b) == 0 {
				m.status = "password is empty"
				return m, nil
			}
			pw := m.pw.b
			m.pw, m.pwLen = nil, 0
			m.mode = modeSudo
			m.status = "checking…"
			return m, m.sudoCmd(pw)
		case tea.KeyRunes:
			if m.pw != nil && len(m.pw.b) < 256 {
				m.pw.b = append(m.pw.b, []byte(string(msg.Runes))...)
				m.pwLen = len(m.pw.b)
			}
			return m, nil
		}
		return m, nil

	case modeCommands:
		cmds := m.cfg.Commands
		switch msg.String() {
		case "q", "esc":
			m.mode = modeMenu
			m.status = ""
			return m, nil
		case "up", "k":
			m.cmdCursor--
		case "down", "j":
			m.cmdCursor++
		case " ":
			if m.cmdCursor >= 0 && m.cmdCursor < len(cmds) {
				name := cmds[m.cmdCursor].Name
				m.cmdChosen[name] = !m.cmdChosen[name]
			}
		case "c":
			if m.cmdCursor >= 0 && m.cmdCursor < len(cmds) {
				c := cmds[m.cmdCursor]
				if len(c.Check) == 0 {
					m.status = "no check step for " + c.Name
					break
				}
				m.status = "running check…"
				return m, m.checkCmd(c)
			}
		case "x":
			n := 0
			for _, c := range cmds {
				if m.cmdChosen[c.Name] && len(c.Run) > 0 && !c.Disabled {
					n++
				}
			}
			if n == 0 {
				m.status = "nothing selected"
				break
			}
			m.mode = modeCommandPlan
			m.confirm = ""
			m.done = map[string]bool{}
			m.status = ""
			return m, nil
		case "u":
			m.mode = modeSudo
			m.pw = &secret{}
			m.pwLen = 0
			m.status = ""
			return m, nil
		case "r":
			return m, m.measureCmd()
		}
		m.clampCommands()
		return m, nil

	case modeCommandPlan:
		switch msg.Type {
		case tea.KeyEsc:
			m.mode = modeCommands
			m.confirm = ""
			m.status = ""
			return m, nil
		case tea.KeyBackspace:
			if len(m.confirm) > 0 {
				m.confirm = m.confirm[:len(m.confirm)-1]
			}
			return m, nil
		case tea.KeyEnter:
			if m.confirm != "yes" {
				m.status = "type yes, then press enter"
				return m, nil
			}
			next, cmd := m.nextCommand()
			if cmd == nil {
				m.status = "nothing left to run"
				m.mode = modeCommands
				return m, nil
			}
			m.running = next
			m.mode = modeCommandRunning
			return m, cmd
		case tea.KeyRunes:
			if len(m.confirm) < 12 {
				m.confirm += string(msg.Runes)
			}
			return m, nil
		}
		return m, nil

	case modeCommandRunning:
		return m, nil

	case modeCommandDone:
		switch msg.String() {
		case "q", "esc", "enter":
			m.mode = modeCommands
			m.status = ""
			return m, nil
		}
		return m, nil

	case modeScanning, modeApplying:
		if msg.String() == "q" {
			m.cancel()
			return m, tea.Quit
		}
		return m, nil

	case modeFailed:
		if msg.String() == "q" || msg.String() == "esc" {
			m.mode = modeMenu
			m.status = ""
			return m, nil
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
			m.mode = modeMenu
			m.outcomes = nil
			m.freed = 0
			m.status = ""
			return m, nil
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
			m.mode = modeMenu
			m.selected = map[string]bool{}
			m.status = ""
			return m, nil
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
	case modeMenu:
		return m.menuView()
	case modeCommands:
		return m.commandsView()
	case modeCommandPlan:
		return m.commandPlanView()
	case modeCommandRunning:
		return m.commandRunningView()
	case modeCommandDone:
		return m.commandDoneView()
	case modeSudo:
		return m.sudoView()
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

func (m Model) menuView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("duckling"))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("scan first, then choose what goes"))
	b.WriteString("\n\n")

	rootWord := "roots"
	if len(m.roots) == 1 {
		rootWord = "root"
	}
	b.WriteString(dimStyle.Render(fmt.Sprintf("%d %s · depth %d · min %s · %s",
		len(m.roots), rootWord, m.opts.Depth, report.HumanBytes(m.opts.MinSize),
		scan.DisplayPath(m.configPath))))
	b.WriteString("\n")
	for _, r := range m.roots {
		b.WriteString(dimStyle.Render("  " + scan.DisplayPath(r)))
		b.WriteString("\n")
	}
	b.WriteString("\n")

	items := []string{
		"  1  scan & clean       " + dimStyle.Render("measure, select, remove"),
		"  2  cleanup commands   " + dimStyle.Render(fmt.Sprintf("%d configured", len(m.cfg.Commands))),
		"  u  unlock root        " + m.rootState(),
		"  q  quit",
	}
	for _, it := range items {
		b.WriteString(it)
		b.WriteString("\n")
	}
	if m.status != "" {
		b.WriteString("\n" + warnStyle.Render(m.status))
	}
	return b.String()
}

func (m Model) rootState() string {
	if m.sudo.Unlocked() {
		return warnStyle.Render("unlocked — scans read everything")
	}
	if r := m.sudo.Reason(); r != "" {
		return dimStyle.Render("locked (" + r + ")")
	}
	return dimStyle.Render("locked")
}

func (m Model) sudoView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("unlock root"))
	b.WriteString("\n\n")
	b.WriteString(dimStyle.Render(wrap(
		"The password goes to `sudo -S -v` once and is wiped. Every later command uses sudo's own timestamp via `sudo -n`. Nothing is stored, logged, or written to the config.", m.innerWidth())))
	b.WriteString("\n\n")
	mask := strings.Repeat("•", m.pwLen)
	b.WriteString(warnStyle.Render("password: " + mask + "▌"))
	if m.status != "" {
		b.WriteString("\n\n" + warnStyle.Render(m.status))
	}
	b.WriteString("\n\n")
	b.WriteString(dimStyle.Render("enter confirms · esc cancels"))
	return b.String()
}

func (m Model) commandsView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("cleanup commands"))
	b.WriteString("  ")
	b.WriteString(dimStyle.Render("space select · c check · x run · u unlock root · esc menu"))
	b.WriteString("\n\n")

	cmds := m.cfg.Commands
	if len(cmds) == 0 {
		return b.String() + dimStyle.Render("no commands in "+scan.DisplayPath(m.configPath))
	}

	height := m.listHeight()
	end := min(len(cmds), m.cmdOffset+height)
	for i := m.cmdOffset; i < end; i++ {
		c := cmds[i]
		box := " "
		if m.cmdChosen[c.Name] {
			box = "x"
		}
		size := ""
		for _, e := range m.cmdSizes[c.Name] {
			size += report.HumanBytes(e.Allocated) + " "
		}
		line := fmt.Sprintf("[%s] %-22s %10s ", box, truncate(c.Name, 22), strings.TrimSpace(size))
		flags := ""
		if c.NeedsRoot {
			flags += "root "
		}
		if missing := recipe.Missing(c); len(missing) > 0 {
			flags += "missing:" + strings.Join(missing, ",") + " "
		}
		if c.Disabled {
			flags += "disabled "
		}
		if m.cmdCheckOK[c.Name] {
			flags += "checked "
		}
		line += dimStyle.Render(flags)
		if i == m.cmdCursor {
			line = selectedStyle.Render(truncate(line, m.innerWidth()))
		} else {
			line = truncate(line, m.innerWidth())
		}
		b.WriteString(line)
		b.WriteString("\n")
		if c.About != "" && i == m.cmdCursor {
			b.WriteString(dimStyle.Render(wrap("      "+c.About, m.innerWidth())))
			b.WriteString("\n")
			if len(c.Run) > 0 {
				b.WriteString(dimStyle.Render("      run: " + recipe.CommandLine(c.Run)))
				b.WriteString("\n")
			}
		}
		if res, ok := m.cmdChecks[c.Name]; ok {
			out := res.Output
			if out == "" {
				out = "(no output)"
			}
			lines := strings.Split(out, "\n")
			if len(lines) > 6 {
				lines = lines[:6]
			}
			for _, l := range lines {
				b.WriteString(dimStyle.Render("      │ " + truncate(l, max(10, m.innerWidth()-8))))
				b.WriteString("\n")
			}
		}
	}
	if m.status != "" {
		b.WriteString("\n" + warnStyle.Render(m.status))
	}
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("Measured with the same scanner as the scan screen. A check is read-only; a run needs the plan screen and a typed yes."))
	return b.String()
}

func (m Model) commandPlanView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("run cleanup commands"))
	b.WriteString("\n\n")
	opts := m.chosenCommands()
	if len(opts) == 0 {
		return b.String() + dimStyle.Render("nothing selected")
	}
	for _, c := range opts {
		state := ""
		if c.NeedsRoot {
			if m.sudo.Unlocked() {
				state = "via sudo -n"
			} else {
				state = warnStyle.Render("needs root — will be skipped")
			}
		}
		line := fmt.Sprintf("  %-24s %s", c.Name, state)
		b.WriteString(truncate(line, m.innerWidth()))
		b.WriteString("\n")
		b.WriteString(dimStyle.Render("      " + recipe.CommandLine(c.Run)))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(dimStyle.Render(wrap(
		"These run in order, one at a time. Nothing here can be undone. Output of each is shown when it finishes.", m.innerWidth())))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("type yes and press enter · esc cancels"))
	b.WriteString("\n")
	b.WriteString(warnStyle.Render("> " + m.confirm + "▌"))
	if m.status != "" {
		b.WriteString("\n" + dimStyle.Render(m.status))
	}
	return b.String()
}

func (m Model) commandRunningView() string {
	return titleStyle.Render("running") + "\n\n" +
		warnStyle.Render("  "+m.running) + "\n\n" +
		dimStyle.Render("waiting for it to exit · ctrl+c quits")
}

func (m Model) commandDoneView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("command finished"))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render(m.lastRunName()))
	b.WriteString("\n\n")
	if m.lastRunErr != nil {
		b.WriteString(warnStyle.Render("error: " + m.lastRunErr.Error()))
		b.WriteString("\n\n")
	}
	status := fmt.Sprintf("exit %d · %s", m.lastRun.ExitCode, m.lastRun.Duration.Round(10*time.Millisecond))
	b.WriteString(status)
	b.WriteString("\n\n")
	out := m.lastRun.Output
	if out == "" {
		out = "(no output)"
	}
	lines := strings.Split(out, "\n")
	height := max(3, m.height-12)
	for i, l := range lines {
		if i >= height {
			b.WriteString(dimStyle.Render(fmt.Sprintf("… %d more lines", len(lines)-i)))
			b.WriteString("\n")
			break
		}
		b.WriteString(truncate(l, m.innerWidth()))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("enter/esc back to the command list"))
	if left := m.remainingCommands(); len(left) > 0 {
		b.WriteString(dimStyle.Render(fmt.Sprintf(" · %d more selected: x from the list", len(left))))
	}
	return b.String()
}

func (m Model) lastRunName() string {
	if m.lastName != "" {
		return m.lastName
	}
	return m.running
}

func (m Model) chosenCommands() []config.Command {
	var out []config.Command
	for _, c := range m.cfg.Commands {
		if m.cmdChosen[c.Name] && len(c.Run) > 0 && !c.Disabled {
			out = append(out, c)
		}
	}
	return out
}

func (m Model) remainingCommands() []config.Command {
	var out []config.Command
	for _, c := range m.chosenCommands() {
		if !m.done[c.Name] {
			out = append(out, c)
		}
	}
	return out
}

// nextCommand picks the selected recipe that has not run yet, in config order.
func (m Model) nextCommand() (string, tea.Cmd) {
	for _, c := range m.chosenCommands() {
		if m.done[c.Name] {
			continue
		}
		return c.Name, m.runCmd(c)
	}
	return "", nil
}

func (m *Model) clampCommands() {
	n := len(m.cfg.Commands)
	if m.cmdCursor < 0 {
		m.cmdCursor = 0
	}
	if m.cmdCursor > n-1 {
		m.cmdCursor = max(0, n-1)
	}
	height := m.listHeight()
	if m.cmdCursor < m.cmdOffset {
		m.cmdOffset = m.cmdCursor
	}
	if m.cmdCursor >= m.cmdOffset+height {
		m.cmdOffset = m.cmdCursor - height + 1
	}
	if m.cmdOffset < 0 {
		m.cmdOffset = 0
	}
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
