package main

import "testing"

func TestParseSize(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"50M", 50 << 20, true},
		{"512K", 512 << 10, true},
		{"1G", 1 << 30, true},
		{"1.5G", 3 << 29, true},
		{"2GiB", 2 << 30, true},
		{"0", 0, true},
		{"1024", 1024 << 20, true},
		{"", 0, false},
		{"lots", 0, false},
		{"-5M", 0, false},
	}
	for _, c := range cases {
		got, err := ParseSize(c.in)
		if c.ok && err != nil {
			t.Errorf("ParseSize(%q): unexpected error %v", c.in, err)
			continue
		}
		if !c.ok {
			if err == nil {
				t.Errorf("ParseSize(%q): expected an error", c.in)
			}
			continue
		}
		if got != c.want {
			t.Errorf("ParseSize(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}
