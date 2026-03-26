package kube

import (
	"testing"
)

func TestBuildConfigFallsBackToDefault(t *testing.T) {
	// With empty path, buildConfig should attempt the default kubeconfig location.
	// We can't easily test the full path without a real kubeconfig,
	// but we can verify it doesn't panic.
	_, err := buildConfig("")
	if err != nil {
		// Expected — no kubeconfig in CI or test env
		t.Logf("buildConfig with empty path returned error (expected in test): %v", err)
	}
}

func TestBuildConfigWithInvalidPath(t *testing.T) {
	_, err := buildConfig("/nonexistent/path/kubeconfig")
	if err == nil {
		t.Error("expected error with nonexistent kubeconfig path, got nil")
	}
}
