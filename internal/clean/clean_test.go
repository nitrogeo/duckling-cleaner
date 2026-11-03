package clean

import (
	"os"
	"path/filepath"
	"testing"

	"duckling/internal/policy"
)

func table(root string) *policy.Table {
	return policy.New([]policy.Rule{
		{Path: filepath.Join(root, "cache"), Class: policy.ClassSafe, Reason: "test cache"},
		{Path: filepath.Join(root, "steam"), Class: policy.ClassRebuildable, Reason: "test steam"},
		{Path: filepath.Join(root, "docs"), Class: policy.ClassNever, Reason: "user data"},
	})
}

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"cache/nested", "steam", "docs"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "cache", "f.bin"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestBuildKeepsOnlyCleanablePathsInsideRoots(t *testing.T) {
	root := fixture(t)
	tbl := table(root)
	plan := Build([]Candidate{
		{Path: filepath.Join(root, "cache"), Allocated: 100},
		{Path: filepath.Join(root, "docs"), Allocated: 200},
		{Path: filepath.Join(root, "steam"), Allocated: 300},
		{Path: root, Allocated: 400},
		{Path: "/etc", Allocated: 500},
	}, []string{root}, tbl)

	if plan.Total != 400 {
		t.Fatalf("plan total = %d, want 400 (%+v)", plan.Total, plan.Targets)
	}
	if len(plan.Targets) != 2 {
		t.Fatalf("targets = %+v", plan.Targets)
	}
	if len(plan.Skipped) != 3 {
		t.Fatalf("skipped = %+v", plan.Skipped)
	}
}

func TestBuildDropsNestedSelection(t *testing.T) {
	root := fixture(t)
	tbl := table(root)
	plan := Build([]Candidate{
		{Path: filepath.Join(root, "cache", "nested"), Allocated: 10},
		{Path: filepath.Join(root, "cache"), Allocated: 100},
	}, []string{root}, tbl)

	if len(plan.Targets) != 1 || plan.Targets[0].Path != filepath.Join(root, "cache") {
		t.Fatalf("targets = %+v", plan.Targets)
	}
	if plan.Total != 100 {
		t.Fatalf("total = %d, want 100", plan.Total)
	}
}

func TestApplyRemovesTargetsAndReportsFailures(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission failures do not apply to root")
	}
	root := fixture(t)
	tbl := table(root)
	cache := filepath.Join(root, "cache")
	steam := filepath.Join(root, "steam")
	if err := os.WriteFile(filepath.Join(steam, "keep.bin"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	plan := Build([]Candidate{
		{Path: cache, Allocated: 100},
		{Path: steam, Allocated: 300},
	}, []string{root}, tbl)

	// Without write permission on the directory, its child cannot be removed.
	if err := os.Chmod(steam, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(steam, 0o755)

	out := Apply(plan, []string{root}, tbl)
	if len(out) != 2 {
		t.Fatalf("outcomes = %+v", out)
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatalf("cache still exists: %v", err)
	}
	if Freed(out) != 100 {
		t.Fatalf("freed = %d, want 100 (%+v)", Freed(out), out)
	}
	for _, o := range out {
		if o.Path == steam && o.Err == "" {
			t.Fatalf("steam should have failed: %+v", o)
		}
	}
}

func TestApplyRechecksPolicyAndSymlinks(t *testing.T) {
	root := fixture(t)
	tbl := table(root)
	docs := filepath.Join(root, "docs")

	// A plan built by hand, as if the class had changed after planning.
	plan := Plan{Targets: []Target{{Path: docs, Allocated: 999, Class: policy.ClassSafe}}}
	out := Apply(plan, []string{root}, tbl)
	if out[0].Removed {
		t.Fatal("apply removed a never-class path")
	}
	if _, err := os.Stat(docs); err != nil {
		t.Fatalf("docs is gone: %v", err)
	}

	link := filepath.Join(root, "steam-link")
	if err := os.Symlink(docs, link); err != nil {
		t.Fatal(err)
	}
	linkTable := policy.New([]policy.Rule{
		{Path: filepath.Join(root, "steam"), Class: policy.ClassRebuildable},
		{Path: link, Class: policy.ClassSafe},
	})
	out = Apply(Plan{Targets: []Target{{Path: link, Allocated: 1, Class: policy.ClassSafe}}}, []string{root}, linkTable)
	if out[0].Removed {
		t.Fatal("apply followed a symlink")
	}
	if _, err := os.Stat(docs); err != nil {
		t.Fatalf("symlink target was touched: %v", err)
	}

	out = Apply(Plan{Targets: []Target{{Path: root + "/../outside", Allocated: 1}}}, []string{root}, tbl)
	if out[0].Removed {
		t.Fatal("apply removed a path outside the roots")
	}
}

func TestApplyRefusesMissingTarget(t *testing.T) {
	root := fixture(t)
	tbl := table(root)
	plan := Plan{Targets: []Target{{Path: filepath.Join(root, "cache", "gone"), Allocated: 1}}}
	out := Apply(plan, []string{root}, tbl)
	if out[0].Removed || out[0].Err == "" {
		t.Fatalf("outcome = %+v", out[0])
	}
}

func TestBuildRejectsFilesystemRoot(t *testing.T) {
	plan := Build([]Candidate{{Path: "/", Allocated: 1}}, []string{"/"}, policy.New(nil))
	if len(plan.Targets) != 0 || len(plan.Skipped) != 1 {
		t.Fatalf("plan = %+v", plan)
	}

	tbl := policy.New([]policy.Rule{{Path: "/tmp", Class: policy.ClassSafe}})
	plan = Build([]Candidate{{Path: "/tmp/scratch", Allocated: 1}}, []string{"/"}, tbl)
	if len(plan.Targets) != 0 {
		t.Fatalf("a / root authorized %+v", plan.Targets)
	}
}
