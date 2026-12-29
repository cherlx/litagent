package epub

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func zipWithChapter(t *testing.T, chapter string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{
		"META-INF/container.xml": `<?xml version="1.0"?><container><rootfiles><rootfile full-path="OEBPS/content.opf"/></rootfiles></container>`,
		"OEBPS/content.opf":      `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Limit</dc:title><dc:language>en</dc:language></metadata><manifest><item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="ch1"/></spine></package>`,
		"OEBPS/ch1.xhtml":        `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>` + chapter + `</p></body></html>`,
	}
	for name, body := range files {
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

func TestParseRejectsOversizedEntry(t *testing.T) {
	oldEntry, oldTotal := maxEPUBEntryBytes, maxEPUBTotalBytes
	maxEPUBEntryBytes, maxEPUBTotalBytes = 512, 1<<20
	t.Cleanup(func() { maxEPUBEntryBytes, maxEPUBTotalBytes = oldEntry, oldTotal })

	raw := zipWithChapter(t, strings.Repeat("a", 2000))
	if _, err := Parse(bytes.NewReader(raw)); err == nil || !strings.Contains(err.Error(), "велика") {
		t.Fatalf("Parse with oversized chapter = %v, want size error", err)
	}
}

func TestParseRejectsOversizedInput(t *testing.T) {
	oldInput := maxEPUBInputBytes
	maxEPUBInputBytes = 32
	t.Cleanup(func() { maxEPUBInputBytes = oldInput })

	raw := zipWithChapter(t, "text")
	if _, err := Parse(bytes.NewReader(raw)); err == nil || !strings.Contains(err.Error(), "размер") {
		t.Fatalf("Parse with oversized input = %v, want size error", err)
	}
}

func TestParseRejectsOversizedTotal(t *testing.T) {
	oldTotal := maxEPUBTotalBytes
	maxEPUBTotalBytes = 600
	t.Cleanup(func() { maxEPUBTotalBytes = oldTotal })

	// container.xml + OPF fit into the budget; the chapter does not.
	raw := zipWithChapter(t, strings.Repeat("a", 200))
	if _, err := Parse(bytes.NewReader(raw)); err == nil || !strings.Contains(err.Error(), "лимит") {
		t.Fatalf("Parse with oversized total = %v, want total-limit error", err)
	}
}
