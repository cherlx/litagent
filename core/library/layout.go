package library

import (
	"path/filepath"
	"strings"
)

// ManagedBookDir returns the book folder for path when path is a book file in
// the managed layout root/<author>/<book>/<file>. Root-level files, files at
// author level and unsupported extensions are not managed book files.
func ManagedBookDir(root, path string) (string, bool) {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(path) == "" {
		return "", false
	}
	r := filepath.Clean(root)
	p := filepath.Clean(path)
	rel, err := filepath.Rel(r, p)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) != 3 || !isBookExt(p) || skipDir(parts[0]) || skipDir(parts[1]) {
		return "", false
	}
	return filepath.Join(r, parts[0], parts[1]), true
}
