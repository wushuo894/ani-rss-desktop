package main

import "testing"

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		latest  string
		current string
		want    bool
	}{
		{"2.5.10", "2.5.9", true},
		{"2.6.0", "2.5.99", true},
		{"3.0.0", "2.9.9", true},
		{"2.5.9", "2.5.9", false},
		{"2.5.8", "2.5.9", false},
		{"2.5.9", "2.5.9-rc1", true},
		{"2.5.9-rc1", "2.5.9", false},
		{"2.5.9.1", "2.5.9", true},
		{"2.5.9", "2.5.9.0", false},
		{"1.0.0", "", true},
		{"", "", false},
	}

	for _, tc := range cases {
		if got := newerVersion(tc.latest, tc.current); got != tc.want {
			t.Errorf("newerVersion(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}
