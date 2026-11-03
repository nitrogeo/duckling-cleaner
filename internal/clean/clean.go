// Package clean turns selected paths into a reviewed plan and, only after an
// explicit confirmation, removes them.
//
// Every path is re-checked at apply time: it must sit strictly inside a
// configured root, it must still classify as safe or rebuildable, and it must
// not be a symlink. A policy class is never carried into execution as
// authority on its own.
package clean

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"duckling/internal/policy"
)

// Candidate is a path the user selected in the interface.
type Candidate struct {
	Path      string
	Allocated int64
	Class     policy.Class
	Reason    string
}

// Target is one path that survived planning.
type Target struct {
	Path      string       `json:"path"`
	Allocated int64        `json:"allocated_bytes"`
	Class     policy.Class `json:"class"`
	Reason    string       `json:"reason"`
}

// Skipped records a selection that was not allowed into the plan.
type Skipped struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Plan is the exact work the user is about to approve.
type Plan struct {
	Roots   []string  `json:"roots"`
	Targets []Target  `json:"targets"`
	Skipped []Skipped `json:"skipped,omitempty"`
	Total   int64     `json:"total_allocated_bytes"`
}

// Outcome is what happened to one target.
type Outcome struct {
	Path      string `json:"path"`
	Allocated int64  `json:"allocated_bytes"`
	Removed   bool   `json:"removed"`
	Err       string `json:"error,omitempty"`
}

// Build validates candidates against roots and the policy table, deduplicates
// nested selections (the shallowest path wins), and orders the result.
func Build(candidates []Candidate, roots []string, table *policy.Table) Plan {
	plan := Plan{Roots: cleanAll(roots)}

	for _, c := range candidates {
		p := filepath.Clean(c.Path)
		if p == "/" {
			plan.Skipped = append(plan.Skipped, Skipped{Path: p, Reason: "refusing the filesystem root"})
			continue
		}
		if !strictlyUnderAny(p, plan.Roots) {
			plan.Skipped = append(plan.Skipped, Skipped{Path: p, Reason: "outside the configured roots"})
			continue
		}
		class, reason := table.Classify(p)
		if class != policy.ClassSafe && class != policy.ClassRebuildable {
			plan.Skipped = append(plan.Skipped, Skipped{Path: p, Reason: "class " + string(class) + " is not cleanable"})
			continue
		}
		plan.Targets = append(plan.Targets, Target{
			Path:      p,
			Allocated: c.Allocated,
			Class:     class,
			Reason:    reason,
		})
	}

	plan.Targets = dropNested(plan.Targets)
	sort.Slice(plan.Targets, func(i, j int) bool {
		if plan.Targets[i].Allocated != plan.Targets[j].Allocated {
			return plan.Targets[i].Allocated > plan.Targets[j].Allocated
		}
		return plan.Targets[i].Path < plan.Targets[j].Path
	})
	for _, t := range plan.Targets {
		plan.Total += t.Allocated
	}
	return plan
}

// Apply executes a plan. It re-checks every target immediately before removal.
// A failure on one target does not stop the rest; each outcome is reported.
func Apply(plan Plan, roots []string, table *policy.Table) []Outcome {
	roots = cleanAll(roots)
	out := make([]Outcome, 0, len(plan.Targets))
	for _, t := range plan.Targets {
		o := Outcome{Path: t.Path, Allocated: t.Allocated}
		if err := recheck(t.Path, roots, table); err != nil {
			o.Err = err.Error()
			out = append(out, o)
			continue
		}
		if err := os.RemoveAll(t.Path); err != nil {
			o.Err = err.Error()
			out = append(out, o)
			continue
		}
		o.Removed = true
		out = append(out, o)
	}
	return out
}

// Freed sums the planned bytes of targets that were actually removed.
func Freed(outcomes []Outcome) int64 {
	var total int64
	for _, o := range outcomes {
		if o.Removed {
			total += o.Allocated
		}
	}
	return total
}

func recheck(path string, roots []string, table *policy.Table) error {
	p := filepath.Clean(path)
	if p == "/" {
		return errors.New("refusing the filesystem root")
	}
	if !strictlyUnderAny(p, roots) {
		return errors.New("outside the configured roots")
	}
	class, _ := table.Classify(p)
	if class != policy.ClassSafe && class != policy.ClassRebuildable {
		return errors.New("class is no longer cleanable: " + string(class))
	}
	info, err := os.Lstat(p)
	if err != nil {
		return fmt.Errorf("re-check: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("refusing to follow a symlink")
	}
	return nil
}

func cleanAll(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		clean := filepath.Clean(p)
		if clean == "/" {
			// A root of / would make every path "inside" a configured root.
			continue
		}
		out = append(out, clean)
	}
	return out
}

func strictlyUnderAny(p string, roots []string) bool {
	for _, r := range roots {
		if p != r && strings.HasPrefix(p, r+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func dropNested(targets []Target) []Target {
	depth := func(p string) int { return strings.Count(p, string(filepath.Separator)) }
	sort.SliceStable(targets, func(i, j int) bool {
		if depth(targets[i].Path) != depth(targets[j].Path) {
			return depth(targets[i].Path) < depth(targets[j].Path)
		}
		return targets[i].Path < targets[j].Path
	})
	kept := make([]Target, 0, len(targets))
	for _, t := range targets {
		nested := false
		for _, k := range kept {
			if strings.HasPrefix(t.Path, k.Path+string(filepath.Separator)) {
				nested = true
				break
			}
		}
		if !nested {
			kept = append(kept, t)
		}
	}
	return kept
}
