package epubcheck

import (
	"os"
	"testing"
)

func TestParseReport(t *testing.T) {
	data, err := os.ReadFile("testdata/report.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	r, err := ParseReport(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if r.Version != "5.3.0" {
		t.Errorf("version = %q", r.Version)
	}
	if r.Fatal != 1 || r.Error != 22 || r.Warning != 0 || r.Usage != 0 {
		t.Errorf("counts = fatal %d, error %d, warning %d, usage %d",
			r.Fatal, r.Error, r.Warning, r.Usage)
	}
	if len(r.Issues) != 23 {
		t.Fatalf("issues = %d, want 23", len(r.Issues))
	}
	last := r.Issues[len(r.Issues)-1]
	if last.Severity != "FATAL" || last.ID != "RSC-002" || last.Message == "" {
		t.Errorf("last issue = %+v", last)
	}
	if r.Issues[0].Path == "" || r.Issues[0].Line == 0 {
		t.Errorf("location not parsed: %+v", r.Issues[0])
	}
}
