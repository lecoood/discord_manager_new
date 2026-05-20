//go:build windows

package backend

import "testing"

func TestGenerateDeviceCodeNonEmptyOnWindows(t *testing.T) {
	code, _, _ := generateDeviceCode()
	if len(code) != 64 {
		t.Fatalf("generated device code should be 64 hex chars, got %d", len(code))
	}
}
