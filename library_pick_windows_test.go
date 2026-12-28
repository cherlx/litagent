//go:build windows

package main

import (
	"path/filepath"
	"testing"
)

func TestParseOpenFileNames(t *testing.T) {
	one := parseOpenFileNames(utf16AppendZ(nil, `C:\Books\book.fb2`))
	if len(one) != 1 || one[0] != `C:\Books\book.fb2` {
		t.Fatalf("single = %v", one)
	}
	var multi []uint16
	multi = utf16AppendZ(multi, `C:\Books`)
	multi = utf16AppendZ(multi, "one.fb2")
	multi = utf16AppendZ(multi, "two.epub")
	multi = append(multi, 0)
	got := parseOpenFileNames(multi)
	want := []string{filepath.Join(`C:\Books`, "one.fb2"), filepath.Join(`C:\Books`, "two.epub")}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("multi = %v want %v", got, want)
	}
	if empty := parseOpenFileNames([]uint16{0, 0}); len(empty) != 0 {
		t.Fatalf("empty = %v", empty)
	}
}
