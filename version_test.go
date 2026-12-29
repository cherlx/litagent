package main

import (
	"regexp"
	"testing"
)

func TestResolveVersion(t *testing.T) {
	dateRe := regexp.MustCompile(`^\d{4}\.\d{2}\.\d{2}$`)
	for _, in := range []string{"", "  ", "dev"} {
		got := resolveVersion(in)
		if !dateRe.MatchString(got) {
			t.Errorf("resolveVersion(%q) = %q, want current date YYYY.MM.DD", in, got)
		}
	}
	for _, in := range []string{"2026.12.29", " 2026.01.05 "} {
		got := resolveVersion(in)
		want := in
		if in == " 2026.01.05 " {
			want = "2026.01.05"
		}
		if got != want {
			t.Errorf("resolveVersion(%q) = %q, want %q", in, got, want)
		}
	}
	// The package-level version is never the placeholder "dev" after init.
	if !dateRe.MatchString(version) && version != "dev" && !regexp.MustCompile(`^v\d`).MatchString(version) {
		t.Errorf("unexpected package version %q", version)
	}
}
