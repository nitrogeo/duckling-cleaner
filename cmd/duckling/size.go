package main

import "duckling/internal/units"

// ParseSize accepts "50M", "512K", "1G", "2GiB", "0", or a plain number, which
// is read as MiB to match the Bash scripts' --min-size in megabytes.
func ParseSize(s string) (int64, error) {
	return units.ParseSize(s)
}
