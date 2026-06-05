package tui

import "testing"

func TestRunIsPublicEntrypoint(t *testing.T) {
	var run func() error = Run
	if run == nil {
		t.Fatalf("Run = nil, want TUI entrypoint")
	}
}
