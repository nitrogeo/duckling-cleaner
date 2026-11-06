// Package recipe runs the cleanup commands from the config file.
//
// This is the only package that imports os/exec. Three rules keep it narrow:
//
//   - Every command is an argv slice, never a shell string. There is no `sh -c`
//     anywhere, so a pipe, a redirect, or $(...) cannot be expressed.
//   - Nothing runs until the caller has shown a plan and collected a typed
//     confirmation. This package has no timer and no background work.
//   - A recipe marked NeedsRoot is never executed. The caller prints the exact
//     command instead; duckling does not elevate itself.
//
// The root steps that a recipe may ask for run through sudo with a cached
// timestamp: the password is sent once to `sudo -S -v`, and every command after
// that uses `sudo -n`, so the password is never held for the length of a run.
package recipe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"duckling/internal/config"
	"duckling/internal/scan"
)

// Result is the output of one executed argv.
type Result struct {
	Command  []string
	Output   string
	ExitCode int
	Err      error
	Duration time.Duration
}

// OK reports whether the command ran and exited zero.
func (r Result) OK() bool { return r.Err == nil && r.ExitCode == 0 }

// String renders the argv the way the owner would type it.
func CommandLine(argv []string) string {
	parts := make([]string, len(argv))
	for i, a := range argv {
		if strings.ContainsAny(a, " \t\"'\\$") {
			parts[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
			continue
		}
		parts[i] = a
	}
	return strings.Join(parts, " ")
}

// Missing returns the executables a recipe needs that are not on PATH. It is a
// read-only check, so the interface can say "trash-empty is not installed"
// before offering to run it.
func Missing(c config.Command) []string {
	var missing []string
	for _, argv := range [][]string{c.Check, c.Run} {
		if len(argv) == 0 {
			continue
		}
		if _, err := exec.LookPath(argv[0]); err != nil {
			missing = append(missing, argv[0])
		}
	}
	return missing
}

// Check runs the read-only preview argv. Output is captured from both streams.
func Check(ctx context.Context, c config.Command) (Result, error) {
	if len(c.Check) == 0 {
		return Result{}, errors.New("recipe has no check step")
	}
	return exec1(ctx, c.Check, nil)
}

// Run executes the destructive argv. The caller owns the confirmation: this
// function does not ask, and must not be called from anywhere that has not
// already shown a plan.
func Run(ctx context.Context, c config.Command, sudo *Sudo) (Result, error) {
	if len(c.Run) == 0 {
		return Result{}, errors.New("recipe has no run step")
	}
	if c.NeedsRoot {
		return Result{}, errors.New("recipe needs root; duckling does not elevate: run " +
			CommandLine(c.Run) + " yourself")
	}
	return exec1(ctx, c.Run, nil)
}

// RunAsRoot executes the argv through sudo's non-interactive path, which only
// works while Unlock's timestamp is valid.
func RunAsRoot(ctx context.Context, argv []string, sudo *Sudo) (Result, error) {
	if sudo == nil || !sudo.Unlocked() {
		return Result{}, errors.New("root is locked: enter your sudo password first")
	}
	return exec1(ctx, append([]string{"sudo", "-n", "--"}, argv...), nil)
}

// Measure sizes the recipe's paths with the existing scanner, so no `du` is
// spawned and the numbers match the rest of the interface.
func Measure(ctx context.Context, c config.Command, opts scan.Options) ([]scan.Entry, error) {
	if len(c.Measure) == 0 {
		return nil, nil
	}
	var out []scan.Entry
	for _, p := range c.Measure {
		o := opts
		o.Root = p
		res, err := scan.Walk(ctx, o, nil)
		if err != nil {
			return out, err
		}
		out = append(out, scan.Entry{
			Path:      p,
			Display:   scan.DisplayPath(p),
			Kind:      "dir",
			Allocated: res.Allocated,
			Logical:   res.Logical,
			Status:    scan.StatusMeasured,
		})
	}
	return out, nil
}

func exec1(ctx context.Context, argv []string, stdin *strings.Reader) (Result, error) {
	start := time.Now()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	if stdin != nil {
		cmd.Stdin = stdin
	}
	combined, err := cmd.CombinedOutput()
	res := Result{
		Command:  argv,
		Output:   strings.TrimRight(string(combined), "\n"),
		Duration: time.Since(start),
	}
	if cmd.ProcessState != nil {
		res.ExitCode = cmd.ProcessState.ExitCode()
	}
	if err != nil {
		res.Err = err
	}
	return res, nil
}

// ScanAsRoot re-runs this same binary through `sudo -n` to read directories the
// user cannot, and decodes the bundle it prints. One code path measures both
// cases: the child uses the same scanner and the same policy table, with the
// user's home passed explicitly because sudo resets most of the environment.
func ScanAsRoot(ctx context.Context, sudo *Sudo, exe, home string, opts scan.Options, roots []string) (*scan.Bundle, error) {
	if sudo == nil || !sudo.Unlocked() {
		return nil, errors.New("root is locked: enter your sudo password first")
	}
	if exe == "" {
		return nil, errors.New("cannot locate the duckling executable for a root scan")
	}
	argv := []string{
		"sudo", "-n", "--", exe, "scan",
		"--bundle-json",
		"--roots", strings.Join(roots, ","),
		"--depth", strconv.Itoa(opts.Depth),
		"--min-size-bytes", strconv.FormatInt(opts.MinSize, 10),
		"--top", strconv.Itoa(opts.Top),
		"--home", home,
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := firstLine(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("root scan: %s", msg)
	}
	var b scan.Bundle
	if err := json.Unmarshal([]byte(stdout.String()), &b); err != nil {
		return nil, fmt.Errorf("root scan output: %w", err)
	}
	b.Warnings = append(b.Warnings, "measured as root")
	return &b, nil
}

// Sudo is the credential state for the root-only steps.
//
// The password is written once, to `sudo -S -v`, and zeroed immediately after.
// Nothing here stores it, prints it, or passes it on a command line.
type Sudo struct {
	unlocked bool
	reason   string
}

// Unlocked reports whether sudo's timestamp is currently usable.
func (s *Sudo) Unlocked() bool { return s != nil && s.unlocked }

// Reason is the last failure, for the interface.
func (s *Sudo) Reason() string {
	if s == nil {
		return ""
	}
	return s.reason
}

// Unlock validates the password against `sudo -S -v` and leaves sudo's own
// timestamp valid, so later commands can use `sudo -n`. The password bytes are
// zeroed before returning, on both paths.
func (s *Sudo) Unlock(ctx context.Context, password []byte) error {
	defer zero(password)
	if !available() {
		s.reason = "sudo is not installed"
		return errors.New(s.reason)
	}
	if len(password) == 0 {
		s.reason = "empty password"
		return errors.New(s.reason)
	}
	stdin := strings.NewReader(string(password) + "\n")
	res, err := exec1(ctx, []string{"sudo", "-S", "-v"}, stdin)
	if err != nil {
		s.reason = "sudo failed: " + err.Error()
		return errors.New(s.reason)
	}
	if !res.OK() {
		msg := firstLine(res.Output)
		if msg == "" {
			msg = fmt.Sprintf("sudo exited %d", res.ExitCode)
		}
		s.reason = msg
		return errors.New(msg)
	}
	s.unlocked = true
	s.reason = ""
	return nil
}

// Lock reports whether the timestamp is still valid by asking sudo itself,
// which costs nothing and never prompts.
func (s *Sudo) Lock(ctx context.Context) {
	if s == nil || !s.unlocked {
		return
	}
	res, err := exec1(ctx, []string{"sudo", "-n", "-v"}, nil)
	if err != nil || !res.OK() {
		s.unlocked = false
	}
}

// Forget marks root as locked in this process. It deliberately does not run
// `sudo -k`: the timestamp is the owner's, not duckling's, to expire.
func (s *Sudo) Forget() {
	if s != nil {
		s.unlocked = false
	}
}

func available() bool {
	_, err := exec.LookPath("sudo")
	return err == nil
}

func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}
