package scan

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"duckling/internal/policy"
)

// Bundle is the merged result of scanning several configured roots.
//
// Entries keep their root-relative depth and human display path, so the TUI can
// present one list without pretending the roots are a single tree.
type Bundle struct {
	Roots       []*Result
	Entries     []Entry
	Errors      []Entry
	TotalErrors int

	Started  time.Time
	Finished time.Time

	Files     int
	Dirs      int
	Logical   int64
	Allocated int64

	DuplicateInodes int

	Warnings []string

	ReclaimEstimate int64
	Cancelled       bool
}

// WalkRoots scans each root in order and merges the results. A root that is
// missing or not a directory is recorded as a warning and does not stop the
// other roots; only when every root fails is an error returned.
func WalkRoots(ctx context.Context, opts Options, roots []string, table *policy.Table) (*Bundle, error) {
	if len(roots) == 0 {
		return nil, fmt.Errorf("no scan roots configured")
	}
	b := &Bundle{Started: time.Now()}
	var firstErr error

	for _, root := range roots {
		if err := ctx.Err(); err != nil {
			b.Cancelled = true
			break
		}
		one := opts
		one.Root = root
		res, err := Walk(ctx, one, table)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			b.Warnings = append(b.Warnings, err.Error())
			continue
		}
		b.Roots = append(b.Roots, res)
		b.Entries = append(b.Entries, res.Entries...)
		b.Errors = append(b.Errors, res.Errors...)
		b.Files += res.Files
		b.Dirs += res.Dirs
		b.Logical += res.Logical
		b.Allocated += res.Allocated
		b.DuplicateInodes += res.DuplicateInodes
		b.TotalErrors += res.TotalErrors
		b.ReclaimEstimate += res.ReclaimEstimate
		b.Warnings = append(b.Warnings, res.Warnings...)
		if res.Cancelled {
			b.Cancelled = true
		}
	}

	b.Finished = time.Now()
	if len(b.Roots) == 0 {
		if firstErr == nil {
			firstErr = fmt.Errorf("no root could be scanned")
		}
		return nil, firstErr
	}

	sort.Slice(b.Entries, func(i, j int) bool {
		if b.Entries[i].Allocated != b.Entries[j].Allocated {
			return b.Entries[i].Allocated > b.Entries[j].Allocated
		}
		if b.Entries[i].Logical != b.Entries[j].Logical {
			return b.Entries[i].Logical > b.Entries[j].Logical
		}
		return b.Entries[i].Path < b.Entries[j].Path
	})

	b.Warnings = dedupeWarnings(b.Warnings)
	return b, nil
}

func dedupeWarnings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, w := range in {
		w = strings.TrimSpace(w)
		if w == "" || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}
