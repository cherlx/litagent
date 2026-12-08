package epubcheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// ErrUnavailable means no usable epubcheck runtime was found on this machine.
var ErrUnavailable = errors.New("epubcheck недоступен: нет Java или epubcheck.jar")

// Issue is one validator message.
type Issue struct {
	Severity string `json:"severity"`
	ID       string `json:"id"`
	Message  string `json:"message"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
}

// Report summarises one validation run.
type Report struct {
	Version string  `json:"version"`
	File    string  `json:"file"`
	Fatal   int     `json:"fatal"`
	Error   int     `json:"error"`
	Warning int     `json:"warning"`
	Usage   int     `json:"usage"`
	Issues  []Issue `json:"issues"`
}

// jsonReport mirrors the subset of epubcheck's --json output we consume.
type jsonReport struct {
	Messages []struct {
		Severity  string `json:"severity"`
		ID        string `json:"id"`
		Message   string `json:"message"`
		Locations []struct {
			Path   string `json:"path"`
			Line   int    `json:"line"`
			Column int    `json:"column"`
		} `json:"locations"`
	} `json:"messages"`
	Checker struct {
		CheckerVersion string `json:"checkerVersion"`
		NFatal         int    `json:"nFatal"`
		NError         int    `json:"nError"`
		NWarning       int    `json:"nWarning"`
		NUsage         int    `json:"nUsage"`
	} `json:"checker"`
}

// ParseReport converts the --json output of epubcheck into a Report.
func ParseReport(data []byte) (*Report, error) {
	var raw jsonReport
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("разбор отчёта epubcheck: %w", err)
	}
	r := &Report{
		Version: raw.Checker.CheckerVersion,
		Fatal:   raw.Checker.NFatal,
		Error:   raw.Checker.NError,
		Warning: raw.Checker.NWarning,
		Usage:   raw.Checker.NUsage,
	}
	for _, m := range raw.Messages {
		issue := Issue{Severity: m.Severity, ID: m.ID, Message: m.Message}
		if len(m.Locations) > 0 {
			issue.Path = m.Locations[0].Path
			issue.Line = m.Locations[0].Line
			issue.Column = m.Locations[0].Column
		}
		r.Issues = append(r.Issues, issue)
	}
	return r, nil
}

// Run validates file with the given java executable and epubcheck jar.
func Run(javaExe, jar, file string, timeout time.Duration) (*Report, error) {
	tmp, err := os.CreateTemp("", "litagent-epubcheck-*.json")
	if err != nil {
		return nil, err
	}
	out := tmp.Name()
	tmp.Close()
	defer os.Remove(out)

	cmd := exec.Command(javaExe, "-jar", jar, file, "--json", out)
	cmd.Env = append(os.Environ(), "JAVA_TOOL_OPTIONS=")
	if err := runWithTimeout(cmd, timeout); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return nil, fmt.Errorf("epubcheck не создал отчёт: %w", err)
	}
	r, err := ParseReport(data)
	if err != nil {
		return nil, err
	}
	r.File = file
	return r, nil
}

func runWithTimeout(cmd *exec.Cmd, timeout time.Duration) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		<-done
		return errors.New("epubcheck не ответил вовремя")
	case err := <-done:
		// epubcheck exits non-zero when it finds problems; that is not a
		// failure of the run itself.
		if _, ok := err.(*exec.ExitError); ok {
			return nil
		}
		return err
	}
}
