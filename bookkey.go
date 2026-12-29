package main

import (
	"path/filepath"
	"strings"

	"litagent/core/library"
)

// bookKey derives the key for per-book app data (rulesets.json, and later
// refs.json). A book inside the managed library is keyed by its book folder
// (so FB2 and EPUB of the same card share a key); any other file is keyed by
// its absolute path. Keys are case-folded for Windows and use forward slashes.
func bookKey(bookPath, root string) string {
	abs := cleanAbs(bookPath)
	if strings.TrimSpace(root) != "" {
		r := cleanAbs(root)
		if _, ok := library.ManagedBookDir(r, abs); ok {
			dir := filepath.Dir(abs)
			if rel, err := filepath.Rel(r, dir); err == nil {
				return "lib:" + strings.ToLower(filepath.ToSlash(rel))
			}
		}
	}
	return "file:" + strings.ToLower(filepath.ToSlash(abs))
}

// bookKeyFromDir is bookKey for a book folder (used when a library book is
// deleted and its saved ruleset must be cleaned up).
func bookKeyFromDir(dir, root string) string {
	d := cleanAbs(dir)
	r := cleanAbs(root)
	if r != "" && pathInsideRoot(r, d) {
		if rel, err := filepath.Rel(r, d); err == nil {
			return "lib:" + strings.ToLower(filepath.ToSlash(rel))
		}
	}
	return "file:" + strings.ToLower(filepath.ToSlash(d))
}
