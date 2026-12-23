//go:build !windows

package scanner

import "os"

func platformFileID(string) string { return "" }

func platformAttrs(string, os.FileInfo) []string { return nil }

func platformIsReparse(os.FileInfo) bool { return false }
