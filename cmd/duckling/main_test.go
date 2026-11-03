package main

import (
	"flag"
	"reflect"
	"testing"
)

func TestFillBareRoot(t *testing.T) {
	const dir = "/work/here"
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"no args", nil, []string{}},
		{"unrelated flags", []string{"--depth", "3"}, []string{"--depth", "3"}},
		{"value given", []string{"--root", "/y"}, []string{"--root", "/y"}},
		{"value with equals", []string{"--root=/y"}, []string{"--root=/y"}},
		{"relative value kept", []string{"--root", "~/x"}, []string{"--root", "~/x"}},
		{"bare at end", []string{"--root"}, []string{"--root=" + dir}},
		{"bare single dash", []string{"-root"}, []string{"--root=" + dir}},
		{"bare before another flag", []string{"--root", "--depth", "3"}, []string{"--root=" + dir, "--depth", "3"}},
		{"bare twice", []string{"--root", "--top", "5", "--root"}, []string{"--root=" + dir, "--top", "5", "--root=" + dir}},
	}
	for _, c := range cases {
		got := fillBareRoot(c.in, dir)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: fillBareRoot(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

// The reported failure was `flag needs an argument: -root`, so the rewritten
// arguments must parse and produce the working directory.
func TestBareRootParses(t *testing.T) {
	const dir = "/work/here"
	for _, args := range [][]string{
		{"--root"},
		{"--root", "--depth", "3"},
		{"-root"},
	} {
		fs := flag.NewFlagSet("tui", flag.ContinueOnError)
		fs.SetOutput(discard{})
		root := fs.String("root", "", "")
		fs.Int("depth", 0, "")
		if err := fs.Parse(fillBareRoot(args, dir)); err != nil {
			t.Errorf("Parse(%q): %v", args, err)
			continue
		}
		if *root != dir {
			t.Errorf("Parse(%q): root = %q, want %q", args, *root, dir)
		}
	}
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
