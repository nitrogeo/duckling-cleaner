// Command duckling is a storage scanner and guarded cleaner.
//
// With no arguments it opens the interactive interface over the directories in
// the config file. It never asks for elevation and never runs shell commands.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"duckling/internal/config"
	"duckling/internal/policy"
	"duckling/internal/recipe"
	"duckling/internal/report"
	"duckling/internal/scan"
	"duckling/internal/tui"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		return runTUI(nil)
	}
	switch args[0] {
	case "scan":
		return runScan(withBareRoot(args[1:]))
	case "tui":
		return runTUI(withBareRoot(args[1:]))
	case "config":
		return runConfig(args[1:])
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
	fmt.Fprint(w, `duckling — storage scanner and guarded cleaner

usage:
  duckling                       interactive scan of the configured roots
  duckling scan  --root DIR [--depth N] [--min-size 50M] [--top 15] [--json]
  duckling tui   [--root DIR] [--config PATH] [--depth N] [--min-size SIZE]
  duckling config
  duckling policy

commands:
  (none)   the menu: scan and clean, or run cleanup commands
  scan     measure one root and print the result
  tui      the interactive interface
  config   print the config path and contents
  policy   print the classification table

There is no shell execution: every command in the config is an argv list, and
nothing here ever hands a string to sh. Deleting a path requires selecting it,
reviewing the plan, and typing yes.

Elevation is opt-in and never silent. u on the menu takes your sudo password
once, hands it to sudo -S -v, and wipes it; later root steps use sudo's own
timestamp via sudo -n. Without that unlock, root-only recipes are printed for
you to run yourself.

--root with no value means the current directory: duckling tui --root
`)
}

// withBareRoot gives a valueless --root the meaning "the current directory",
// so `duckling tui --root` scans where you stand. An absolute path is used
// because a relative one would be resolved against home, not the working
// directory. When the working directory cannot be determined the arguments are
// passed through unchanged and the flag package reports the missing value.
func withBareRoot(args []string) []string {
	if len(args) == 0 {
		return args
	}
	dir, err := os.Getwd()
	if err != nil {
		return args
	}
	return fillBareRoot(args, dir)
}

func fillBareRoot(args []string, dir string) []string {
	out := make([]string, 0, len(args))
	for i, a := range args {
		if a == "--root" || a == "-root" {
			bare := i == len(args)-1 || strings.HasPrefix(args[i+1], "-")
			if bare {
				out = append(out, "--root="+dir)
				continue
			}
		}
		out = append(out, a)
	}
	return out
}

func addScanFlags(fs *flag.FlagSet) (root *string, depth *int, minSize *string, top *int) {
	root = fs.String("root", "", "directory to scan (required; no value means the current directory)")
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
	bundleJSON := fs.Bool("bundle-json", false, "internal: one JSON document for several roots")
	rootsCSV := fs.String("roots", "", "internal: comma-separated roots for --bundle-json")
	homeFlag := fs.String("home", "", "internal: home directory used for classification")
	minBytes := fs.Int64("min-size-bytes", -1, "internal: exact minimum size in bytes")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	home := homeDir()
	if *homeFlag != "" {
		home = *homeFlag
	}
	table := policy.Default(home)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *bundleJSON {
		roots := splitRoots(*rootsCSV)
		if len(roots) == 0 {
			fmt.Fprintln(os.Stderr, "duckling scan: --bundle-json needs --roots")
			return 2
		}
		o := scan.Options{Depth: *depth, Top: *top}
		if *minBytes >= 0 {
			o.MinSize = *minBytes
		} else {
			min, err := ParseSize(*minSize)
			if err != nil {
				fmt.Fprintf(os.Stderr, "duckling scan: %v\n", err)
				return 2
			}
			o.MinSize = min
		}
		b, err := scan.WalkRoots(ctx, o, roots, table)
		if err != nil {
			fmt.Fprintf(os.Stderr, "duckling scan: %v\n", err)
			return 2
		}
		if err := json.NewEncoder(os.Stdout).Encode(b); err != nil {
			fmt.Fprintf(os.Stderr, "duckling scan: %v\n", err)
			return 2
		}
		return 0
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
	if *minBytes >= 0 {
		opts.MinSize = *minBytes
	}

	res, err := scan.Walk(ctx, opts, table)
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
	root := fs.String("root", "", "scan this root instead of the configured roots (no value means the current directory)")
	configPath := fs.String("config", "", "config file (default: platform config dir)")
	depth := fs.Int("depth", 0, "override the configured depth")
	minSize := fs.String("min-size", "", "override the configured minimum size")
	top := fs.Int("top", -1, "override the configured row limit (0 = no limit)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	home := homeDir()
	cfgRes, err := config.Load(*configPath, home)
	if err != nil {
		fmt.Fprintf(os.Stderr, "duckling: %v\n", err)
		return 2
	}
	cfg := cfgRes.Config

	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if set["depth"] {
		cfg.Depth = *depth
	}
	if set["min-size"] {
		cfg.MinSize = *minSize
	}
	if set["top"] {
		cfg.Top = *top
	}

	minBytes, err := ParseSize(cfg.MinSize)
	if err != nil {
		fmt.Fprintf(os.Stderr, "duckling: config %s: %v\n", cfgRes.Path, err)
		return 2
	}

	roots := cfg.Paths()
	warnings := append([]string{}, cfgRes.Warning...)

	// A --root given on the command line is an explicit choice, so it is
	// cleanable. The config form requires cleanable: true per root; home and /
	// stay refused either way.
	var decl []policy.Declared
	if *root != "" {
		expanded := config.Expand(*root, home)
		roots = []string{expanded}
		decl = append(decl, policy.Declared{Path: expanded})
	} else {
		for _, r := range cfg.Roots {
			if r.Cleanable {
				decl = append(decl, policy.Declared{Path: r.Path, Override: r.OverrideProtection})
			}
		}
	}

	table, policyWarnings := policy.WithDeclared(policy.Default(home), decl)
	warnings = append(warnings, policyWarnings...)

	exe, exeErr := os.Executable()
	if exeErr != nil {
		exe = ""
	}

	opts := scan.Options{Depth: cfg.Depth, MinSize: minBytes, Top: cfg.Top}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfgRes.Created {
		fmt.Fprintf(os.Stderr, "duckling: created %s\n", cfgRes.Path)
	}
	for _, w := range warnings {
		fmt.Fprintf(os.Stderr, "duckling: %s\n", w)
	}
	deps := tui.Deps{
		Opts:       opts,
		Roots:      roots,
		Table:      table,
		Config:     cfg,
		ConfigPath: cfgRes.Path,
		Home:       home,
		Exe:        exe,
		Sudo:       &recipe.Sudo{},
	}
	if err := tui.Run(ctx, deps); err != nil {
		fmt.Fprintf(os.Stderr, "duckling tui: %v\n", err)
		return 1
	}
	return 0
}

// splitRoots turns the internal comma-separated --roots value into a list.
func splitRoots(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func runConfig(args []string) int {
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	path := fs.String("config", "", "config file (default: platform config dir)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	res, err := config.Load(*path, homeDir())
	if err != nil {
		fmt.Fprintf(os.Stderr, "duckling config: %v\n", err)
		return 2
	}
	if res.Created {
		fmt.Printf("created %s\n\n", res.Path)
	}
	fmt.Println(res.Path)
	data, err := json.MarshalIndent(res.Config, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "duckling config: %v\n", err)
		return 2
	}
	fmt.Println(string(data))
	for _, w := range res.Warning {
		fmt.Fprintf(os.Stderr, "warning: %s\n", w)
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
