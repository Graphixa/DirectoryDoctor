package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func isolate(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	UseMemoryVault()
}

func TestVaultRoundTrip(t *testing.T) {
	isolate(t)
	if err := SetLLMKey("sk-secret"); err != nil {
		t.Fatal(err)
	}
	k, err := LLMKey()
	if err != nil || k != "sk-secret" {
		t.Fatalf("got %q %v", k, err)
	}
	if !HasLLMKey() {
		t.Fatal("HasLLMKey")
	}
	if err := ClearLLMKey(); err != nil {
		t.Fatal(err)
	}
	if HasLLMKey() {
		t.Fatal("cleared key still present")
	}
	k, err = LLMKey()
	if err != nil || k != "" {
		t.Fatalf("after clear %q %v", k, err)
	}
}

func TestMigrateWipesPlaintext(t *testing.T) {
	isolate(t)
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "config.json")
	legacy := []byte(`{
  "llmProvider": "openai",
  "llmModel": "gpt-4o-mini",
  "llmAPIKey": "sk-legacy-secret"
}`)
	if err := os.WriteFile(p, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	f := Load()
	if f.LLMProvider != "openai" || f.LLMModel != "gpt-4o-mini" {
		t.Fatalf("flags: %+v", f)
	}
	k, err := LLMKey()
	if err != nil || k != "sk-legacy-secret" {
		t.Fatalf("vault %q %v", k, err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "sk-legacy-secret") || strings.Contains(string(b), "llmAPIKey") {
		t.Fatalf("plaintext left on disk: %s", b)
	}
	var onDisk map[string]any
	if err := json.Unmarshal(b, &onDisk); err != nil {
		t.Fatal(err)
	}
	if _, ok := onDisk["llmAPIKey"]; ok {
		t.Fatalf("llmAPIKey field still in JSON: %v", onDisk)
	}
}

func TestSaveNeverWritesKey(t *testing.T) {
	isolate(t)
	if err := SetLLMKey("sk-must-not-hit-disk"); err != nil {
		t.Fatal(err)
	}
	if err := Save(File{LLMProvider: "openai", LLMModel: "gpt-4o-mini"}); err != nil {
		t.Fatal(err)
	}
	p, err := path()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "sk-must-not-hit-disk") || strings.Contains(string(b), "llmAPIKey") {
		t.Fatalf("key on disk: %s", b)
	}
	raw, _ := json.Marshal(File{LLMProvider: "openai"})
	if strings.Contains(string(raw), "llmAPIKey") {
		t.Fatalf("File JSON includes llmAPIKey: %s", raw)
	}
}

func TestOtherPlatformRefusesStore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses Credential Manager")
	}
	if err := platformSet("sk-nope"); err == nil {
		t.Fatal("expected refuse")
	}
	k, err := platformGet()
	if err != nil || k != "" {
		t.Fatalf("get %q %v", k, err)
	}
}
