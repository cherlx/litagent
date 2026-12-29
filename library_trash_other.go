//go:build !windows

package main

import "os"

// trashPath has no portable trash API here, so the folder is removed directly.
func trashPath(path string) error { return os.RemoveAll(path) }
