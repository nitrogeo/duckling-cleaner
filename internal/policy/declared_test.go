package policy

import "testing"

func TestWithDeclaredMakesRootSelectable(t *testing.T) {
	base := New([]Rule{{Path: "/home/example/projects", Class: ClassNever}})
	got, warn := WithDeclared(base, []Declared{{Path: "/home/example/scratch"}})
	if class, _ := got.Classify("/home/example/scratch/build"); class != ClassSafe {
		t.Fatalf("declared root classified %s, want safe", class)
	}
	if len(warn) != 0 {
		t.Fatalf("unexpected warnings: %v", warn)
	}
}

func TestWithDeclaredDoesNotReachInsideUnrelatedNeverRoot(t *testing.T) {
	base := New([]Rule{{Path: "/home/example/Documents", Class: ClassNever}})
	got, _ := WithDeclared(base, []Declared{{Path: "/home/example"}})
	if class, _ := got.Classify("/home/example/Documents/taxes.pdf"); class != ClassNever {
		t.Fatalf("Documents classified %s, want never", class)
	}
	if class, _ := got.Classify("/home/example/tmp"); class != ClassSafe {
		t.Fatalf("sibling classified %s, want safe", class)
	}
}

func TestWithDeclaredRefusesProtectedRootWithoutOverride(t *testing.T) {
	base := New([]Rule{{Path: "/home/example/Downloads", Class: ClassNever}})
	got, warn := WithDeclared(base, []Declared{{Path: "/home/example/Downloads"}})
	if class, _ := got.Classify("/home/example/Downloads/report.pdf"); class != ClassNever {
		t.Fatalf("Downloads classified %s, want never", class)
	}
	if len(warn) != 1 {
		t.Fatalf("warnings = %v, want one refusal", warn)
	}
}

func TestWithDeclaredOverrideWins(t *testing.T) {
	base := New([]Rule{{Path: "/home/example/Downloads", Class: ClassNever}})
	got, warn := WithDeclared(base, []Declared{{Path: "/home/example/Downloads", Override: true}})
	if class, reason := got.Classify("/home/example/Downloads/report.pdf"); class != ClassSafe {
		t.Fatalf("override classified %s (%s), want safe", class, reason)
	}
	if len(warn) != 0 {
		t.Fatalf("unexpected warnings: %v", warn)
	}
}

func TestWithDeclaredRefusesFilesystemRoot(t *testing.T) {
	got, _ := WithDeclared(New(nil), []Declared{{Path: "/"}})
	if class, _ := got.Classify("/etc"); class == ClassSafe {
		t.Fatal("/ was declared cleanable")
	}
}
