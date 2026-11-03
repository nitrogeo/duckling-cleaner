package report

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"duckling/internal/scan"
)

// Version is the JSON schema version. Bump it when a field changes meaning.
const Version = 1

type jsonResult struct {
	Version  int    `json:"version"`
	Root     string `json:"root"`
	Resolved string `json:"root_resolved,omitempty"`
	Started  string `json:"started"`
	Finished string `json:"finished"`
	Duration string `json:"duration"`

	SizeKind string `json:"size_kind"`

	MinSizeBytes int64 `json:"min_size_bytes"`
	Depth        int   `json:"depth"`
	Top          int   `json:"top"`

	Totals jsonTotals `json:"totals"`

	Entries []scan.Entry `json:"entries"`
	Errors  []scan.Entry `json:"errors"`

	ErrorCount      int  `json:"error_count"`
	ErrorsTruncated bool `json:"errors_truncated"`

	CandidateCount int `json:"candidate_count"`

	ReclaimEstimate   int64  `json:"reclaim_estimate"`
	ReclaimIsEstimate bool   `json:"reclaim_is_estimate"`
	ReclaimNote       string `json:"reclaim_note"`

	DuplicateInodes int   `json:"duplicate_inodes"`
	DuplicateBytes  int64 `json:"duplicate_bytes"`

	Cancelled bool     `json:"cancelled"`
	Warnings  []string `json:"warnings,omitempty"`
}

type jsonTotals struct {
	Files     int   `json:"files"`
	Dirs      int   `json:"dirs"`
	Logical   int64 `json:"logical_bytes"`
	Allocated int64 `json:"allocated_bytes"`
}

// WriteJSON writes the stable machine-readable form. Ordering inside entries
// is fixed by the scan package, so two runs on unchanged data diff cleanly.
func WriteJSON(w io.Writer, res *scan.Result) error {
	if res == nil {
		return fmt.Errorf("no result")
	}
	out := jsonResult{
		Version:  Version,
		Root:     res.Root,
		Resolved: res.RootResolved,
		Started:  res.Started.Format(time.RFC3339Nano),
		Finished: res.Finished.Format(time.RFC3339Nano),
		Duration: res.Finished.Sub(res.Started).Round(time.Millisecond).String(),

		SizeKind: "allocated+logical",

		MinSizeBytes: res.Options.MinSize,
		Depth:        res.Options.Depth,
		Top:          res.Options.Top,

		Totals: jsonTotals{
			Files:     res.Files,
			Dirs:      res.Dirs,
			Logical:   res.Logical,
			Allocated: res.Allocated,
		},

		Entries: res.Entries,
		Errors:  res.Errors,

		ErrorCount:      res.TotalErrors,
		ErrorsTruncated: res.ErrorsTruncated,
		CandidateCount:  res.Candidates,

		ReclaimEstimate:   res.ReclaimEstimate,
		ReclaimIsEstimate: true,
		ReclaimNote:       ReclaimNote,

		DuplicateInodes: res.DuplicateInodes,
		DuplicateBytes:  res.DuplicateBytes,

		Cancelled: res.Cancelled,
		Warnings:  res.Warnings,
	}
	if out.Entries == nil {
		out.Entries = []scan.Entry{}
	}
	if out.Errors == nil {
		out.Errors = []scan.Entry{}
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
