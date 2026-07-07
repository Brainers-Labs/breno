package cmd

import "testing"

// H4.6: preview (not-yet-implemented) commands must be hidden from the default
// command tree and revealed only with --preview.

func TestPreviewCommands_HiddenByDefault(t *testing.T) {
	if len(previewCommands) == 0 {
		t.Fatal("expected preview commands to be registered")
	}
	for _, c := range previewCommands {
		if !c.Hidden {
			t.Errorf("preview command %q should be hidden by default", c.Name())
		}
	}
}

func TestPreviewCommands_RevealedWithFlag(t *testing.T) {
	// Simulate --preview being parsed.
	previewFlag = true
	defer func() {
		previewFlag = false
		for _, c := range previewCommands {
			c.Hidden = true
		}
	}()

	revealPreviewIfRequested()
	for _, c := range previewCommands {
		if c.Hidden {
			t.Errorf("preview command %q should be visible with --preview", c.Name())
		}
	}
}
