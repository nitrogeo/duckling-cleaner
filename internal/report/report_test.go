package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"duckling/internal/policy"
	"duckling/internal/scan"
)

func sample() *scan.Result {
	start := time.Now().Add(-2 * time.Second)
	return &scan.Result{
		Root:     "/tmp/fixture",
		Started:  start,
		Finished: start.Add(2 * time.Second),
		Options:  scan.Options{Root: "/tmp/fixture", Depth: 2, MinSize: 50 << 20, Top: 15},
		Entries: []scan.Entry{
			{
				Path: "/tmp/fixture/cache", Display: "/tmp/fixture/cache", Kind: "dir", Depth: 1,
				Logical: 1 << 20, Allocated: 2 << 20, Status: scan.StatusMeasured,
				Class: policy.ClassSafe, Reason: "test cache",
			},
		},
		Errors: []scan.Entry{
			{Path: "/tmp/fixture/locked", Display: "/tmp/fixture/locked", Status: scan.StatusUnreadable, Err: "permission denied"},
		},
		Files: 12, Dirs: 3, Logical: 1 << 20, Allocated: 2 << 20,
		Candidates: 1, TotalErrors: 1, ReclaimEstimate: 2 << 20,
	}
}

func TestTextCarriesTheDisclaimer(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteText(&buf, sample()); err != nil {
		t.Fatal(err)
	}
	out := buf.String()

	for _, want := range []string{
		"estimated reclaim (rough): 2.0 MiB",
		"Not a promise of freed space.",
		"test cache",
		"permission denied",
		"allocated = disk blocks",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n---\n%s", want, out)
		}
	}
	if strings.Contains(strings.ToLower(out), "safe reclaim") {
		t.Errorf("output still says safe reclaim:\n%s", out)
	}
}

func TestJSONShape(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteJSON(&buf, sample()); err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["version"] != float64(Version) {
		t.Errorf("version = %v, want %d", doc["version"], Version)
	}
	if doc["reclaim_is_estimate"] != true {
		t.Error("reclaim_is_estimate must be true")
	}
	if doc["size_kind"] != "allocated+logical" {
		t.Errorf("size_kind = %v", doc["size_kind"])
	}
	entries, ok := doc["entries"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("entries = %v", doc["entries"])
	}
	first := entries[0].(map[string]any)
	if first["logical_bytes"] != float64(1<<20) || first["allocated_bytes"] != float64(2<<20) {
		t.Errorf("entry sizes = %v", first)
	}
	if doc["reclaim_note"] == "" {
		t.Error("reclaim_note missing")
	}
}

func TestJSONEmptySlicesAreArrays(t *testing.T) {
	res := sample()
	res.Entries = nil
	res.Errors = nil
	var buf bytes.Buffer
	if err := WriteJSON(&buf, res); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"entries": []`) {
		t.Errorf("entries should be an empty array, got:\n%s", buf.String())
	}
}

func TestHumanBytes(t *testing.T) {
	cases := map[int64]string{
		0:       "0 B",
		512:     "512 B",
		4096:    "4.0 KiB",
		1 << 20: "1.0 MiB",
		3 << 30: "3.0 GiB",
	}
	for in, want := range cases {
		if got := HumanBytes(in); got != want {
			t.Errorf("HumanBytes(%d) = %q, want %q", in, got, want)
		}
	}
}
