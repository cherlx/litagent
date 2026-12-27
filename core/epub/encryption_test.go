package epub

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func newTestZipReader(t *testing.T, files map[string]string) *zip.Reader {
	t.Helper()
	data := zipEPUB(t, files)
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip reader: %v", err)
	}
	return zr
}

// TestHasDRM checks that font obfuscation listed in encryption.xml is not
// mistaken for DRM, while real content encryption is still rejected.
func TestHasDRM(t *testing.T) {
	const fontIDPF = `<e:EncryptedData><e:EncryptionMethod Algorithm="http://www.idpf.org/2008/embedding"/><e:CipherData><e:CipherReference URI="OPS/assets/fonts/HarryPotterFawkes.otf"/></e:CipherData></e:EncryptedData>`
	const fontAdobe = `<e:EncryptedData><e:EncryptionMethod Algorithm="http://ns.adobe.com/pdf/enc#RC"/><e:CipherData><e:CipherReference URI="OPS/fonts/serif.otf"/></e:CipherData></e:EncryptedData>`
	const aesContent = `<e:EncryptedData><e:EncryptionMethod Algorithm="http://www.w3.org/2001/04/xmlenc#aes256-cbc"/><e:CipherData><e:CipherReference URI="OPS/chapter1.xhtml"/></e:CipherData></e:EncryptedData>`
	const lcpContent = `<e:EncryptedData><e:EncryptionMethod Algorithm="http://www.readium.org/lcp"/><e:CipherData><e:CipherReference URI="OPS/chapter1.xhtml"/></e:CipherData></e:EncryptedData>`

	wrap := func(entries ...string) map[string]string {
		return map[string]string{
			"META-INF/encryption.xml": `<?xml version="1.0" encoding="UTF-8"?><c:encryption xmlns:c="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:e="http://www.w3.org/2001/04/xmlenc#">` + strings.Join(entries, "") + `</c:encryption>`,
		}
	}

	tests := []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"no encryption.xml", map[string]string{"mimetype": "application/epub+zip"}, false},
		{"IDPF font obfuscation", wrap(fontIDPF), false},
		{"Adobe font obfuscation", wrap(fontAdobe), false},
		{"mixed font obfuscation", wrap(fontIDPF, fontAdobe, fontIDPF), false},
		{"empty encryption.xml", map[string]string{"META-INF/encryption.xml": `<encryption/>`}, false},
		{"content AES encryption", wrap(aesContent), true},
		{"content LCP encryption", wrap(lcpContent), true},
		{"fonts plus encrypted content", wrap(fontIDPF, aesContent), true},
		{"malformed encryption.xml", map[string]string{"META-INF/encryption.xml": `<encryption><EncryptedData>`}, true},
		{"empty encryption.xml file", map[string]string{"META-INF/encryption.xml": ``}, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasDRM(newTestZipReader(t, tc.files)); got != tc.want {
				t.Errorf("hasDRM = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHasDRMZipEncryptedEntry(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	h := &zip.FileHeader{Name: "OEBPS/chapter1.xhtml", Method: zip.Store}
	h.Flags |= 0x1
	w, err := zw.CreateHeader(h)
	if err != nil {
		t.Fatalf("create header: %v", err)
	}
	if _, err := io.WriteString(w, "encrypted"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("zip reader: %v", err)
	}
	if !hasDRM(zr) {
		t.Error("hasDRM = false for ZIP-encrypted entry, want true")
	}
}

func fontObfuscatedEPUB(t *testing.T, encryptionXML string) map[string]string {
	t.Helper()
	return map[string]string{
		"META-INF/encryption.xml": encryptionXML,
		"META-INF/container.xml":  testContainerXML,
		"OEBPS/content.opf": `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="bookid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="bookid">urn:uuid:11111111-2222-3333-4444-555555555555</dc:identifier>
    <dc:title>Font Obfuscation Test</dc:title>
    <dc:language>en</dc:language>
  </metadata>
  <manifest>
    <item id="font" href="assets/fonts/serif.otf" media-type="application/vnd.ms-opentype"/>
    <item id="c1" href="text/ch1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine><itemref idref="c1"/></spine>
</package>`,
		"OEBPS/assets/fonts/serif.otf": "obfuscated font bytes",
		"OEBPS/text/ch1.xhtml": `<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><body><section><h1>Chapter 1</h1><p>Readable chapter text.</p></section></body></html>`,
	}
}

// TestParseAcceptsFontObfuscationOnly reproduces Enhanced Editions: the book
// declares encrypted fonts in encryption.xml, but its chapters are plain text.
func TestParseAcceptsFontObfuscationOnly(t *testing.T) {
	enc := `<?xml version="1.0" encoding="UTF-8"?><encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:e="http://www.w3.org/2001/04/xmlenc#"><e:EncryptedData><e:EncryptionMethod Algorithm="http://www.idpf.org/2008/embedding"/><e:CipherData><e:CipherReference URI="OEBPS/assets/fonts/serif.otf"/></e:CipherData></e:EncryptedData></encryption>`
	book, err := Parse(bytes.NewReader(zipEPUB(t, fontObfuscatedEPUB(t, enc))))
	if err != nil {
		t.Fatalf("font-obfuscated EPUB must be accepted, got: %v", err)
	}
	if len(book.Bodies) != 1 || len(book.Bodies[0].Sections) != 1 {
		t.Fatalf("unexpected structure: bodies=%d", len(book.Bodies))
	}
	if got := plainBlocks(book.Bodies[0].Sections[0].Content); got != "Readable chapter text." {
		t.Errorf("chapter text = %q", got)
	}
}

// TestParseRejectsEncryptedContent guards real DRM: encryption.xml with a
// non-font algorithm must still stop parsing.
func TestParseRejectsEncryptedContent(t *testing.T) {
	enc := `<?xml version="1.0" encoding="UTF-8"?><encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:e="http://www.w3.org/2001/04/xmlenc#"><e:EncryptedData><e:EncryptionMethod Algorithm="http://www.w3.org/2001/04/xmlenc#aes256-cbc"/><e:CipherData><e:CipherReference URI="OEBPS/text/ch1.xhtml"/></e:CipherData></e:EncryptedData></encryption>`
	_, err := Parse(bytes.NewReader(zipEPUB(t, fontObfuscatedEPUB(t, enc))))
	if !errors.Is(err, ErrDRMProtected) {
		t.Fatalf("err = %v, want ErrDRMProtected", err)
	}
}
