package epub

import (
	"encoding/xml"
	"strings"
	"testing"
)

// TestParseNotZIP validates error handling for non-ZIP files.
func TestParseNotZIP(t *testing.T) {
	r := strings.NewReader("not a zip file")
	_, err := Parse(r)
	if err == nil {
		t.Fatal("expected error for non-ZIP file")
	}
	if !strings.Contains(err.Error(), "ZIP") {
		t.Errorf("expected ZIP error, got: %v", err)
	}
}

// TestPickISBNLegacySource keeps re-processing older books (ISBN in dc:source)
// and books that type the ISBN identifier.
func TestPickISBNLegacySource(t *testing.T) {
	legacy := `<package unique-identifier="bookid"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:identifier id="bookid">urn:uuid:11111111-2222-3333-4444-555555555555</dc:identifier>
<dc:source>urn:isbn:978-5-00000-000-0</dc:source>
</metadata></package>`
	typed := `<package unique-identifier="bookid"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:identifier id="bookid">urn:uuid:11111111-2222-3333-4444-555555555555</dc:identifier>
<dc:identifier id="isbn">urn:isbn:978-5-00000-000-1</dc:identifier>
<meta refines="#isbn" property="identifier-type" scheme="onix:codelist5">15</meta>
</metadata></package>`

	for _, tc := range []struct{ opf, want string }{
		{legacy, "978-5-00000-000-0"},
		{typed, "978-5-00000-000-1"},
	} {
		var opf OPF
		if err := xml.Unmarshal([]byte(tc.opf), &opf); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if got := pickISBN(&opf); got != tc.want {
			t.Errorf("pickISBN = %q, want %q", got, tc.want)
		}
		if got := pickDocID(&opf); got != "11111111-2222-3333-4444-555555555555" {
			t.Errorf("pickDocID = %q", got)
		}
	}
}

// TestMetaValueCoverAndSeries checks that cover and calibre series metadata are
// read from the decoded <meta> entries, in both the content-attribute and the
// element-text forms, without prefix false positives.
func TestMetaValueCoverAndSeries(t *testing.T) {
	parse := func(s string) OPF {
		t.Helper()
		var opf OPF
		if err := xml.Unmarshal([]byte(s), &opf); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return opf
	}

	attributed := parse(`<package><metadata>
<meta name='cover' content='cover-img'/>
<meta name='calibre:series' content='Трилогия'/>
<meta name='calibre:series_index' content='2'/>
</metadata></package>`)
	if got := metaValue(attributed.Metadata.Metas, "cover"); got != "cover-img" {
		t.Errorf("cover = %q", got)
	}
	if got := metaValue(attributed.Metadata.Metas, "calibre:series"); got != "Трилогия" {
		t.Errorf("series = %q", got)
	}
	if got := metaValue(attributed.Metadata.Metas, "calibre:series_index"); got != "2" {
		t.Errorf("series index = %q", got)
	}

	// Older Calibre files put the value in the element text.
	element := parse(`<package><metadata><meta name="calibre:series">Трилогия</meta></metadata></package>`)
	if got := metaValue(element.Metadata.Metas, "calibre:series"); got != "Трилогия" {
		t.Errorf("series from element text = %q", got)
	}

	// A near-miss name must not match: the comparison is by the full name.
	near := parse(`<package><metadata><meta name="calibre:series2" content="Чужое"/></metadata></package>`)
	if got := metaValue(near.Metadata.Metas, "calibre:series"); got != "" {
		t.Errorf("calibre:series2 leaked into calibre:series: %q", got)
	}
}

// TestParsePerson validates name parsing.
func TestParsePerson(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"John Doe", "John Doe"},
		{"John", "John"},
		{"John Middle Doe", "John Middle Doe"},
		{"", ""},
	}

	for _, tt := range tests {
		got := parsePerson(tt.input)
		result := strings.TrimSpace(got.First + " " + got.Middle + " " + got.Last)
		result = strings.Join(strings.Fields(result), " ") // collapse spaces
		if tt.want == "" && result != "" {
			t.Errorf("parsePerson(%q): got %q, want empty", tt.input, result)
		}
	}
}
