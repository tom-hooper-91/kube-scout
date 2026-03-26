package output

import (
	"bytes"
	"strings"
	"testing"

	"github.com/fatih/color"
)

func init() {
	// Disable colour in tests for predictable output
	color.NoColor = true
}

func TestStatusColor(t *testing.T) {
	tests := []struct {
		status   string
		wantType string
	}{
		{"Running", "green"},
		{"Ready", "green"},
		{"Completed", "green"},
		{"Pending", "yellow"},
		{"ContainerCreating", "yellow"},
		{"CrashLoopBackOff", "red"},
		{"Error", "red"},
		{"OOMKilled", "red"},
		{"Unknown", "default"},
	}

	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			c := StatusColor(tt.status)
			if c == nil {
				t.Errorf("StatusColor(%q) returned nil", tt.status)
			}
		})
	}
}

func TestColoredStatus(t *testing.T) {
	result := ColoredStatus("Running")
	if result != "Running" {
		t.Errorf("ColoredStatus(Running) = %q, want %q (color disabled)", result, "Running")
	}
}

func TestWarnOutput(t *testing.T) {
	var buf bytes.Buffer
	Warn(&buf, "something %s", "broken")
	got := buf.String()
	if !strings.Contains(got, "something broken") {
		t.Errorf("Warn output %q doesn't contain expected message", got)
	}
}

func TestErrorOutput(t *testing.T) {
	var buf bytes.Buffer
	Error(&buf, "pod %s failed", "nginx")
	got := buf.String()
	if !strings.Contains(got, "pod nginx failed") {
		t.Errorf("Error output %q doesn't contain expected message", got)
	}
}

func TestOKOutput(t *testing.T) {
	var buf bytes.Buffer
	OK(&buf, "all %d pods healthy", 5)
	got := buf.String()
	if !strings.Contains(got, "all 5 pods healthy") {
		t.Errorf("OK output %q doesn't contain expected message", got)
	}
}
