// Command duckling is a read-only storage scanner.
//
// It measures one explicit root and reports what is there. It does not delete,
// move, prune, or repair anything, and it never asks for elevation.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"duckling/internal/policy"
	"duckling/internal/report"
	"duckling/internal/scan"
	"duckling/internal/tui"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage(os.Stderr)
		return 2
	}
	switch args[0] {
	case "scan":
		return runScan(args[1:])
	case "tui":
		return runTUI(args[1:])
	case "policy":
		return runPolicy(args[1:])
	case "help", "-h", "--help":
		usage(os.Stdout)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "duckling: unknown command %q\n\n", args[0])
		usage(os.Stderr)
		return 2
	}
}

func usage(w *os.File) {
	fmt.Fprint(w, `duckling — read-only storage scanner

usage:
  duckling scan  --root DIR [--depth N] [--min-size 50M] [--top 15] [--json]
  duckling tui   --root DIR [--depth N] [--min-size 50M]
  duckling policy

commands:
  scan     measure one root and print the result
  tui      same scan, in a terminal list
  policy   print the classification table

There is no default root, no deletion, and no elevation.
`)
}

func addScanFlags(fs *flag.FlagSet) (root *string, depth *int, minSize *string, top *int) {
	root = fs.String("root", "", "directory to scan (required)")
	depth = fs.Int("depth", 2, "report directories up to N levels below root (-1 = unlimited)")
	minSize = fs.String("min-size", "50M", "hide entries smaller than this, in both metrics (e.g. 50M, 512K, 0)")
	top = fs.Int("top", 15, "show at most N paths (0 = no limit)")
	return
}

func optionsFrom(root string, depth int, minSize string, top int) (scan.Options, error) {
	min, err := ParseSize(minSize)
	if err != nil {
		return scan.Options{}, err
	}
	return scan.Options{Root: root, Depth: depth, MinSize: min, Top: top}, nil
}

func runScan(args []string) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	root, depth, minSize, top := addScanFlags(fs)
	asJSON := fs.Bool("json", false, "machine-readable output")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *root == "" {
		fmt.Fprintln(os.Stderr, "duckling scan: --root is required")
		return 2
	}
	opts, err := optionsFrom(*root, *depth, *minSize, *top)
	if err != nil {
		fmt.Fprintf(os.Stderr, "duckling scan: %v\n", err)
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	res, err := scan.Walk(ctx, opts, policy.Default(homeDir()))
	if err != nil {
		fmt.Fprintf(os.Stderr, "duckling scan: %v\n", err)
		return 2
	}
	if *asJSON {
		err = report.WriteJSON(os.Stdout, res)
	} else {
		err = report.WriteText(os.Stdout, res)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "duckling scan: %v\n", err)
		return 2
	}
	if res.Cancelled {
		return 130
	}
	return 0
}

func runTUI(args []string) int {
	fs := flag.NewFlagSet("tui", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	root, depth, minSize, top := addScanFlags(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *root == "" {
		fmt.Fprintln(os.Stderr, "duckling tui: --root is required")
		return 2
	}
	opts, err := optionsFrom(*root, *depth, *minSize, *top)
	if err != nil {
		fmt.Fprintf(os.Stderr, "duckling tui: %v\n", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := tui.Run(ctx, opts, policy.Default(homeDir())); err != nil {
		fmt.Fprintf(os.Stderr, "duckling tui: %v\n", err)
		return 1
	}
	return 0
}

func runPolicy(args []string) int {
	fs := flag.NewFlagSet("policy", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	table := policy.Default(homeDir())
	fmt.Println("class        path                                      reason")
	for _, r := range table.Rules() {
		path := r.Path
		if len(r.Names) > 0 {
			path += "/{Cache,Code Cache,GPUCache,...}"
		}
		fmt.Printf("%-12s %-41s %s\n", r.Class, scan.DisplayPath(path), r.Reason)
	}
	fmt.Println()
	fmt.Println("Classes explain what a path is. They are not delete permissions.")
	return 0
}

func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}
