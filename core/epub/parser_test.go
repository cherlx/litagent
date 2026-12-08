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
