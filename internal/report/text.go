package report

import (
	"fmt"
	"io"
	"time"

	"duckling/internal/scan"
)

// ReclaimNote is the disclaimer that must sit next to the estimate. It is a
// single string so text output, JSON, and the TUI cannot drift apart.
const ReclaimNote = "Sum of allocated bytes for safe + rebuildable paths, counting nested matches once. " +
	"May double-count shared or hardlinked data; ignores compression, snapshots, and overlay " +
	"filesystems. Not a promise of freed space."

// WriteText prints a human-readable scan report.
func WriteText(w io.Writer, res *scan.Result) error {
	if res == nil {
		return fmt.Errorf("no result")
	}
	bw := &errWriter{w: w}

	bw.printf("duckling — read-only scan\n")
	bw.printf("root:     %s\n", res.Root)
	if res.RootResolved != "" {
		bw.printf("resolved: %s\n", res.RootResolved)
	}
	bw.printf("elapsed:  %s · %s files · %s dirs\n",
		res.Finished.Sub(res.Started).Round(10*time.Millisecond),
		thousands(res.Files), thousands(res.Dirs))
	bw.printf("sizes:    allocated = disk blocks; logical = file length.\n")
	bw.printf("          Directory inode overhead is not counted. Neither number is a promise.\n")
	if res.DuplicateInodes > 0 {
		bw.printf("hardlinks: %s duplicate inodes not double-counted (%s)\n",
			thousands(res.DuplicateInodes), HumanBytes(res.DuplicateBytes))
	}
	for _, warn := range res.Warnings {
		bw.printf("warning:  %s\n", warn)
	}
	bw.printf("totals:   %s allocated · %s logical\n", HumanBytes(res.Allocated), HumanBytes(res.Logical))

	if len(res.Entries) == 0 {
		bw.printf("\nnothing at or above %s within depth %d\n", HumanBytes(res.Options.MinSize), res.Options.Depth)
	} else {
		bw.printf("\n%11s %11s  %-12s %s\n", "ALLOCATED", "LOGICAL", "CLASS", "PATH")
		for _, e := range res.Entries {
			bw.printf("%11s %11s  %-12s %s", HumanBytes(e.Allocated), HumanBytes(e.Logical), e.Class, e.Display)
			if e.Reason != "" {
				bw.printf("  (%s)", e.Reason)
			}
			bw.printf("\n")
		}
		if res.Candidates > len(res.Entries) {
			bw.printf("\n  showing %s of %s paths at depth <= %d, >= %s\n",
				thousands(len(res.Entries)), thousands(res.Candidates),
				res.Options.Depth, HumanBytes(res.Options.MinSize))
		}
	}

	bw.printf("\nestimated reclaim (rough): %s\n", HumanBytes(res.ReclaimEstimate))
	bw.printf("  %s\n", ReclaimNote)

	if len(res.Errors) > 0 {
		bw.printf("\n%s %s", thousands(res.TotalErrors), plural(res.TotalErrors, "error", "errors"))
		if res.ErrorsTruncated {
			bw.printf(" (%s shown)", thousands(len(res.Errors)))
		}
		bw.printf(":\n")
		for _, e := range res.Errors {
			bw.printf("  %-11s %s  %s\n", e.Status, e.Display, e.Err)
		}
	}
	if res.Cancelled {
		bw.printf("\nscan cancelled; partial results only\n")
	}
	return bw.err
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func thousands(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	pre := len(s) % 3
	if pre > 0 {
		out = append(out, s[:pre]...)
		if len(s) > pre {
			out = append(out, ',')
		}
	}
	for i := pre; i < len(s); i += 3 {
		out = append(out, s[i:i+3]...)
		if i+3 < len(s) {
			out = append(out, ',')
		}
	}
	return string(out)
}

type errWriter struct {
	w   io.Writer
	err error
}

func (e *errWriter) printf(format string, args ...any) {
	if e.err != nil {
		return
	}
	_, e.err = fmt.Fprintf(e.w, format, args...)
}
