//go:build epubcheck

package epubcheck

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"litagent/core/epub"
	"litagent/core/fb2"
)

// TestBundledRuntime builds a book and validates it with the embedded JRE and
// epubcheck.jar, proving the full build needs no system Java.
func TestBundledRuntime(t *testing.T) {
	if len(bundled) == 0 {
		t.Fatal("runtime not embedded; run scripts/prepare-epubcheck-runtime.ps1")
	}
	r, err := Locate()
	if err != nil {
		t.Fatalf("locate: %v", err)
	}
	if !strings.Contains(strings.ToLower(r.Java), "litagent") {
		t.Errorf("expected the bundled java, got %q", r.Java)
	}

	raw, err := os.ReadFile("../fb2/testdata/sample.fb2")
	if err != nil {
		t.Fatalf("read sample: %v", err)
	}
	book, err := fb2.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var buf bytes.Buffer
	if err := epub.Build(book, epub.Options{}, &buf); err != nil {
		t.Fatalf("build: %v", err)
	}
	file := t.TempDir() + "/book.epub"
	if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := Run(r.Java, r.Jar, file, 180*time.Second)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if rep.Fatal != 0 || rep.Error != 0 {
		t.Fatalf("validation failed: %d fatal, %d errors, issues %+v", rep.Fatal, rep.Error, rep.Issues)
	}
}
