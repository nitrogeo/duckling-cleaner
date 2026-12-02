package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	executable, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Duckling could not locate its app bundle.")
		os.Exit(1)
	}

	cli := filepath.Join(filepath.Dir(executable), "duckling")
	const script = `on run argv
	set appPath to item 1 of argv
	tell application "Terminal"
		activate
		do script quoted form of POSIX path of (POSIX file appPath)
	end tell
end run`
	cmd := exec.Command("/usr/bin/osascript", "-e", script, cli)
	if output, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "Duckling could not open Terminal: %v\n%s", err, output)
		os.Exit(1)
	}
}
