//go:build !windows

package config

import "errors"

var errNoVault = errors.New("LLM API keys can only be stored on Windows.")

func platformSet(string) error { return errNoVault }

func platformGet() (string, error) { return "", nil }

func platformDelete() error { return nil }
