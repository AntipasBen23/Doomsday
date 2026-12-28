//go:build !windows

package store

import "os"

// replace renames from over to. The caller syncs the directory.
func replace(from, to string) error { return os.Rename(from, to) }
