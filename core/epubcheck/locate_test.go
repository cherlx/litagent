package epubcheck

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestLocateUsesExternalJar checks the fallback used only if the embedded
// runtime cannot be unpacked: an external jar plus system Java still works.
func TestLocateUsesExternalJar(t *testing.T) {
	orig := bundled
	bundled = nil
	t.Cleanup(func() { bundled = orig })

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

func TestLocateUnavailableWithoutBundledRuntime(t *testing.T) {
	orig := bundled
	bundled = nil
	t.Cleanup(func() { bundled = orig })
	t.Setenv("LITAGENT_EPUBCHECK", "")

	if r, err := Locate(); err == nil {
		t.Skipf("found %+v on this machine", r)
	} else if !errors.Is(err, ErrUnavailable) {
		t.Errorf("err = %v, want ErrUnavailable", err)
	}
}

func TestEmbeddedRuntimePresent(t *testing.T) {
	if len(bundled) == 0 {
		t.Fatal("bundled epubcheck runtime is empty; run scripts/prepare-epubcheck-runtime.ps1")
	}
}
