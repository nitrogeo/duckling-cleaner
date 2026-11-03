//go:build linux

package scan

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"duckling/internal/policy"
)

func write(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func walk(t *testing.T, root string, opts Options) *Result {
	t.Helper()
	opts.Root = root
	res, err := Walk(context.Background(), opts, policy.New(nil))
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	return res
}

func allocatedOf(t *testing.T, path string) int64 {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		t.Skip("stat_t unavailable")
	}
	return int64(st.Blocks) * 512
}

func TestLogicalBytesAreExact(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "one.bin"), 8192)
	write(t, filepath.Join(root, "a", "two.bin"), 4096)
	write(t, filepath.Join(root, "b", "empty.txt"), 0)

	res := walk(t, root, Options{Depth: 2, MinSize: 0})
	if want := int64(8192 + 4096); res.Logical != want {
		t.Fatalf("logical = %d, want %d", res.Logical, want)
	}
	if res.Files != 3 {
		t.Fatalf("files = %d, want 3", res.Files)
	}

	wantAllocated := allocatedOf(t, filepath.Join(root, "a", "one.bin")) +
		allocatedOf(t, filepath.Join(root, "a", "two.bin")) +
		allocatedOf(t, filepath.Join(root, "b", "empty.txt"))
	if res.Allocated != wantAllocated {
		t.Fatalf("allocated = %d, want %d", res.Allocated, wantAllocated)
	}
}

func TestEmptyDirIsMeasuredZero(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	res := walk(t, root, Options{Depth: 1, MinSize: 0})
	if len(res.Entries) != 1 {
		t.Fatalf("entries = %d, want 1 (%+v)", len(res.Entries), res.Entries)
	}
	e := res.Entries[0]
	if e.Status != StatusMeasured {
		t.Fatalf("status = %q, want measured", e.Status)
	}
	if e.Logical != 0 || e.Allocated != 0 {
		t.Fatalf("empty dir sizes = %d/%d, want 0/0", e.Logical, e.Allocated)
	}
}

func TestEmptyDirIsNotAnError(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	res := walk(t, root, Options{Depth: 1, MinSize: 0})
	if res.TotalErrors != 0 {
		t.Fatalf("errors = %d, want 0: %+v", res.TotalErrors, res.Errors)
	}
}

func TestHardlinksCountedOnce(t *testing.T) {
	root := t.TempDir()
	one := filepath.Join(root, "hl", "one.bin")
	write(t, one, 65536)
	for _, name := range []string{"two.bin", "three.bin"} {
		if err := os.Link(one, filepath.Join(root, "hl", name)); err != nil {
			t.Skipf("hardlinks unsupported here: %v", err)
		}
	}
	res := walk(t, root, Options{Depth: 3, MinSize: 0})

	if res.Logical != 65536 {
		t.Fatalf("logical = %d, want 65536 (one copy)", res.Logical)
	}
	if res.DuplicateInodes != 2 {
		t.Fatalf("duplicate inodes = %d, want 2", res.DuplicateInodes)
	}
	if res.Files != 1 {
		t.Fatalf("files = %d, want 1 unique file", res.Files)
	}
}

func TestSymlinksAreRecordedNotFollowed(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	write(t, filepath.Join(outside, "big.bin"), 1<<20)
	write(t, filepath.Join(root, "real", "small.bin"), 1024)

	if err := os.Symlink(outside, filepath.Join(root, "link-out")); err != nil {
		t.Skipf("symlinks unsupported here: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "real", "small.bin"), filepath.Join(root, "link-in")); err != nil {
		t.Fatal(err)
	}

	res := walk(t, root, Options{Depth: 3, MinSize: 0})
	if res.Logical != 1024 {
		t.Fatalf("logical = %d, want 1024; a symlink was followed", res.Logical)
	}

	var symlinks int
	for _, e := range res.Errors {
		if e.Status == StatusSymlink {
			symlinks++
		}
	}
	if symlinks != 2 {
		t.Fatalf("symlink entries = %d, want 2: %+v", symlinks, res.Errors)
	}
}

func TestMissingRootIsAnError(t *testing.T) {
	_, err := Walk(context.Background(), Options{Root: filepath.Join(t.TempDir(), "nope")}, policy.New(nil))
	if err == nil {
		t.Fatal("expected an error for a missing root")
	}
}

func TestUnreadableDirIsReportedAndWalkContinues(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root: permission denial cannot be reproduced")
	}
	root := t.TempDir()
	blocked := filepath.Join(root, "blocked")
	if err := os.Mkdir(blocked, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(blocked, "hidden.bin"), 4096)
	write(t, filepath.Join(root, "visible.bin"), 4096)

	if err := os.Chmod(blocked, 0o000); err != nil {
		t.Skipf("chmod failed: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(blocked, 0o755) })

	res := walk(t, root, Options{Depth: 2, MinSize: 0})

	var found bool
	for _, e := range res.Errors {
		if e.Path == blocked && e.Status == StatusUnreadable {
			found = true
		}
	}
	if !found {
		t.Fatalf("unreadable dir not reported: %+v", res.Errors)
	}
	if res.Logical != 4096 {
		t.Fatalf("logical = %d, want 4096 from the readable file only", res.Logical)
	}
}

func TestSparseFileShowsAllocatedBelowLogical(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sparse"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(root, "sparse", "sparse.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(4 << 20); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	res := walk(t, root, Options{Depth: 1, MinSize: 0})
	if res.Logical != 4<<20 {
		t.Fatalf("logical = %d, want %d", res.Logical, 4<<20)
	}
	if res.Allocated >= res.Logical {
		t.Skipf("filesystem does not report sparse allocation (allocated=%d)", res.Allocated)
	}
	if len(res.Entries) != 1 || res.Entries[0].Allocated != res.Allocated {
		t.Fatalf("sparse dir entry does not carry the aggregate: %+v", res.Entries)
	}
}

func TestDepthAndTopAndOrdering(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "big", "x.bin"), 64*1024)
	write(t, filepath.Join(root, "mid", "y.bin"), 16*1024)
	write(t, filepath.Join(root, "small", "z.bin"), 1024)
	write(t, filepath.Join(root, "big", "deeper", "d.bin"), 4096)

	res := walk(t, root, Options{Depth: 1, MinSize: 0, Top: 0})
	for _, e := range res.Entries {
		if e.Depth != 1 {
			t.Fatalf("depth %d entry leaked past depth 1: %s", e.Depth, e.Path)
		}
	}
	if len(res.Entries) != 3 {
		t.Fatalf("entries = %d, want 3: %+v", len(res.Entries), res.Entries)
	}
	if got := []string{filepath.Base(res.Entries[0].Path), filepath.Base(res.Entries[1].Path), filepath.Base(res.Entries[2].Path)}; got[0] != "big" || got[1] != "mid" || got[2] != "small" {
		t.Fatalf("order = %v, want big, mid, small", got)
	}

	limited := walk(t, root, Options{Depth: 1, MinSize: 0, Top: 2})
	if len(limited.Entries) != 2 {
		t.Fatalf("top = %d entries, want 2", len(limited.Entries))
	}
	if limited.Candidates != 3 {
		t.Fatalf("candidates = %d, want 3", limited.Candidates)
	}
}

func TestMinSizeHidesSmallEntries(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "big", "x.bin"), 64*1024)
	write(t, filepath.Join(root, "small", "z.bin"), 1024)

	res := walk(t, root, Options{Depth: 1, MinSize: 32 * 1024})
	if len(res.Entries) != 1 || filepath.Base(res.Entries[0].Path) != "big" {
		t.Fatalf("entries = %+v, want only big", res.Entries)
	}
}

func TestCancellation(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 50; i++ {
		write(t, filepath.Join(root, "d", fmt.Sprintf("x-%d.bin", i)), 1024)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	res, err := Walk(ctx, Options{Root: root, Depth: 2, MinSize: 0}, policy.New(nil))
	if err != nil {
		t.Fatalf("cancelled walk returned an error: %v", err)
	}
	if !res.Cancelled {
		t.Fatal("result is not marked cancelled")
	}
}

func TestReclaimCountsNestedMatchOnce(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "cache", "a.bin"), 8192)
	write(t, filepath.Join(root, "cache", "nested", "b.bin"), 8192)
	write(t, filepath.Join(root, "other", "c.bin"), 8192)

	table := policy.New([]policy.Rule{
		{Path: filepath.Join(root, "cache"), Class: policy.ClassSafe, Reason: "test cache"},
	})
	res, err := Walk(context.Background(), Options{Root: root, Depth: 3, MinSize: 0}, table)
	if err != nil {
		t.Fatal(err)
	}

	want := allocatedOf(t, filepath.Join(root, "cache", "a.bin")) +
		allocatedOf(t, filepath.Join(root, "cache", "nested", "b.bin"))
	if res.ReclaimEstimate != want {
		t.Fatalf("reclaim = %d, want %d (counted once, not per nested match)", res.ReclaimEstimate, want)
	}
}

func TestScanWritesNothing(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "dir", "a.bin"), 4096)
	write(t, filepath.Join(root, "b.bin"), 2048)

	before := snapshot(t, root)
	_ = walk(t, root, Options{Depth: 3, MinSize: 0})
	after := snapshot(t, root)

	if len(before) != len(after) {
		t.Fatalf("tree changed size: %d -> %d", len(before), len(after))
	}
	for path, meta := range before {
		if after[path] != meta {
			t.Fatalf("%s changed during a read-only scan", path)
		}
	}
}

func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		out[p] = fmt.Sprintf("%s|%d", fi.ModTime(), fi.Size())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
