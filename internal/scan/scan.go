// Package scan walks one root and measures what is under it.
//
// It is read-only by construction: nothing here opens a file for writing, and
// the package does not import os/exec. Sizes are reported, never acted on.
package scan

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"duckling/internal/policy"
)

const defaultMaxErrors = 500

// Status describes how much is known about an entry.
type Status string

const (
	StatusMeasured   Status = "measured"
	StatusUnreadable Status = "unreadable"
	StatusMissing    Status = "missing"
	StatusSymlink    Status = "symlink"
)

// Options controls a scan. Root is required and there is no default.
type Options struct {
	Root      string `json:"root"`
	Depth     int    `json:"depth"`                // report directories 1..Depth below root; -1 = unlimited
	MinSize   int64  `json:"min_size_bytes"`       // hide entries smaller than this in both metrics
	Top       int    `json:"top"`                  // 0 = no limit
	MaxErrors int    `json:"max_errors,omitempty"` // 0 = default cap
}

// Entry is one measured path.
type Entry struct {
	Path      string       `json:"path"`
	Display   string       `json:"display_path"`
	Kind      string       `json:"kind"`
	Depth     int          `json:"depth"`
	Logical   int64        `json:"logical_bytes"`
	Allocated int64        `json:"allocated_bytes"`
	Status    Status       `json:"status"`
	Class     policy.Class `json:"class"`
	Reason    string       `json:"reason,omitempty"`
	Err       string       `json:"error,omitempty"`
}

// Result is everything one scan produced.
type Result struct {
	Root         string    `json:"root"`
	RootResolved string    `json:"root_resolved,omitempty"`
	Started      time.Time `json:"started"`
	Finished     time.Time `json:"finished"`
	Options      Options   `json:"options"`

	Entries []Entry `json:"entries"`
	Errors  []Entry `json:"errors"`

	Files     int   `json:"files"`
	Dirs      int   `json:"dirs"`
	Logical   int64 `json:"logical_bytes"`
	Allocated int64 `json:"allocated_bytes"`

	DuplicateInodes int   `json:"duplicate_inodes"`
	DuplicateBytes  int64 `json:"duplicate_bytes"`

	Candidates      int  `json:"candidate_count"`
	TotalErrors     int  `json:"error_count"`
	ErrorsTruncated bool `json:"errors_truncated"`

	ReclaimEstimate int64 `json:"reclaim_estimate"`

	Cancelled bool     `json:"cancelled"`
	Warnings  []string `json:"warnings,omitempty"`
}

type dirAgg struct {
	logical   int64
	allocated int64
	depth     int
}

// Walk scans opts.Root. A missing or non-directory root is an error; per-path
// problems are recorded in Result.Errors and do not stop the walk.
func Walk(ctx context.Context, opts Options, table *policy.Table) (*Result, error) {
	if opts.Root == "" {
		return nil, errors.New("scan root is required")
	}
	abs, err := filepath.Abs(opts.Root)
	if err != nil {
		return nil, fmt.Errorf("resolve root: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("scan root %s: %w", abs, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("scan root %s is not a directory", abs)
	}
	if opts.Depth == 0 {
		opts.Depth = 2
	}
	if opts.MinSize < 0 {
		opts.MinSize = 0
	}
	maxErrors := opts.MaxErrors
	if maxErrors <= 0 {
		maxErrors = defaultMaxErrors
	}

	res := &Result{Root: abs, Started: time.Now(), Options: opts}
	if resolved, evalErr := filepath.EvalSymlinks(abs); evalErr == nil && resolved != abs {
		res.RootResolved = resolved
		res.Warnings = append(res.Warnings,
			fmt.Sprintf("root is a symlink or contains one; resolved to %s", resolved))
	}

	dirs := make(map[string]*dirAgg)
	seen := make(map[inodeKey]struct{})
	sep := string(filepath.Separator)

	walkErr := filepath.WalkDir(abs, func(p string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		rel, relErr := filepath.Rel(abs, p)
		depth := 0
		if relErr == nil && rel != "." && rel != "" {
			depth = strings.Count(rel, sep) + 1
		}

		if walkErr != nil {
			e := Entry{
				Path:    p,
				Display: DisplayPath(p),
				Kind:    kindOf(d),
				Depth:   depth,
				Status:  statusOf(walkErr),
				Err:     errText(walkErr),
			}
			res.addError(e, maxErrors)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}

		if d.Type()&fs.ModeSymlink != 0 {
			res.addError(Entry{
				Path:    p,
				Display: DisplayPath(p),
				Kind:    "symlink",
				Depth:   depth,
				Status:  StatusSymlink,
				Err:     "not followed",
			}, maxErrors)
			return nil
		}

		if d.IsDir() {
			if depth > 0 {
				res.Dirs++
			}
			dirs[p] = &dirAgg{depth: depth}
			return nil
		}

		fi, infoErr := d.Info()
		if infoErr != nil {
			res.addError(Entry{
				Path:    p,
				Display: DisplayPath(p),
				Kind:    "file",
				Depth:   depth,
				Status:  statusOf(infoErr),
				Err:     errText(infoErr),
			}, maxErrors)
			return nil
		}

		res.Files++
		logical := fi.Size()
		allocated, nlink, key := statOf(fi)
		if nlink > 1 && key.ok {
			if _, dup := seen[key]; dup {
				res.DuplicateInodes++
				res.DuplicateBytes += logical
				res.Files--
				return nil
			}
			seen[key] = struct{}{}
		}

		res.Logical += logical
		res.Allocated += allocated
		addToAncestors(dirs, p, abs, logical, allocated)
		return nil
	})

	if walkErr != nil {
		if errors.Is(walkErr, context.Canceled) || errors.Is(walkErr, context.DeadlineExceeded) {
			res.Cancelled = true
		} else {
			res.Finished = time.Now()
			return res, walkErr
		}
	}
	res.Finished = time.Now()

	entries := make([]Entry, 0, len(dirs))
	for p, a := range dirs {
		if p == abs {
			continue
		}
		if opts.Depth > 0 && a.depth > opts.Depth {
			continue
		}
		if a.allocated < opts.MinSize && a.logical < opts.MinSize {
			continue
		}
		class, reason := table.Classify(p)
		entries = append(entries, Entry{
			Path:      p,
			Display:   DisplayPath(p),
			Kind:      "dir",
			Depth:     a.depth,
			Logical:   a.logical,
			Allocated: a.allocated,
			Status:    StatusMeasured,
			Class:     class,
			Reason:    reason,
		})
	}
	sortEntries(entries)

	res.Candidates = len(entries)
	if opts.Top > 0 && len(entries) > opts.Top {
		entries = entries[:opts.Top]
	}
	res.Entries = entries
	res.ReclaimEstimate = reclaim(dirs, abs, table)
	return res, nil
}

func addToAncestors(dirs map[string]*dirAgg, p, root string, logical, allocated int64) {
	for dir := filepath.Dir(p); dir != root; dir = filepath.Dir(dir) {
		if a, ok := dirs[dir]; ok {
			a.logical += logical
			a.allocated += allocated
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	if a, ok := dirs[root]; ok {
		a.logical += logical
		a.allocated += allocated
	}
}

func sortEntries(entries []Entry) {
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Allocated != entries[j].Allocated {
			return entries[i].Allocated > entries[j].Allocated
		}
		if entries[i].Logical != entries[j].Logical {
			return entries[i].Logical > entries[j].Logical
		}
		return entries[i].Path < entries[j].Path
	})
}

// reclaim reproduces the Bash estimate on purpose: sum the allocated bytes of
// safe + rebuildable paths. It counts a nested match only once (the shallowest
// path wins), which the Bash watchlist got by using a fixed list of targets.
// It is still an estimate: shared extents, compression, snapshots, and hardlinks
// outside the scan are not accounted for.
func reclaim(dirs map[string]*dirAgg, root string, table *policy.Table) int64 {
	type item struct {
		path  string
		depth int
		bytes int64
	}
	items := make([]item, 0, len(dirs))
	for p, a := range dirs {
		if p == root {
			continue
		}
		class, _ := table.Classify(p)
		if class != policy.ClassSafe && class != policy.ClassRebuildable {
			continue
		}
		items = append(items, item{path: p, depth: a.depth, bytes: a.allocated})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].depth != items[j].depth {
			return items[i].depth < items[j].depth
		}
		return items[i].path < items[j].path
	})

	var total int64
	counted := make([]string, 0, len(items))
	for _, it := range items {
		skip := false
		for _, c := range counted {
			if it.path == c || strings.HasPrefix(it.path, c+string(filepath.Separator)) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		counted = append(counted, it.path)
		total += it.bytes
	}
	return total
}

func (r *Result) addError(e Entry, max int) {
	r.TotalErrors++
	if len(r.Errors) < max {
		r.Errors = append(r.Errors, e)
		return
	}
	r.ErrorsTruncated = true
}

func kindOf(d fs.DirEntry) string {
	if d == nil {
		return "unknown"
	}
	if d.IsDir() {
		return "dir"
	}
	return "file"
}

func statusOf(err error) Status {
	if errors.Is(err, fs.ErrNotExist) || os.IsNotExist(err) {
		return StatusMissing
	}
	return StatusUnreadable
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}
