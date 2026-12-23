package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const appName = "DirectoryDoctor"

type File struct {
	LastDirectory string   `json:"lastDirectory,omitempty"`
	MaxDepth      int      `json:"maxDepth,omitempty"`
	Exclude       []string `json:"exclude,omitempty"`
	LLMProvider   string   `json:"llmProvider,omitempty"`
	LLMBaseURL    string   `json:"llmBaseURL,omitempty"`
	LLMModel      string   `json:"llmModel,omitempty"`
}

func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, appName)
	return dir, os.MkdirAll(dir, 0o755)
}

func DBPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "directorydoctor.db"), nil
}

func path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func Load() File {
	p, err := path()
	if err != nil {
		return File{}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return File{}
	}
	var f File
	if json.Unmarshal(b, &f) != nil {
		return File{}
	}
	var legacy struct {
		Key string `json:"llmAPIKey"`
	}
	if json.Unmarshal(b, &legacy) != nil {
		return f
	}
	if k := strings.TrimSpace(legacy.Key); k != "" && SetLLMKey(k) == nil {
		_ = Save(f) // wipe plaintext only after the vault write succeeds
	}
	return f
}

func Save(f File) error {
	p, err := path()
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}
