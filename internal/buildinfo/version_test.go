package buildinfo

import "testing"

func TestVersion(t *testing.T) {
	for _, tc := range []struct {
		release, revision string
		modified          bool
		want              string
	}{
		{"", "", false, "Development"},
		{"", "123", false, "Development"},
		{"", "123456789", false, "Development (1234567)"},
		{"", "123456789", true, "Development (1234567, local changes)"},
		{"0.1.0", "123456789", false, "0.1.0"},
	} {
		if got := describe(tc.release, tc.revision, tc.modified); got != tc.want {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
	}
}
