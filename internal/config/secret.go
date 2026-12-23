package config

import (
	"strings"
	"sync"
)

// Vault is Windows Credential Manager (current user, local machine persist).
// Same-user malware can still call CredRead or scrape process memory.
//
// ponytail: no DPAPI blob in config.json; Cred* via x/sys LazyDLL, not a crypto SDK.

var (
	setKey    = platformSet
	getKey    = platformGet
	deleteKey = platformDelete
)

func SetLLMKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return deleteKey()
	}
	return setKey(key)
}

func ClearLLMKey() error { return deleteKey() }

func LLMKey() (string, error) {
	k, err := getKey()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(k), nil
}

func HasLLMKey() bool {
	k, err := LLMKey()
	return err == nil && k != ""
}

// UseMemoryVault swaps the OS store for a process-local map. Tests only.
func UseMemoryVault() {
	var mu sync.Mutex
	var stored string
	setKey = func(s string) error {
		mu.Lock()
		stored = s
		mu.Unlock()
		return nil
	}
	getKey = func() (string, error) {
		mu.Lock()
		defer mu.Unlock()
		return stored, nil
	}
	deleteKey = func() error {
		mu.Lock()
		stored = ""
		mu.Unlock()
		return nil
	}
}
