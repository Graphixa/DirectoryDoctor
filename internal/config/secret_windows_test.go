//go:build windows

package config

import "testing"

func TestWindowsCredManRoundTrip(t *testing.T) {
	old := credTarget
	credTarget = "DirectoryDoctor/test-llmAPIKey"
	t.Cleanup(func() {
		_ = platformDelete()
		credTarget = old
	})
	const secret = "sk-windows-credman-test"
	if err := platformSet(secret); err != nil {
		t.Fatal(err)
	}
	got, err := platformGet()
	if err != nil || got != secret {
		t.Fatalf("got %q %v", got, err)
	}
	if err := platformDelete(); err != nil {
		t.Fatal(err)
	}
	got, err = platformGet()
	if err != nil || got != "" {
		t.Fatalf("after delete %q %v", got, err)
	}
}
