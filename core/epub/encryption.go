package epub

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"strings"
)

const (
	// Font obfuscation algorithms from the EPUB spec. They only scramble
	// embedded fonts and do not protect the book's text, so they are not DRM.
	idpfFontObfuscation  = "http://www.idpf.org/2008/embedding"
	adobeFontObfuscation = "http://ns.adobe.com/pdf/enc#RC"

	// maxEncryptionXMLSize bounds META-INF/encryption.xml; anything larger is
	// treated as content protection instead of being read into memory.
	maxEncryptionXMLSize = 1 << 20
)

type encryptionXML struct {
	EncryptedData []struct {
		EncryptionMethod struct {
			Algorithm string `xml:"Algorithm,attr"`
		} `xml:"EncryptionMethod"`
	} `xml:"EncryptedData"`
}

// hasDRM reports whether an EPUB has content protection that prevents reading.
//
// META-INF/encryption.xml alone is not proof of DRM: Apple iBooks and other
// EPUB 3 producers list obfuscated fonts there (IDPF or Adobe embedding).
// Such books are readable and supported, especially since litagent drops
// embedded fonts when rebuilding. Real DRM uses other algorithms or ZIP-level
// encryption; a malformed encryption.xml is rejected conservatively.
func hasDRM(zr *zip.Reader) bool {
	for _, f := range zr.File {
		if f.Flags&0x1 != 0 {
			return true
		}
		if !strings.EqualFold(f.Name, "META-INF/encryption.xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return true
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxEncryptionXMLSize+1))
		rc.Close()
		if err != nil || len(data) > maxEncryptionXMLSize {
			return true
		}
		return encryptionHasDRM(data)
	}
	return false
}

// encryptionHasDRM checks the algorithms listed in encryption.xml. The EPUB
// font obfuscation algorithms are allowed; every other algorithm means the
// content itself is encrypted.
func encryptionHasDRM(data []byte) bool {
	var enc encryptionXML
	if err := xml.Unmarshal(data, &enc); err != nil {
		return true
	}
	for _, ed := range enc.EncryptedData {
		switch strings.TrimSpace(ed.EncryptionMethod.Algorithm) {
		case idpfFontObfuscation, adobeFontObfuscation:
			continue
		default:
			return true
		}
	}
	return false
}
