// Package units parses the human size strings used by flags and config.
package units

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseSize accepts "50M", "512K", "1G", "2GiB", "0", or a plain number, which
// is read as MiB to match the Bash scripts' --min-size in megabytes.
func ParseSize(s string) (int64, error) {
	raw := strings.TrimSpace(strings.ToUpper(s))
	if raw == "" {
		return 0, fmt.Errorf("empty size")
	}

	mult := int64(1024 * 1024)
	num := raw
	for _, u := range []struct {
		suffix string
		mult   int64
	}{
		{"TIB", 1 << 40}, {"GIB", 1 << 30}, {"MIB", 1 << 20}, {"KIB", 1 << 10},
		{"TB", 1 << 40}, {"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10},
		{"T", 1 << 40}, {"G", 1 << 30}, {"M", 1 << 20}, {"K", 1 << 10}, {"B", 1},
	} {
		if strings.HasSuffix(raw, u.suffix) {
			num = strings.TrimSuffix(raw, u.suffix)
			mult = u.mult
			break
		}
	}

	if num == "" {
		return 0, fmt.Errorf("size %q has no number", s)
	}
	f, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0, fmt.Errorf("size %q is not a number", s)
	}
	if f < 0 {
		return 0, fmt.Errorf("size %q is negative", s)
	}
	return int64(f * float64(mult)), nil
}
