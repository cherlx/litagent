package library

import (
	"path/filepath"
	"testing"
)

func TestManagedBookDir(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	bookDir := filepath.Join(root, "Автор", "Книга (1)")
	cases := []struct {
		name string
		root string
		path string
		want string
		ok   bool
	}{
		{"managed fb2", root, filepath.Join(bookDir, "book.fb2"), bookDir, true},
		{"managed epub", root, filepath.Join(bookDir, "book.epub"), bookDir, true},
		{"root level file", root, filepath.Join(root, "book.epub"), "", false},
		{"author level file", root, filepath.Join(root, "Автор", "book.epub"), "", false},
		{"too deep", root, filepath.Join(bookDir, "sub", "book.fb2"), "", false},
		{"unsupported extension", root, filepath.Join(bookDir, "book.txt"), "", false},
		{"outside root", filepath.Join(t.TempDir(), "other"), filepath.Join(bookDir, "book.fb2"), "", false},
		{"root itself", root, root, "", false},
		{"hidden author dir", root, filepath.Join(root, ".hidden", "Книга (1)", "book.fb2"), "", false},
		{"empty root", "", filepath.Join(bookDir, "book.fb2"), "", false},
		{"empty path", root, "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ManagedBookDir(tc.root, tc.path)
			if ok != tc.ok || got != tc.want {
				t.Errorf("ManagedBookDir(%q, %q) = (%q, %v), want (%q, %v)", tc.root, tc.path, got, ok, tc.want, tc.ok)
			}
		})
	}
}
