package epubcheck

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// runtimeVersion is both the epubcheck version and the cache directory name.
const runtimeVersion = "5.3.0"

// Runner is a located epubcheck installation.
type Runner struct {
	Java string
	Jar  string
}

// Locate finds a usable epubcheck, preferring the embedded runtime. When it
// returns ErrUnavailable the caller should hide the validation action.
func Locate() (*Runner, error) {
	if len(bundled) > 0 {
		if r, err := unpackBundled(); err == nil {
			return r, nil
		}
	}
	for _, candidate := range externalCandidates() {
		if r, ok := checkJar(candidate); ok {
			return r, nil
		}
	}
	return nil, ErrUnavailable
}

// externalCandidates lists jars supplied by the user or sitting next to the
// app, in priority order.
func externalCandidates() []string {
	var out []string
	if v := strings.TrimSpace(os.Getenv("LITAGENT_EPUBCHECK")); v != "" {
		if info, err := os.Stat(v); err == nil && info.IsDir() {
			out = append(out, filepath.Join(v, "epubcheck.jar"))
		} else {
			out = append(out, v)
		}
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		out = append(out,
			filepath.Join(dir, "epubcheck", "epubcheck.jar"),
			filepath.Join(dir, "tools", "epubcheck", "epubcheck.jar"),
		)
	}
	if p, err := exec.LookPath("epubcheck"); err == nil {
		out = append(out, p)
	}
	return out
}

func checkJar(jar string) (*Runner, bool) {
	if _, err := os.Stat(jar); err != nil {
		return nil, false
	}
	java, err := exec.LookPath("java")
	if err != nil {
		return nil, false
	}
	return &Runner{Java: java, Jar: jar}, true
}

// unpackMu serializes cache checks and extraction inside this process, so two
// concurrent validations cannot race on the same temporary directory.
var unpackMu sync.Mutex

// unpackBundled expands the embedded runtime once per version into the user
// cache directory and returns the java/epubcheck pair inside it.
func unpackBundled() (*Runner, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	return unpackRuntime(bundled, filepath.Join(dir, "litagent", "runtime", runtimeVersion))
}

func fileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

// unpackRuntime returns the java/epubcheck pair under root, re-extracting data
// whenever either file is missing (for example after a partially cleaned cache).
func unpackRuntime(data []byte, root string) (*Runner, error) {
	unpackMu.Lock()
	defer unpackMu.Unlock()

	java := filepath.Join(root, "jre", "bin", "java.exe")
	jar := filepath.Join(root, "epubcheck", "epubcheck.jar")
	if !fileExists(java) || !fileExists(jar) {
		if err := extract(data, root); err != nil {
			return nil, err
		}
	}
	if !fileExists(java) {
		return nil, os.ErrNotExist
	}
	if !fileExists(jar) {
		return nil, os.ErrNotExist
	}
	return &Runner{Java: java, Jar: jar}, nil
}

// extract expands a zip into dir, writing into a unique temporary sibling first
// so a half-written runtime is never reused.
func extract(data []byte, dir string) (err error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, "."+filepath.Base(dir)+".tmp-*")
	if err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			_ = os.RemoveAll(tmp)
		}
	}()
	for _, f := range zr.File {
		target := filepath.Join(tmp, filepath.FromSlash(f.Name))
		rel, relErr := filepath.Rel(tmp, target)
		if relErr != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
			return os.ErrInvalid
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			rc.Close()
			return err
		}
		if _, err := io.Copy(out, rc); err != nil {
			out.Close()
			rc.Close()
			return err
		}
		if err := out.Close(); err != nil {
			rc.Close()
			return err
		}
		rc.Close()
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.Rename(tmp, dir); err != nil {
		return err
	}
	done = true
	return nil
}
