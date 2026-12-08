//go:build !epubcheck

package epubcheck

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLocateUsesExternalJar(t *testing.T) {
	dir := t.TempDir()
	jar := filepath.Join(dir, "epubcheck.jar")
	if err := os.WriteFile(jar, []byte("jar"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LITAGENT_EPUBCHECK", dir)

	r, err := Locate()
	if err != nil {
		t.Skipf("java not installed: %v", err)
	}
	if r.Jar != jar {
		t.Errorf("jar = %q, want %q", r.Jar, jar)
	}
}

func TestLocateUnavailable(t *testing.T) {
	t.Setenv("LITAGENT_EPUBCHECK", "")
	if r, err := Locate(); err == nil {
		t.Skipf("found %+v on this machine", r)
	} else if !errors.Is(err, ErrUnavailable) {
		t.Errorf("err = %v, want ErrUnavailable", err)
	}
}
