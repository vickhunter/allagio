package config

import "testing"

func TestPendingDiscoveryEnabled(t *testing.T) {
	cases := []struct {
		claims string
		flag   string
		want   bool
	}{
		{"", "", false},
		{"", "1", true},
		{"", "true", true},
		{"", "0", false},
		{"stub", "", true},
		{"off-local", "", true},
		{"real", "", false},
		{"real", "1", true},
		{" STUB ", "", true},
	}
	for _, tc := range cases {
		if got := PendingDiscoveryEnabled(tc.claims, tc.flag); got != tc.want {
			t.Fatalf("claims %q flag %q got %v", tc.claims, tc.flag, got)
		}
	}
}
