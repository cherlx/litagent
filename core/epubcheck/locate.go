package epubcheck

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// unpackBundled expands the embedded runtime once per version into the user
// cache directory and returns the java/epubcheck pair inside it.
func unpackBundled() (*Runner, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	root := filepath.Join(dir, "litagent", "runtime", runtimeVersion)
	java := filepath.Join(root, "jre", "bin", "java.exe")
	jar := filepath.Join(root, "epubcheck", "epubcheck.jar")
	if _, err := os.Stat(java); err != nil {
		if err := extract(bundled, root); err != nil {
			return nil, err
		}
	}
	if _, err := os.Stat(java); err != nil {
		return nil, err
	}
	if _, err := os.Stat(jar); err != nil {
		return nil, err
	}
	return &Runner{Java: java, Jar: jar}, nil
}

// extract expands a zip into dir, writing into a temporary sibling first so a
// half-written runtime is never reused.
func extract(data []byte, dir string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	tmp := dir + ".tmp"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	for _, f := range zr.File {
		target := filepath.Join(tmp, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(target, tmp+string(os.PathSeparator)) {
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
		out.Close()
		rc.Close()
	}
	_ = os.RemoveAll(dir)
	return os.Rename(tmp, dir)
}
