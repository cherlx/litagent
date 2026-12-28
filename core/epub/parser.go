// Package epub parses EPUB files into the format-neutral model.Book.
//
// EPUB is a ZIP archive containing an OPF manifest and XHTML chapters.
// This parser supports EPUB 2.0 and 3.0, extracting metadata, structure,
// inline formatting, popup footnotes and images into model.Book, so a book
// exported by this app can be opened again without losing its layout.
package epub

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"litagent/core/model"
)

// ErrNotEPUB is returned when the file is not a valid EPUB.
var ErrNotEPUB = errors.New("epub: not a valid EPUB file")

// ErrDRMProtected is returned when the EPUB is encrypted.
var ErrDRMProtected = errors.New("epub: файл защищён DRM и не может быть открыт")

// Parse reads an EPUB document and returns the parsed Book.
func Parse(r io.Reader) (*model.Book, error) {
	// Read entire EPUB into memory for ZIP parsing
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("epub: не является ZIP архивом: %w", err)
	}

	// Check for DRM encryption
	if hasDRM(zr) {
		return nil, ErrDRMProtected
	}

	// Find OPF file path from container.xml
	opfPath, err := findOPFPath(zr)
	if err != nil {
		return nil, err
	}

	// Parse OPF for metadata and structure
	opf, err := parseOPF(zr, opfPath)
	if err != nil {
		return nil, err
	}
	opfDir := path.Dir(opfPath)
	navTitles := parseNavTitles(zr, opf, opfDir)

	book := &model.Book{}
	applyMetadata(&book.Meta, opf)

	// Parse authors
	for _, creator := range opf.Metadata.Creators {
		if p := parsePerson(creator); p != (model.Person{}) {
			book.Meta.Authors = append(book.Meta.Authors, p)
		}
	}

	// Parse translators. EPUB3 puts the role in a refines meta element, EPUB2
	// may use a role attribute; accept both.
	roles := metaRoles(opf)
	for _, c := range opf.Metadata.Contributors {
		role := strings.ToLower(strings.TrimSpace(c.Role))
		if role == "" {
			role = strings.ToLower(roles[c.ID])
		}
		if strings.Contains(role, "trl") || strings.Contains(role, "translator") {
			if p := parsePerson(c.Value); p != (model.Person{}) {
				book.Meta.Translators = append(book.Meta.Translators, p)
			}
		}
	}

	// Parse series from calibre metadata
	if opf.Metadata.SeriesName != "" {
		book.Meta.Sequence = &model.Sequence{
			Name:   opf.Metadata.SeriesName,
			Number: opf.Metadata.SeriesIndex,
		}
	}

	// Collect every image binary (not just the cover) and index them by path.
	images := loadImages(zr, opf, opfDir)
	book.Binaries = images.binaries
	coverID := strings.TrimSpace(opf.Metadata.CoverID)
	if coverID == "" {
		// EPUB3 books often mark the cover only in the manifest.
		for _, it := range opf.Manifest.Items {
			if strings.Contains(it.Properties, "cover-image") {
				coverID = it.ID
				break
			}
		}
	}
	if coverID != "" && images.ids[coverID] {
		book.Meta.CoverHref = coverID
	}

	// Guide tells us which spine document is the cover (and, in EPUB2, the
	// notes page) so they are not mistaken for regular chapters.
	coverPath := guidePath(opf, "cover", opfDir)
	notesPath := guidePath(opf, "notes", opfDir)

	// Parse spine (chapters in reading order)
	body := model.Body{Name: "main"}
	notes := &model.Body{Name: "notes"}
	out := &parseOutput{noteIDs: map[string]bool{}, seenNotes: map[string]bool{}}

	for _, itemref := range opf.Spine.Items {
		item := findManifestItem(opf, itemref.IDRef)
		if item == nil || !isXHTMLType(item.MediaType) {
			continue
		}
		if strings.Contains(item.Properties, "nav") {
			continue
		}

		chapterPath := path.Clean(path.Join(opfDir, unescapePath(stripQuery(item.Href))))
		if chapterPath == coverPath {
			continue
		}

		doc, ok := parseXHTMLDoc(zr, chapterPath, images, chapterPath == notesPath, out)
		if !ok {
			// Skip broken chapters gracefully
			continue
		}
		if isCoverDoc(doc, book.Meta.CoverHref) {
			continue
		}
		if chapterPath != notesPath {
			applyNavTitle(doc.sections, navTitles[chapterPath])
		}
		body.Sections = append(body.Sections, doc.sections...)
		notes.Sections = append(notes.Sections, doc.notes...)
	}

	book.Bodies = []*model.Body{&body}
	if len(notes.Sections) > 0 {
		book.Notes = notes
	}

	// Links to a parsed footnote become popup noterefs even when the source
	// did not mark them with epub:type="noteref" (EPUB2 books often don't).
	for _, l := range out.links {
		if !l.Note && strings.HasPrefix(l.Href, "#") && out.noteIDs[l.Href[1:]] {
			l.Note = true
		}
	}

	book.Normalize()
	return book, nil
}

// OPF types ---------------------------------------------------------------

type opfItem struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	MediaType  string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
}

type opfMeta struct {
	Refines  string `xml:"refines,attr"`
	Property string `xml:"property,attr"`
	Scheme   string `xml:"scheme,attr"`
	Name     string `xml:"name,attr"`
	Content  string `xml:"content,attr"`
	Value    string `xml:",chardata"`
}

type opfIdentifier struct {
	ID     string `xml:"id,attr"`
	Scheme string `xml:"scheme,attr"`
	Value  string `xml:",chardata"`
}

type opfContributor struct {
	ID    string `xml:"id,attr"`
	Role  string `xml:"role,attr"`
	Value string `xml:",chardata"`
}

type opfGuideRef struct {
	Type  string `xml:"type,attr"`
	Title string `xml:"title,attr"`
	Href  string `xml:"href,attr"`
}

// OPF represents the EPUB package document structure.
type OPF struct {
	UniqueIdentifier string `xml:"unique-identifier,attr"`

	Metadata struct {
		Title        string           `xml:"title"`
		Language     string           `xml:"language"`
		Publisher    string           `xml:"publisher"`
		Date         string           `xml:"date"`
		CoverID      string           `xml:"-"`
		SeriesName   string           `xml:"-"`
		SeriesIndex  string           `xml:"-"`
		ProcessedBy  string           `xml:"-"`
		Creators     []string         `xml:"creator"`
		Contributors []opfContributor `xml:"contributor"`
		Identifiers  []opfIdentifier  `xml:"identifier"`
		Sources      []string         `xml:"source"`
		Subjects     []string         `xml:"subject"`
		Descriptions []string         `xml:"description"`
		Metas        []opfMeta        `xml:"meta"`
	} `xml:"metadata"`

	Manifest struct {
		Items []opfItem `xml:"item"`
	} `xml:"manifest"`

	Spine struct {
		Items []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`

	Guide struct {
		References []opfGuideRef `xml:"reference"`
	} `xml:"guide"`
}

// findOPFPath reads META-INF/container.xml to find the OPF file path.
func findOPFPath(zr *zip.Reader) (string, error) {
	for _, f := range zr.File {
		if strings.ToLower(f.Name) == "meta-inf/container.xml" {
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			defer rc.Close()

			var container struct {
				Rootfiles struct {
					Rootfile []struct {
						FullPath string `xml:"full-path,attr"`
					} `xml:"rootfile"`
				} `xml:"rootfiles"`
			}

			if err := xml.NewDecoder(rc).Decode(&container); err != nil {
				return "", fmt.Errorf("epub: ошибка парсинга container.xml: %w", err)
			}

			if len(container.Rootfiles.Rootfile) == 0 {
				return "", ErrNotEPUB
			}

			return container.Rootfiles.Rootfile[0].FullPath, nil
		}
	}
	return "", ErrNotEPUB
}

// parseOPF reads and parses the OPF file.
func parseOPF(zr *zip.Reader, opfPath string) (*OPF, error) {
	for _, f := range zr.File {
		if f.Name == opfPath {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()

			data, err := io.ReadAll(rc)
			if err != nil {
				return nil, err
			}

			var opf OPF
			dec := xml.NewDecoder(bytes.NewReader(data))
			dec.Strict = false
			if err := dec.Decode(&opf); err != nil {
				return nil, fmt.Errorf("epub: ошибка парсинга OPF: %w", err)
			}

			// Cover and series live in <meta name=…> entries, which the decoder
			// has already collected: no need to sniff the raw XML.
			opf.Metadata.CoverID = metaValue(opf.Metadata.Metas, "cover")
			opf.Metadata.SeriesName = metaValue(opf.Metadata.Metas, "calibre:series")
			opf.Metadata.SeriesIndex = metaValue(opf.Metadata.Metas, "calibre:series_index")
			opf.Metadata.ProcessedBy = metaValue(opf.Metadata.Metas, "litagent:processed")

			return &opf, nil
		}
	}
	return nil, fmt.Errorf("epub: OPF файл не найден: %s", opfPath)
}

// applyMetadata copies dc:* fields into the model metadata.
func applyMetadata(m *model.Metadata, opf *OPF) {
	m.Title = strings.TrimSpace(opf.Metadata.Title)
	m.Lang = strings.TrimSpace(opf.Metadata.Language)
	m.Publisher = strings.TrimSpace(opf.Metadata.Publisher)
	m.Date = strings.TrimSpace(opf.Metadata.Date)
	m.ProcessedBy = strings.TrimSpace(opf.Metadata.ProcessedBy)
	m.ISBN = pickISBN(opf)
	m.DocID = pickDocID(opf)
	for _, s := range opf.Metadata.Subjects {
		if s = strings.TrimSpace(s); s != "" {
			m.Keywords = append(m.Keywords, s)
		}
	}
	if d := strings.TrimSpace(strings.Join(opf.Metadata.Descriptions, "\n\n")); d != "" {
		m.Annotation = []model.Block{
			&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: d}}},
		}
	}
}

var uuidRe = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// pickDocID returns the publication identifier, preferring the element named by
// package@unique-identifier, so re-exporting an EPUB keeps the same
// dc:identifier. The urn:uuid: prefix is stripped (the builder re-adds it).
func pickDocID(opf *OPF) string {
	unique := strings.TrimSpace(opf.UniqueIdentifier)
	var fallback string
	for _, id := range opf.Metadata.Identifiers {
		t := strings.TrimSpace(id.Value)
		if isbnIdentifier(t) {
			continue
		}
		if rest, ok := stripPrefixFold(t, "urn:uuid:"); ok {
			t = rest
		}
		if t == "" {
			continue
		}
		if unique != "" && strings.EqualFold(strings.TrimSpace(id.ID), unique) {
			return t
		}
		if fallback == "" && (strings.EqualFold(strings.TrimSpace(id.ID), "bookid") || uuidRe.MatchString(t)) {
			fallback = t
		}
	}
	if fallback != "" {
		return fallback
	}
	// Last resort: any non-ISBN identifier, so a plain string id survives.
	for _, id := range opf.Metadata.Identifiers {
		t := strings.TrimSpace(id.Value)
		if t != "" && !isbnIdentifier(t) {
			return t
		}
	}
	return ""
}

func isbnIdentifier(v string) bool {
	if _, ok := stripPrefixFold(v, "urn:isbn:"); ok {
		return true
	}
	return looksISBN(v)
}

// pickISBN returns the book ISBN: an identifier typed as ISBN (onix codelist 5
// value 15), a urn:isbn: identifier, or the legacy dc:source, never the
// urn:uuid book identifier.
func pickISBN(opf *OPF) string {
	isbnIDs := map[string]bool{}
	for _, m := range opf.Metadata.Metas {
		if !strings.EqualFold(strings.TrimSpace(m.Property), "identifier-type") {
			continue
		}
		ref := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Refines), "#"))
		if ref != "" && strings.TrimSpace(m.Value) == "15" {
			isbnIDs[ref] = true
		}
	}
	for _, id := range opf.Metadata.Identifiers {
		if !isbnIDs[strings.TrimSpace(id.ID)] {
			continue
		}
		t := strings.TrimSpace(id.Value)
		if rest, ok := stripPrefixFold(t, "urn:isbn:"); ok {
			t = rest
		}
		if looksISBN(t) {
			return t
		}
	}
	for _, s := range opf.Metadata.Sources {
		t, ok := stripPrefixFold(strings.TrimSpace(s), "urn:isbn:")
		if ok && looksISBN(t) {
			return t
		}
	}
	for _, id := range opf.Metadata.Identifiers {
		t := strings.TrimSpace(id.Value)
		if rest, ok := stripPrefixFold(t, "urn:isbn:"); ok && looksISBN(rest) {
			return rest
		}
		if looksISBN(t) {
			return t
		}
	}
	return ""
}

func looksISBN(s string) bool {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if r == '-' || r == ' ' {
			continue
		}
		b.WriteRune(unicode.ToUpper(r))
	}
	t := b.String()
	switch len(t) {
	case 10:
		for i, r := range t {
			if r >= '0' && r <= '9' {
				continue
			}
			if i == 9 && r == 'X' {
				continue
			}
			return false
		}
		return true
	case 13:
		for _, r := range t {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// metaRoles maps a manifest/metadata id (e.g. "translator0") to its role.
func metaRoles(opf *OPF) map[string]string {
	roles := map[string]string{}
	for _, m := range opf.Metadata.Metas {
		if !strings.EqualFold(strings.TrimSpace(m.Property), "role") {
			continue
		}
		if id := strings.TrimPrefix(strings.TrimSpace(m.Refines), "#"); id != "" {
			roles[id] = strings.TrimSpace(m.Value)
		}
	}
	return roles
}

func stripPrefixFold(s, prefix string) (string, bool) {
	if len(s) < len(prefix) || !strings.EqualFold(s[:len(prefix)], prefix) {
		return s, false
	}
	return s[len(prefix):], true
}

// metaValue returns the first <meta name=name> value: its content attribute, or
// the element text when the attribute is absent — older Calibre files use both
// forms. The name is compared in full (not as a prefix), so "calibre:series"
// never matches "calibre:series_index".
func metaValue(metas []opfMeta, name string) string {
	for _, m := range metas {
		if !strings.EqualFold(strings.TrimSpace(m.Name), name) {
			continue
		}
		if v := strings.TrimSpace(m.Content); v != "" {
			return v
		}
		return strings.TrimSpace(m.Value)
	}
	return ""
}

// findManifestItem finds manifest item by ID.
func findManifestItem(opf *OPF, id string) *opfItem {
	for i := range opf.Manifest.Items {
		if opf.Manifest.Items[i].ID == id {
			return &opf.Manifest.Items[i]
		}
	}
	return nil
}

// guidePath resolves a guide reference (cover/notes) to an archive path.
func guidePath(opf *OPF, typ, opfDir string) string {
	for _, r := range opf.Guide.References {
		if strings.EqualFold(strings.TrimSpace(r.Type), typ) {
			href := stripQuery(strings.TrimSpace(r.Href))
			if href == "" {
				return ""
			}
			return path.Clean(path.Join(opfDir, unescapePath(href)))
		}
	}
	return ""
}

func isXHTMLType(mediaType string) bool {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "application/xhtml+xml", "text/html":
		return true
	default:
		return false
	}
}

// imageSet holds all extracted image binaries and lookup maps for XHTML srcs.
type imageSet struct {
	binaries []model.Binary
	byPath   map[string]string // archive path -> binary id
	ids      map[string]bool
}

func loadImages(zr *zip.Reader, opf *OPF, opfDir string) *imageSet {
	set := &imageSet{byPath: map[string]string{}, ids: map[string]bool{}}
	for _, it := range opf.Manifest.Items {
		mt := strings.ToLower(strings.TrimSpace(it.MediaType))
		if it.ID == "" || !strings.HasPrefix(mt, "image/") {
			continue
		}
		p := path.Clean(path.Join(opfDir, unescapePath(stripQuery(it.Href))))
		data, ok := readZipEntry(zr, p)
		if !ok {
			continue
		}
		set.binaries = append(set.binaries, model.Binary{ID: it.ID, ContentType: mt, Data: data})
		set.byPath[p] = it.ID
		set.ids[it.ID] = true
	}
	return set
}

// --- XHTML parsing --------------------------------------------------------

// parseOutput collects cross-document information while the spine is parsed.
type parseOutput struct {
	links     []*model.Link
	noteIDs   map[string]bool
	seenNotes map[string]bool
}

type docResult struct {
	sections []*model.Section
	notes    []*model.Section
}

type xhtmlParser struct {
	dec         *xml.Decoder
	images      *imageSet
	chapterPath string
	notesDoc    bool
	out         *parseOutput
	doc         docResult
	backLabel   *[]model.Inline // captures the leading note backlink as the note title
	sawHeading  bool            // current paragraph contained a role="heading" span
}

// sectionState is the mutable state of one section while its subtree is read.
type sectionState struct {
	sec       *model.Section
	note      bool
	titleSeen bool
}

func parseXHTMLDoc(zr *zip.Reader, chapterPath string, images *imageSet, notesDoc bool, out *parseOutput) (docResult, bool) {
	data, ok := readZipEntry(zr, chapterPath)
	if !ok {
		return docResult{}, false
	}

	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }

	p := &xhtmlParser{dec: dec, images: images, chapterPath: chapterPath, notesDoc: notesDoc, out: out}
	p.parseDocument()
	return p.doc, true
}

func (p *xhtmlParser) parseDocument() {
	for {
		tok, err := p.dec.Token()
		if err != nil {
			return
		}
		if se, ok := tok.(xml.StartElement); ok && local(se) == "body" {
			p.parseBody()
			return
		}
	}
}

func (p *xhtmlParser) parseBody() {
	var implicit *sectionState
	for {
		tok, err := p.dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if isPagebreak(t) {
				p.skipElement(t)
				continue
			}
			name := local(t)
			switch {
			case name == "section" && !p.notesDoc:
				sec := &model.Section{ID: attr(t, "id")}
				p.parseSectionInto(&sectionState{sec: sec}, "section")
				if !emptySection(sec) {
					p.doc.sections = append(p.doc.sections, sec)
				}
			case name == "aside":
				p.handleAside(t, nil)
			case p.notesDoc && attr(t, "id") != "":
				// EPUB2 notes page: every top-level element with an id is a note.
				st := &sectionState{sec: &model.Section{ID: attr(t, "id")}, note: true}
				p.parseBlockElement(t, st)
				p.addNote(st.sec)
			default:
				if implicit == nil {
					implicit = &sectionState{sec: &model.Section{}}
				}
				p.parseBlockElement(t, implicit)
			}
		case xml.CharData:
			if implicit == nil {
				implicit = &sectionState{sec: &model.Section{}}
			}
			p.addStrayText(t, implicit)
		case xml.EndElement:
			if endLocal(t) == "body" {
				if implicit != nil && !emptySection(implicit.sec) {
					p.doc.sections = append(p.doc.sections, implicit.sec)
				}
				return
			}
		}
	}
	if implicit != nil && !emptySection(implicit.sec) {
		p.doc.sections = append(p.doc.sections, implicit.sec)
	}
}

// parseSectionInto reads tokens until the matching end tag, filling st.sec.
func (p *xhtmlParser) parseSectionInto(st *sectionState, stop string) {
	for {
		tok, err := p.dec.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if isPagebreak(t) {
				p.skipElement(t)
				continue
			}
			if local(t) == "section" && !st.note {
				child := &model.Section{ID: attr(t, "id")}
				p.parseSectionInto(&sectionState{sec: child}, "section")
				st.sec.Children = append(st.sec.Children, child)
				continue
			}
			p.parseBlockElement(t, st)
		case xml.CharData:
			p.addStrayText(t, st)
		case xml.EndElement:
			if endLocal(t) == stop {
				return
			}
		}
	}
}

// addStrayText keeps text that sits directly in a container (outside <p>).
func (p *xhtmlParser) addStrayText(t xml.CharData, st *sectionState) {
	s := normalizeWS(string(t))
	if strings.TrimSpace(s) == "" {
		return
	}
	st.sec.Content = append(st.sec.Content, &model.Paragraph{
		Inlines: []model.Inline{&model.Text{Value: strings.TrimSpace(s)}},
	})
}

// parseBlockElement consumes one element and appends the resulting block(s).
func (p *xhtmlParser) parseBlockElement(e xml.StartElement, st *sectionState) {
	if isPagebreak(e) {
		p.skipElement(e)
		return
	}
	name := local(e)

	switch {
	case isHeading(name) || hasRole(e, "heading"):
		p.parseHeading(e, st)
	case name == "p":
		if b := p.parseParagraph(e, st); b != nil {
			st.sec.Content = append(st.sec.Content, b)
		}
	case name == "div":
		p.parseDiv(e, st)
	case name == "blockquote":
		holder := &model.Section{}
		p.parseSectionInto(&sectionState{sec: holder}, "blockquote")
		if hasClass(e, "epigraph") {
			st.sec.Content = append(st.sec.Content, &model.Epigraph{Content: holder.Content})
		} else {
			st.sec.Content = append(st.sec.Content, &model.Cite{Content: holder.Content})
		}
	case name == "table":
		st.sec.Content = append(st.sec.Content, p.parseTable(e))
	case name == "img":
		if b := p.imageBlock(e); b != nil {
			st.sec.Content = append(st.sec.Content, b)
		}
	case name == "aside":
		p.handleAside(e, st)
	case name == "a":
		if isDeadHref(attr(e, "href")) {
			// A dead wrapper (javascript:, ibooks:///) must not hide the
			// content inside it: flatten so nested images stay visible.
			p.flattenInto(e, st)
			return
		}
		href := p.normalizeHref(attr(e, "href"))
		link := &model.Link{Href: href, Note: isNoteref(e), Children: p.parseInlines("a")}
		p.out.links = append(p.out.links, link)
		st.sec.Content = append(st.sec.Content, &model.Paragraph{Inlines: []model.Inline{link}})
	case name == "hr":
		st.sec.Content = append(st.sec.Content, &model.EmptyLine{})
	case name == "script", name == "style", name == "nav", name == "head",
		name == "title", name == "link", name == "meta":
		p.skipElement(e)
	default:
		p.flattenInto(e, st)
	}
}

func (p *xhtmlParser) parseHeading(e xml.StartElement, st *sectionState) {
	lines := splitInlineLines(p.parseInlines(local(e)))
	p.addHeading(st, lines, hasClass(e, "detected-heading"))
}

// addHeading routes a heading to the section title or to the content. A
// heading at the very start of a section becomes its title; a short chapter
// label just before it ("Chapter 1") is folded into the title as its first
// line, so the output gets one real <h1>Chapter 1<br/>The Boy Who Lived</h1>.
func (p *xhtmlParser) addHeading(st *sectionState, lines [][]model.Inline, detected bool) {
	switch {
	case detected:
		if in := joinLines(lines); len(in) > 0 {
			st.sec.Content = append(st.sec.Content, &model.Paragraph{Heading: true, Inlines: in})
		}
	case len(lines) == 0:
		// nothing to add
	case st.note && !st.titleSeen:
		p.setTitle(st, lines)
	case !st.titleSeen && !st.note && !hasContent(st.sec):
		if label := absorbChapterLabel(st.sec); label != nil {
			lines = append(label, lines...)
		}
		p.setTitle(st, lines)
	default:
		if in := joinLines(lines); len(in) > 0 {
			st.sec.Content = append(st.sec.Content, &model.Paragraph{Heading: true, Inlines: in})
		}
	}
}

// absorbChapterLabel removes a leading standalone "Chapter N" paragraph (it
// may be preceded by blank spacer paragraphs) from content and returns it for
// inclusion in the section title.
func absorbChapterLabel(sec *model.Section) [][]model.Inline {
	content := sec.Content
	for i := len(content) - 1; i >= 0; i-- {
		switch n := content[i].(type) {
		case *model.EmptyLine:
			continue
		case *model.Paragraph:
			if inlinesEmpty(n.Inlines) {
				continue
			}
			if model.IsChapterLabel(model.InlinesText(n.Inlines)) {
				sec.Content = append(content[:i], content[i+1:]...)
				return [][]model.Inline{n.Inlines}
			}
		}
		return nil
	}
	return nil
}

func (p *xhtmlParser) setTitle(st *sectionState, lines [][]model.Inline) {
	for _, ln := range lines {
		st.sec.Title = append(st.sec.Title, &model.Paragraph{Inlines: ln})
	}
	st.titleSeen = true
}

func (p *xhtmlParser) parseParagraph(e xml.StartElement, st *sectionState) model.Block {
	cls := classOf(e)
	// Return links we add to footnotes are presentation, not content.
	if hasClass(e, "backlink") {
		p.skipElement(e)
		return nil
	}
	p.sawHeading = false
	var in []model.Inline
	if st.note && !st.titleSeen && !hasClass(e, "note-title") {
		var label []model.Inline
		p.backLabel = &label
		in = p.parseInlines("p")
		p.backLabel = nil
		if len(label) > 0 {
			p.setTitle(st, [][]model.Inline{label})
		}
	} else {
		in = p.parseInlines("p")
	}
	sawHeading := p.sawHeading
	p.sawHeading = false

	switch {
	case hasClass(e, "empty-line"):
		return &model.EmptyLine{}
	case hasClass(e, "subtitle"):
		return &model.Subtitle{Inlines: in}
	case hasClass(e, "text-author"):
		return &model.TextAuthor{Inlines: in}
	case hasClass(e, "note-title") && st.note && !st.titleSeen:
		p.setTitle(st, [][]model.Inline{in})
		return nil
	}

	// A paragraph that consists of a role="heading" span is a real heading,
	// e.g. <p class="s3"><span role="heading">The Boy Who Lived</span></p>.
	if sawHeading && !st.note {
		p.addHeading(st, splitInlineLines(in), false)
		return nil
	}

	// A paragraph holding only an image becomes a block image (centred). Its
	// id is kept as the image anchor so links to the paragraph still resolve.
	if img, ok := onlyImage(in); ok {
		img.ID = attr(e, "id")
		return img
	}

	para := &model.Paragraph{ID: attr(e, "id"), Inlines: in}
	for _, f := range strings.Fields(cls) {
		if strings.HasPrefix(f, "st-") {
			para.Style = strings.TrimPrefix(f, "st-")
			break
		}
	}
	return para
}

func (p *xhtmlParser) parseDiv(e xml.StartElement, st *sectionState) {
	switch {
	case hasClass(e, "empty-line"):
		p.skipElement(e)
		st.sec.Content = append(st.sec.Content, &model.EmptyLine{})
	case hasClass(e, "image"), hasClass(e, "cover"):
		p.extractImage(e, st)
	case hasClass(e, "epigraph"):
		holder := &model.Section{}
		p.parseSectionInto(&sectionState{sec: holder}, "div")
		st.sec.Content = append(st.sec.Content, &model.Epigraph{Content: holder.Content})
	case hasClass(e, "annotation"):
		holder := &model.Section{}
		p.parseSectionInto(&sectionState{sec: holder}, "div")
		st.sec.Content = append(st.sec.Content, &model.Annotation{Content: holder.Content})
	case hasClass(e, "poem"):
		st.sec.Content = append(st.sec.Content, p.parsePoem(e))
	default:
		p.flattenInto(e, st)
	}
}

// extractImage reads a div wrapper and keeps its first block image.
func (p *xhtmlParser) extractImage(e xml.StartElement, st *sectionState) {
	holder := &model.Section{}
	p.parseSectionInto(&sectionState{sec: holder}, "div")
	for _, b := range holder.Content {
		if img, ok := b.(*model.Image); ok {
			if img.ID == "" {
				img.ID = attr(e, "id")
			}
			st.sec.Content = append(st.sec.Content, img)
			return
		}
	}
	st.sec.Content = append(st.sec.Content, holder.Content...)
}

// flattenInto keeps the children of an unknown container.
func (p *xhtmlParser) flattenInto(e xml.StartElement, st *sectionState) {
	holder := &model.Section{}
	p.parseSectionInto(&sectionState{sec: holder}, local(e))
	st.sec.Content = append(st.sec.Content, holder.Content...)
	st.sec.Children = append(st.sec.Children, holder.Children...)
}

func (p *xhtmlParser) handleAside(e xml.StartElement, st *sectionState) {
	if isFootnoteAside(e) || p.notesDoc {
		note := &sectionState{sec: &model.Section{ID: attr(e, "id")}, note: true}
		p.parseSectionInto(note, "aside")
		p.addNote(note.sec)
		return
	}
	if st == nil {
		st = &sectionState{sec: &model.Section{}}
		p.flattenInto(e, st)
		if !emptySection(st.sec) {
			p.doc.sections = append(p.doc.sections, st.sec)
		}
		return
	}
	p.flattenInto(e, st)
}

func isDefaultBacklink(in []model.Inline) bool {
	return strings.TrimSpace(model.InlinesText(in)) == noteDefaultBacklink
}

func (p *xhtmlParser) addNote(sec *model.Section) {
	if emptySection(sec) {
		return
	}
	if sec.ID != "" {
		if p.out.seenNotes[sec.ID] {
			return
		}
		p.out.seenNotes[sec.ID] = true
		p.out.noteIDs[sec.ID] = true
	}
	p.doc.notes = append(p.doc.notes, sec)
}

func (p *xhtmlParser) parsePoem(e xml.StartElement) model.Block {
	poem := &model.Poem{}
	for {
		tok, err := p.dec.Token()
		if err != nil {
			return poem
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := local(t)
			switch {
			case isHeading(name):
				for _, ln := range splitInlineLines(p.parseInlines(name)) {
					poem.Title = append(poem.Title, &model.Paragraph{Inlines: ln})
				}
			case name == "div" && hasClass(t, "stanza"):
				poem.Stanzas = append(poem.Stanzas, p.parseStanza(t))
			case name == "div" && hasClass(t, "epigraph"):
				holder := &model.Section{}
				p.parseSectionInto(&sectionState{sec: holder}, "div")
				poem.Epigraph = append(poem.Epigraph, &model.Epigraph{Content: holder.Content})
			case name == "p":
				in := p.parseInlines("p")
				switch {
				case hasClass(t, "text-author"):
					poem.TextAuthor = in
				case hasClass(t, "subtitle"), hasClass(t, "empty-line"):
					// skip decorative lines
				default:
					poem.Stanzas = append(poem.Stanzas, &model.Stanza{Verses: [][]model.Inline{in}})
				}
			default:
				p.skipElement(t)
			}
		case xml.EndElement:
			if endLocal(t) == "div" {
				return poem
			}
		}
	}
}

func (p *xhtmlParser) parseStanza(e xml.StartElement) *model.Stanza {
	stanza := &model.Stanza{}
	for {
		tok, err := p.dec.Token()
		if err != nil {
			return stanza
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := local(t)
			switch {
			case isHeading(name):
				for _, ln := range splitInlineLines(p.parseInlines(name)) {
					stanza.Title = append(stanza.Title, &model.Paragraph{Inlines: ln})
				}
			case name == "p":
				in := p.parseInlines("p")
				if hasClass(t, "subtitle") {
					stanza.Subtitle = in
				} else if !hasClass(t, "empty-line") {
					stanza.Verses = append(stanza.Verses, in)
				}
			default:
				p.skipElement(t)
			}
		case xml.EndElement:
			if endLocal(t) == "div" {
				return stanza
			}
		}
	}
}

func (p *xhtmlParser) parseTable(e xml.StartElement) *model.Table {
	tbl := &model.Table{}
	p.parseRows("table", tbl)
	return tbl
}

func (p *xhtmlParser) parseRows(stop string, tbl *model.Table) {
	for {
		tok, err := p.dec.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch local(t) {
			case "tr":
				tbl.Rows = append(tbl.Rows, p.parseRow(t))
			case "thead", "tbody", "tfoot":
				p.parseRows(local(t), tbl)
			default:
				p.skipElement(t)
			}
		case xml.EndElement:
			if endLocal(t) == stop {
				return
			}
		}
	}
}

func (p *xhtmlParser) parseRow(e xml.StartElement) model.TableRow {
	row := model.TableRow{}
	for {
		tok, err := p.dec.Token()
		if err != nil {
			return row
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := local(t)
			if name == "td" || name == "th" {
				row.Cells = append(row.Cells, p.parseCell(t))
			} else {
				p.skipElement(t)
			}
		case xml.EndElement:
			if endLocal(t) == "tr" {
				return row
			}
		}
	}
}

func (p *xhtmlParser) parseCell(e xml.StartElement) model.TableCell {
	cell := model.TableCell{
		Header:  local(e) == "th",
		ColSpan: attrInt(e, "colspan"),
		RowSpan: attrInt(e, "rowspan"),
		Align:   alignFromStyle(attr(e, "style")),
	}
	cell.Inlines = p.parseInlines(local(e))
	return cell
}

func (p *xhtmlParser) imageBlock(e xml.StartElement) model.Block {
	id := p.imageID(attr(e, "src"))
	if id == "" {
		return nil
	}
	return &model.Image{ID: attr(e, "id"), Href: id, Alt: attr(e, "alt"), Title: attr(e, "title")}
}

// parseInlines reads inline content until the closing tag named stop, trimming
// the outer whitespace of the block.
func (p *xhtmlParser) parseInlines(stop string) []model.Inline {
	return trimInlines(p.parseInlinesRaw(stop))
}

// parseInlinesRaw reads inline content without trimming nested containers, so a
// space that lives inside <em>…</em> is not lost and words are not glued.
func (p *xhtmlParser) parseInlinesRaw(stop string) []model.Inline {
	var out []model.Inline
	for {
		tok, err := p.dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.CharData:
			if s := normalizeWS(string(t)); s != "" {
				out = append(out, &model.Text{Value: s})
			}
		case xml.StartElement:
			if isPagebreak(t) {
				p.skipElement(t)
				break
			}
			if hasRole(t, "heading") {
				p.sawHeading = true
			}
			name := local(t)
			switch name {
			case "a":
				if hasClass(t, "backlink") {
					kids := p.parseInlinesRaw("a")
					// The fallback return arrow is presentation, not a note
					// title: litagent writes it for notes that have no label.
					if p.backLabel != nil && len(*p.backLabel) == 0 && !isDefaultBacklink(kids) {
						*p.backLabel = kids
					}
					break
				}
				href := attr(t, "href")
				kids := p.parseInlinesRaw("a")
				if isDeadHref(href) {
					// Keep the visible content (often an image) but drop the
					// non-working iBooks / JavaScript wrapper.
					out = append(out, kids...)
					break
				}
				link := &model.Link{
					Href:     p.normalizeHref(href),
					Note:     isNoteref(t),
					Children: kids,
				}
				p.out.links = append(p.out.links, link)
				out = append(out, link)
			case "em", "i":
				out = append(out, &model.Styled{Kind: model.StyleEmphasis, Children: p.parseInlinesRaw(name)})
			case "strong", "b":
				out = append(out, &model.Styled{Kind: model.StyleStrong, Children: p.parseInlinesRaw(name)})
			case "s", "strike", "del":
				out = append(out, &model.Styled{Kind: model.StyleStrikethrough, Children: p.parseInlinesRaw(name)})
			case "sub":
				out = append(out, &model.Styled{Kind: model.StyleSub, Children: p.parseInlinesRaw(name)})
			case "sup":
				out = append(out, &model.Styled{Kind: model.StyleSup, Children: p.parseInlinesRaw(name)})
			case "code":
				out = append(out, &model.Styled{Kind: model.StyleCode, Children: p.parseInlinesRaw(name)})
			case "span":
				kids := p.parseInlinesRaw("span")
				if style := namedStyle(t); style != "" {
					out = append(out, &model.Styled{Kind: model.StyleNamed, Name: style, Children: kids})
				} else {
					out = append(out, kids...)
				}
			case "br":
				out = append(out, &model.Text{Value: "\n"})
			case "img":
				if id := p.imageID(attr(t, "src")); id != "" {
					out = append(out, &model.InlineImage{Href: id, Alt: attr(t, "alt")})
				}
			case "script", "style":
				p.skipElement(t)
			default:
				// Unknown inline wrapper: keep its children, drop the wrapper.
				out = append(out, p.parseInlinesRaw(name)...)
			}
		case xml.EndElement:
			if endLocal(t) == stop {
				return out
			}
		}
	}
	return out
}

// normalizeHref turns a chapter-relative href into a "#fragment" reference when
// it points at an anchor; the builder re-resolves file names on export.
func (p *xhtmlParser) normalizeHref(href string) string {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") {
		return href
	}
	if i := strings.Index(href, "://"); i > 0 || strings.HasPrefix(href, "mailto:") {
		return href
	}
	if i := strings.Index(href, "#"); i >= 0 {
		return href[i:]
	}
	return href
}

// imageID maps an <img src> to the binary id of the manifest image.
func (p *xhtmlParser) imageID(src string) string {
	src = strings.TrimSpace(src)
	if src == "" {
		return ""
	}
	src = stripQuery(src)
	src = unescapePath(src)
	if src == "" || strings.HasPrefix(src, "data:") {
		return ""
	}
	abs := path.Clean(path.Join(path.Dir(p.chapterPath), src))
	if id, ok := p.images.byPath[abs]; ok {
		return id
	}
	// Fallback: some books use a different relative base; match by file name.
	base := path.Base(abs)
	for p2, id := range p.images.byPath {
		if path.Base(p2) == base {
			return id
		}
	}
	return ""
}

func (p *xhtmlParser) skipElement(e xml.StartElement) {
	name := local(e)
	depth := 1
	for depth > 0 {
		tok, err := p.dec.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if local(t) == name {
				depth++
			}
		case xml.EndElement:
			if endLocal(t) == name {
				depth--
			}
		}
	}
}

// --- XHTML helpers --------------------------------------------------------

func local(e xml.StartElement) string { return strings.ToLower(e.Name.Local) }

func endLocal(e xml.EndElement) string { return strings.ToLower(e.Name.Local) }

func isHeading(name string) bool {
	return len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6'
}

// hasRole reports whether e carries the given ARIA role token.
func hasRole(e xml.StartElement, role string) bool {
	for _, f := range strings.Fields(strings.ToLower(attr(e, "role"))) {
		if f == role {
			return true
		}
	}
	return false
}

// isDeadHref matches wrappers that do nothing in a clean, script-free EPUB:
// Apple's iBooks deep links and JavaScript URLs. Their visible content is kept.
func isDeadHref(href string) bool {
	h := strings.ToLower(strings.TrimSpace(href))
	return strings.HasPrefix(h, "javascript:") || strings.HasPrefix(h, "vbscript:") || strings.HasPrefix(h, "ibooks:")
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if strings.EqualFold(a.Name.Local, name) {
			return a.Value
		}
	}
	return ""
}

func attrInt(e xml.StartElement, name string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(attr(e, name)))
	return n
}

func classOf(e xml.StartElement) string { return strings.TrimSpace(attr(e, "class")) }

func hasClass(e xml.StartElement, class string) bool {
	for _, f := range strings.Fields(classOf(e)) {
		if f == class {
			return true
		}
	}
	return false
}

func namedStyle(e xml.StartElement) string {
	for _, f := range strings.Fields(classOf(e)) {
		if strings.HasPrefix(f, "st-") {
			return strings.TrimPrefix(f, "st-")
		}
	}
	return ""
}

func alignFromStyle(style string) string {
	for _, decl := range strings.Split(style, ";") {
		parts := strings.SplitN(decl, ":", 2)
		if len(parts) == 2 && strings.EqualFold(strings.TrimSpace(parts[0]), "text-align") {
			return strings.TrimSpace(parts[1])
		}
	}
	return ""
}

// isPagebreak reports whether e is a reading-system page marker (EPUB3
// pagebreak / doc-pagebreak, or a legacy page-break class) that should be
// dropped on import instead of leaking its page number into the text.
func isPagebreak(e xml.StartElement) bool {
	for _, tok := range strings.Fields(attr(e, "type")) {
		if strings.EqualFold(tok, "pagebreak") {
			return true
		}
	}
	for _, tok := range strings.Fields(attr(e, "role")) {
		if strings.EqualFold(tok, "doc-pagebreak") {
			return true
		}
	}
	return hasClass(e, "pagebreak") || hasClass(e, "page-break")
}

func isFootnoteAside(e xml.StartElement) bool {
	return strings.EqualFold(strings.TrimSpace(attr(e, "type")), "footnote")
}

func isNoteref(e xml.StartElement) bool {
	switch strings.ToLower(strings.TrimSpace(attr(e, "type"))) {
	case "noteref", "note":
		return true
	}
	return hasClass(e, "note") || hasClass(e, "noteref")
}

func stripQuery(s string) string {
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		return s[:i]
	}
	return s
}

func unescapePath(s string) string {
	if u, err := url.PathUnescape(s); err == nil {
		return u
	}
	return s
}

func readZipEntry(zr *zip.Reader, name string) ([]byte, bool) {
	name = path.Clean(strings.TrimPrefix(name, "/"))
	for _, f := range zr.File {
		if path.Clean(strings.TrimPrefix(f.Name, "/")) != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, false
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, false
		}
		return data, true
	}
	return nil, false
}

// normalizeWS collapses runs of collapsible ASCII whitespace to a single space,
// keeping a single leading/trailing space so words around inline tags are not
// glued together. Non-breaking and other Unicode spaces (U+00A0, thin space, …)
// are meaningful typography and are kept as is: turning a nbsp into a plain
// space here would make the nbsp rules fire again on a processed EPUB.
func normalizeWS(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' {
			if !space {
				b.WriteByte(' ')
			}
			space = true
			continue
		}
		b.WriteRune(r)
		space = false
	}
	return b.String()
}

func trimInlines(in []model.Inline) []model.Inline {
	if len(in) > 0 {
		if t, ok := in[0].(*model.Text); ok {
			t.Value = strings.TrimLeft(t.Value, " \t\r\n")
		}
	}
	if len(in) > 0 {
		if t, ok := in[len(in)-1].(*model.Text); ok {
			t.Value = strings.TrimRight(t.Value, " \t\r\n")
		}
	}
	return in
}

// splitInlineLines splits heading inline content on <br/> into title lines.
func splitInlineLines(in []model.Inline) [][]model.Inline {
	var lines [][]model.Inline
	var cur []model.Inline
	flush := func() {
		trimInlines(cur)
		if !inlinesEmpty(cur) {
			lines = append(lines, cur)
		}
		cur = nil
	}
	for _, x := range in {
		if t, ok := x.(*model.Text); ok && strings.Contains(t.Value, "\n") {
			parts := strings.Split(t.Value, "\n")
			for i, part := range parts {
				if i > 0 {
					flush()
				}
				if part != "" {
					cur = append(cur, &model.Text{Value: part})
				}
			}
			continue
		}
		cur = append(cur, x)
	}
	flush()
	return lines
}

func joinLines(lines [][]model.Inline) []model.Inline {
	var out []model.Inline
	for i, ln := range lines {
		if i > 0 {
			out = append(out, &model.Text{Value: " "})
		}
		out = append(out, ln...)
	}
	return out
}

func onlyImage(in []model.Inline) (*model.Image, bool) {
	if len(in) != 1 {
		return nil, false
	}
	img, ok := in[0].(*model.InlineImage)
	if !ok {
		return nil, false
	}
	return &model.Image{Href: img.Href, Alt: img.Alt}, true
}

func emptySection(s *model.Section) bool {
	if len(s.Title) > 0 || len(s.Children) > 0 || s.Image != nil {
		return false
	}
	for _, b := range s.Content {
		switch n := b.(type) {
		case *model.EmptyLine:
			continue
		case *model.Paragraph:
			// An unanchored blank paragraph is dropped by the builder, so it
			// does not make a section (e.g. an empty glossary) non-empty.
			if n.ID == "" && inlinesEmpty(n.Inlines) {
				continue
			}
		}
		return false
	}
	return true
}

// hasContent reports whether a section already holds real (non-spacer) blocks.
func hasContent(s *model.Section) bool {
	for _, b := range s.Content {
		switch n := b.(type) {
		case *model.EmptyLine:
			continue
		case *model.Paragraph:
			// Blank spacers and a standalone "Chapter N" label do not stop a
			// following heading from becoming the section title.
			if inlinesEmpty(n.Inlines) || model.IsChapterLabel(model.InlinesText(n.Inlines)) {
				continue
			}
		}
		return true
	}
	return false
}

// isCoverDoc reports whether a parsed spine document is just the cover image
// page (so it is not duplicated when the cover doc is rebuilt from metadata).
func isCoverDoc(doc docResult, coverID string) bool {
	if coverID == "" || len(doc.notes) > 0 || len(doc.sections) != 1 {
		return false
	}
	sec := doc.sections[0]
	if len(sec.Title) > 0 || len(sec.Children) > 0 || len(sec.Content) != 1 {
		return false
	}
	img, ok := sec.Content[0].(*model.Image)
	return ok && img.Href == coverID
}

// parsePerson converts "First Middle Last" to model.Person.
func parsePerson(name string) model.Person {
	name = strings.TrimSpace(name)
	if name == "" {
		return model.Person{}
	}

	fields := strings.Fields(name)
	switch len(fields) {
	case 0:
		return model.Person{}
	case 1:
		return model.Person{Last: fields[0]}
	case 2:
		return model.Person{First: fields[0], Last: fields[1]}
	default:
		return model.Person{
			First:  fields[0],
			Middle: strings.Join(fields[1:len(fields)-1], " "),
			Last:   fields[len(fields)-1],
		}
	}
}
