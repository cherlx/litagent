package main

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"litagent/core/epub"
	"litagent/core/model"
	"litagent/core/rules"
)

func TestSplitName(t *testing.T) {
	cases := []struct {
		in                  string
		first, middle, last string
	}{
		{"Толстой", "", "", "Толстой"},
		{"Лев Толстой", "Лев", "", "Толстой"},
		{"Лев Николаевич Толстой", "Лев", "Николаевич", "Толстой"},
	}
	for _, c := range cases {
		p := splitName(c.in)
		if p.First != c.first || p.Middle != c.middle || p.Last != c.last {
			t.Errorf("splitName(%q) = %+v, want %s/%s/%s", c.in, p, c.first, c.middle, c.last)
		}
	}
}

func TestCleanTitleTags(t *testing.T) {
	cases := map[string]string{
		"Волоколамское шоссе [litres]": "Волоколамское шоссе",
		"Книга {fb2}":      "Книга",
		"[Серия] Название": "Название",
		"Просто название":  "Просто название",
		"Название litres":  "Название",
	}
	a := NewApp()
	for in, want := range cases {
		if got := a.CleanTitleTags(in); got != want {
			t.Errorf("CleanTitleTags(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPersonFormatting(t *testing.T) {
	ps := []model.Person{
		{First: "Лев", Last: "Толстой"},
		{First: " Иван ", Middle: "Петрович", Last: "Петров"},
		{Nick: "tester"},
		{First: " ", Nick: ""},
	}
	if got := personDisplayName(ps[1]); got != "Иван Петрович Петров" {
		t.Errorf("personDisplayName = %q", got)
	}
	if got := personDisplayName(ps[2]); got != "tester" {
		t.Errorf("nick fallback = %q", got)
	}
	if got := personDisplayName(ps[3]); got != "" {
		t.Errorf("empty person = %q", got)
	}
	if got, want := personsToText(ps), "Лев Толстой\nИван Петрович Петров\ntester"; got != want {
		t.Errorf("personsToText = %q, want %q", got, want)
	}
}

func TestAnnotationText(t *testing.T) {
	book := &model.Book{Meta: model.Metadata{Annotation: []model.Block{
		&model.Paragraph{Inlines: []model.Inline{
			&model.Text{Value: "Первая "},
			&model.Styled{Children: []model.Inline{&model.Text{Value: "строка"}}},
		}},
		&model.Subtitle{Inlines: []model.Inline{&model.Text{Value: "Подзаголовок"}}},
	}}}
	if got, want := annotationText(book), "Первая строка\nПодзаголовок"; got != want {
		t.Errorf("annotationText = %q, want %q", got, want)
	}
	if got := annotationText(&model.Book{}); got != "" {
		t.Errorf("empty annotation = %q", got)
	}
}

func TestMetadataWrappers(t *testing.T) {
	empty := NewApp()
	if _, err := empty.GetMetadata(); err == nil {
		t.Error("GetMetadata without a book: expected an error")
	}
	if got := empty.CleanTitleTags("Книга [litres]"); got != "Книга" {
		t.Errorf("CleanTitleTags = %q", got)
	}

	a := NewApp()
	if _, err := a.loadPath(sampleFB2); err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	meta, err := a.GetMetadata()
	if err != nil {
		t.Fatalf("GetMetadata: %v", err)
	}
	if meta.Title != "Пример книги" || meta.Authors != "Лев Толстой" {
		t.Errorf("metadata = %+v", meta)
	}
	if meta.Annotation == "" || meta.Keywords == "" {
		t.Errorf("annotation/keywords lost: %+v", meta)
	}
}

// TestMetaEditAppliedOnExport edits metadata and verifies the resulting EPUB OPF
// reflects the edits while a.book stays untouched.
func TestMetaEditAppliedOnExport(t *testing.T) {
	a := NewApp()
	a.path = sampleFB2
	if _, err := a.run(rules.DefaultApplyIDs()); err != nil {
		t.Fatalf("run: %v", err)
	}
	origTitle := a.book.Meta.Title

	if err := a.SetMetadata(MetaEdit{
		Title:      "Чистое название",
		Authors:    "Иван Петров",
		Lang:       "ru",
		Publisher:  "Моё издательство",
		Date:       "2026",
		ISBN:       "9781234567890",
		Keywords:   "война, история",
		SeriesName: "", // cleared → no series
		Annotation: "Краткое описание.",
	}); err != nil {
		t.Fatal(err)
	}

	opf := buildOPF(t, a)

	for _, want := range []string{
		"<dc:title>Чистое название</dc:title>",
		"<dc:creator", "Иван Петров",
		"Петров, Иван", // file-as
		"<dc:publisher>Моё издательство</dc:publisher>",
		"<dc:date>2026</dc:date>",
		"urn:isbn:9781234567890",
		"<dc:subject>война</dc:subject>",
		"<dc:subject>история</dc:subject>",
		"Краткое описание.",
	} {
		if !strings.Contains(opf, want) {
			t.Errorf("OPF missing %q", want)
		}
	}
	if strings.Contains(opf, "belongs-to-collection") {
		t.Error("series should be absent after clearing SeriesName")
	}
	// Original book untouched.
	if a.book.Meta.Title != origTitle {
		t.Errorf("a.book mutated: title = %q, want %q", a.book.Meta.Title, origTitle)
	}
}

// buildOPF exports the prepared book to an in-memory EPUB and returns content.opf.
func buildOPF(t *testing.T, a *App) string {
	t.Helper()
	var buf bytes.Buffer
	if err := epub.Build(a.prepareExportBook(a.book), epub.Options{}, &buf); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, zf := range zr.File {
		if strings.HasSuffix(zf.Name, "content.opf") {
			rc, _ := zf.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			return string(b)
		}
	}
	t.Fatal("content.opf not found")
	return ""
}
