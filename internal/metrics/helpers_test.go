package metrics

// These tests exercise the pure helper functions in collector.go.
// They live in the same package (not _test) to access unexported functions.

import (
	"testing"

	"github.com/docker/docker/api/types"
)

func TestStatusValue(t *testing.T) {
	tests := []struct {
		state string
		want  float64
	}{
		{"running", 1},
		{"restarting", 2},
		{"paused", 2},
		{"exited", 0},
		{"dead", 0},
		{"created", 0},
		{"", 0},
	}
	for _, tc := range tests {
		t.Run(tc.state, func(t *testing.T) {
			got := statusValue(tc.state)
			if got != tc.want {
				t.Errorf("statusValue(%q) = %v, want %v", tc.state, got, tc.want)
			}
		})
	}
}

func TestContainerName(t *testing.T) {
	tests := []struct {
		names []string
		id    string
		want  string
	}{
		{[]string{"/my-container"}, "abc123def456", "my-container"},
		{[]string{"no-slash"}, "abc123def456", "no-slash"},
		{[]string{}, "abc123def456xxxx", "abc123def456"}, // falls back to first 12 of ID
		{[]string{"/a", "/b"}, "x", "a"},                 // first name wins
	}
	for _, tc := range tests {
		t.Run(tc.want, func(t *testing.T) {
			ctr := types.Container{ID: tc.id, Names: tc.names}
			got := containerName(ctr)
			if got != tc.want {
				t.Errorf("containerName() = %q, want %q", got, tc.want)
			}
		})
	}
}
