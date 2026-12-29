package epubcheck

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func tinyRuntimeZip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"jre/bin/java.exe":        "java",
		"epubcheck/epubcheck.jar": "jar",
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUnpackRuntimeRepairsPartialCache(t *testing.T) {
	root := filepath.Join(t.TempDir(), "runtime")
	java := filepath.Join(root, "jre", "bin", "java.exe")
	if err := os.MkdirAll(filepath.Dir(java), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(java, []byte("stale java"), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := unpackRuntime(tinyRuntimeZip(t), root)
	if err != nil {
		t.Fatalf("unpackRuntime: %v", err)
	}
	if got, err := os.ReadFile(r.Java); err != nil || string(got) != "java" {
		t.Fatalf("java = %q, err=%v", got, err)
	}
	if got, err := os.ReadFile(r.Jar); err != nil || string(got) != "jar" {
		t.Fatalf("jar = %q, err=%v", got, err)
	}
}

func TestUnpackRuntimeConcurrent(t *testing.T) {
	root := filepath.Join(t.TempDir(), "runtime")
	data := tinyRuntimeZip(t)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := unpackRuntime(data, root)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent unpackRuntime: %v", err)
		}
	}
}

func TestUnpackRuntimeOwnsItsTempDirectory(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "runtime")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := unpackRuntime([]byte("not a zip"), root); err == nil {
		t.Fatal("expected invalid archive error")
	}
	matches, err := filepath.Glob(filepath.Join(parent, "."+filepath.Base(root)+".tmp-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary directories left behind: %v", matches)
	}
}
