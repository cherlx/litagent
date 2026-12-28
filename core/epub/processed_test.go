package epub

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"litagent/core/model"
)

func stampBook() *model.Book {
	return &model.Book{
		Meta: model.Metadata{Title: "Книга", Lang: "ru"},
		Bodies: []*model.Body{{Sections: []*model.Section{{
			ID:      "ch1",
			Content: []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Текст."}}}},
		}}}},
	}
}

// Build stamps the package metadata with litagent:processed = "<version>;<date>",
// and Parse reads it back into Meta.ProcessedBy.
func TestLitagentStampWrittenAndParsed(t *testing.T) {
	opts := Options{Version: "v9.9.9"}
	files := readEPUBOpts(t, stampBook(), opts)
	opf := files["OEBPS/content.opf"]
	want := `<meta name="litagent:processed" content="v9.9.9;` + time.Now().UTC().Format("2006-01-02") + `"/>`
	if !strings.Contains(opf, want) {
		t.Errorf("opf missing stamp %q:\n%s", want, opf)
	}

	var buf bytes.Buffer
	if err := Build(stampBook(), opts, &buf); err != nil {
		t.Fatalf("build: %v", err)
	}
	parsed, err := Parse(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	parts := strings.Split(parsed.Meta.ProcessedBy, ";")
	if len(parts) != 2 || parts[0] != "v9.9.9" || len(parts[1]) != len("2006-01-02") {
		t.Errorf("ProcessedBy = %q, want v9.9.9;<YYYY-MM-DD>", parsed.Meta.ProcessedBy)
	}
}

// Without an explicit version the stamp is still written, marked "dev".
func TestLitagentStampDefaultVersion(t *testing.T) {
	files := readEPUB(t, stampBook())
	if !strings.Contains(files["OEBPS/content.opf"], `<meta name="litagent:processed" content="dev;`) {
		t.Errorf("opf missing dev stamp:\n%s", files["OEBPS/content.opf"])
	}
}

// A nbsp in the text must survive Build → Parse: the builder writes U+00A0 and
// the parser must not collapse it into a plain space. Otherwise the nbsp rules
// fire again on a processed EPUB and the editor shows phantom edits.
func TestNbspPreservedOnReopen(t *testing.T) {
	book := &model.Book{
		Meta: model.Metadata{Title: "Книга", Lang: "ru"},
		Bodies: []*model.Body{{Sections: []*model.Section{{
			ID: "ch1",
			Content: []model.Block{&model.Paragraph{Inlines: []model.Inline{
				&model.Text{Value: "в\u00a0лесу  и  к\u00a0дому"},
			}}},
		}}}},
	}
	files := readEPUB(t, book)
	if chap := files["OEBPS/text/chap_0001.xhtml"]; !strings.Contains(chap, "в\u00a0лесу") {
		t.Fatalf("builder lost nbsp:\n%s", chap)
	}
	parsed := parseTestEPUB(t, files)
	if got, want := plainBlocks(parsed.Bodies[0].Sections[0].Content), "в\u00a0лесу и к\u00a0дому"; got != want {
		t.Errorf("reopened text = %q, want %q", got, want)
	}
}
