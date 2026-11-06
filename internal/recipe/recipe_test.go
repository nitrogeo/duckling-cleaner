package recipe

import (
	"context"
	"strings"
	"testing"

	"duckling/internal/config"
)

func TestCommandLineQuotes(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{[]string{"trash-empty"}, "trash-empty"},
		{[]string{"journalctl", "--vacuum-time=14d"}, "journalctl --vacuum-time=14d"},
		{[]string{"echo", "a b"}, "echo 'a b'"},
		{[]string{"echo", "it's"}, `echo 'it'\''s'`},
	}
	for _, c := range cases {
		if got := CommandLine(c.in); got != c.want {
			t.Errorf("CommandLine(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRunCapturesOutputAndExitCode(t *testing.T) {
	res, err := Run(context.Background(), config.Command{Run: []string{"/bin/echo", "hello"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK() || res.Output != "hello" || res.ExitCode != 0 {
		t.Fatalf("res = %+v", res)
	}

	res, err = Run(context.Background(), config.Command{Run: []string{"/bin/sh", "-c", "exit 3"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.OK() || res.ExitCode != 3 {
		t.Fatalf("failing command reported as %+v", res)
	}
}

// The argv list is not a shell string: a metacharacter must reach the child
// literally instead of being interpreted.
func TestRunIsNotAShell(t *testing.T) {
	res, err := Run(context.Background(), config.Command{Run: []string{"/bin/echo", "a; rm -rf /"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(res.Output); got != "a; rm -rf /" {
		t.Fatalf("output = %q, shell interpretation suspected", got)
	}
}

func TestRunRefusesNeedsRoot(t *testing.T) {
	c := config.Command{Name: "journal", Run: []string{"journalctl", "--vacuum-time=1d"}, NeedsRoot: true}
	if _, err := Run(context.Background(), c, nil); err == nil {
		t.Fatal("a needs_root recipe was executed")
	}
}

func TestRunAsRootRequiresUnlock(t *testing.T) {
	if _, err := RunAsRoot(context.Background(), []string{"/bin/echo", "x"}, nil); err == nil {
		t.Fatal("root command ran without an unlock")
	}
	if _, err := RunAsRoot(context.Background(), []string{"/bin/echo", "x"}, &Sudo{}); err == nil {
		t.Fatal("root command ran while the sudo timestamp was unset")
	}
}

// The wipe is what matters; the sudo call itself is not exercised here, so the
// test cannot depend on this machine's sudo configuration.
func TestZeroWipesEveryByte(t *testing.T) {
	pw := []byte("hunter2")
	zero(pw)
	for i, b := range pw {
		if b != 0 {
			t.Fatalf("password byte %d survived: %q", i, string(pw))
		}
	}
}

func TestUnlockRejectsEmptyPassword(t *testing.T) {
	s := &Sudo{}
	if err := s.Unlock(context.Background(), nil); err == nil {
		t.Fatal("empty password accepted")
	}
}

func TestMissingReportsAbsentExecutable(t *testing.T) {
	c := config.Command{Run: []string{"definitely-not-a-real-command-xyz"}}
	if got := Missing(c); len(got) != 1 || got[0] != "definitely-not-a-real-command-xyz" {
		t.Fatalf("Missing = %v", got)
	}
	if got := Missing(config.Command{Run: []string{"/bin/echo"}}); len(got) != 0 {
		t.Fatalf("Missing(/bin/echo) = %v", got)
	}
}
