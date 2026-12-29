package epub

import (
	"bytes"
	"encoding/xml"
	"io"
	"path"
	"strings"

	"litagent/core/model"
)

// parseNavTitles reads chapter labels from the source navigation document
// (EPUB 3 nav.xhtml) and/or the NCX, keyed by the content document path.
//
// Many books — Apple iBooks Enhanced Editions in particular — carry chapter
// titles only in navigation and as role="heading" spans, not as <h1>…<h6>.
// The labels are used as a fallback for sections whose title could not be
// recovered from the document itself.
func parseNavTitles(ez *epubZip, opf *OPF, opfDir string) (map[string]string, error) {
	titles := map[string]string{}
	var navPath, ncxPath string
	for _, it := range opf.Manifest.Items {
		if it.Href == "" {
			continue
		}
		p := path.Clean(path.Join(opfDir, unescapePath(stripQuery(it.Href))))
		if navPath == "" && hasProperty(it.Properties, "nav") {
			navPath = p
		}
		if ncxPath == "" && strings.EqualFold(strings.TrimSpace(it.MediaType), "application/x-dtbncx+xml") {
			ncxPath = p
		}
	}

	if navPath != "" {
		data, ok, err := ez.readEntry(navPath)
		if err != nil {
			return nil, err
		}
		if ok {
			for _, e := range parseNavXHTML(data) {
				addNavTitle(titles, navPath, e.href, e.label)
			}
		}
	}
	if ncxPath != "" {
		data, ok, err := ez.readEntry(ncxPath)
		if err != nil {
			return nil, err
		}
		if ok {
			for _, e := range parseNCX(data) {
				addNavTitle(titles, ncxPath, e.href, e.label)
			}
		}
	}
	return titles, nil
}

func hasProperty(props, want string) bool {
	for _, f := range strings.Fields(props) {
		if strings.EqualFold(f, want) {
			return true
		}
	}
	return false
}

func addNavTitle(titles map[string]string, baseFile, href, label string) {
	label = strings.Join(strings.Fields(label), " ")
	if label == "" {
		return
	}
	target, ok := resolveNavTarget(baseFile, href)
	if !ok {
		return
	}
	if _, exists := titles[target]; !exists {
		titles[target] = label
	}
}

// resolveNavTarget turns a TOC link relative to its nav/NCX file into a clean
// archive path. Fragment-only links and absolute URIs are ignored.
func resolveNavTarget(baseFile, href string) (string, bool) {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") {
		return "", false
	}
	if i := strings.Index(href, ":"); i > 0 {
		return "", false // absolute URI / non-file scheme
	}
	target := unescapePath(stripQuery(href))
	if target == "" {
		return "", false
	}
	return path.Clean(path.Join(path.Dir(baseFile), target)), true
}

// applyNavTitle gives the first untitled section of a content document the
// label from the source navigation. A leading paragraph that just repeats the
// label (plain-text heading) is removed so the title is not duplicated.
func applyNavTitle(sections []*model.Section, label string) {
	label = strings.Join(strings.Fields(label), " ")
	// The builder fills an untitled section's TOC label with a placeholder;
	// parsing it back must not turn that placeholder into a real heading.
	if label == "" || label == untitledSectionLabel {
		return
	}
	for _, s := range sections {
		if s == nil || len(s.Title) > 0 {
			continue
		}
		s.Content = dropLeadingTitleParagraph(s.Content, label)
		s.Title = []model.Block{&model.Paragraph{
			Inlines: []model.Inline{&model.Text{Value: label}},
		}}
		return
	}
}

func dropLeadingTitleParagraph(content []model.Block, label string) []model.Block {
	for i, b := range content {
		switch n := b.(type) {
		case *model.EmptyLine:
			continue
		case *model.Paragraph:
			if inlinesEmpty(n.Inlines) {
				continue
			}
			if sameHeadingText(model.InlinesText(n.Inlines), label) {
				out := make([]model.Block, 0, len(content)-1)
				out = append(out, content[:i]...)
				return append(out, content[i+1:]...)
			}
			return content
		default:
			return content
		}
	}
	return content
}

func sameHeadingText(a, b string) bool {
	norm := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	return strings.EqualFold(norm(a), norm(b))
}

type navEntry struct {
	href  string
	label string
	toc   bool
}

// parseNavXHTML collects links from <nav epub:type="toc"> (falling back to all
// nav links when no TOC nav is marked).
func parseNavXHTML(data []byte) []navEntry {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }

	var entries []navEntry
	var cur *strings.Builder
	curHref, curTOC := "", false
	inNav, isTOC, foundTOC := false, false, false

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch local(t) {
			case "nav":
				if !inNav {
					inNav = true
					isTOC = isTOCNav(t)
					if isTOC {
						foundTOC = true
					}
				}
			case "a":
				if inNav && cur == nil {
					cur = &strings.Builder{}
					curHref = attr(t, "href")
					curTOC = isTOC
				}
			}
		case xml.CharData:
			if cur != nil {
				cur.Write(t)
			}
		case xml.EndElement:
			switch endLocal(t) {
			case "a":
				if cur != nil {
					entries = append(entries, navEntry{href: curHref, label: cur.String(), toc: curTOC})
					cur = nil
				}
			case "nav":
				if inNav && cur == nil {
					inNav = false
				}
			}
		}
	}
	if foundTOC {
		out := entries[:0]
		for _, e := range entries {
			if e.toc {
				out = append(out, e)
			}
		}
		return out
	}
	return entries
}

func isTOCNav(e xml.StartElement) bool {
	for _, a := range e.Attr {
		if strings.EqualFold(a.Name.Local, "type") && strings.EqualFold(strings.TrimSpace(a.Value), "toc") {
			return true
		}
	}
	return false
}

type ncxDocument struct {
	NavMap struct {
		Points []ncxPoint `xml:"navPoint"`
	} `xml:"navMap"`
}

type ncxPoint struct {
	Label   string `xml:"navLabel>text"`
	Content struct {
		Src string `xml:"src,attr"`
	} `xml:"content"`
	Points []ncxPoint `xml:"navPoint"`
}

// parseNCX collects labels and targets from an EPUB 2 NCX in document order.
func parseNCX(data []byte) []navEntry {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	var doc ncxDocument
	if err := dec.Decode(&doc); err != nil {
		return nil
	}
	var out []navEntry
	var walk func([]ncxPoint)
	walk = func(points []ncxPoint) {
		for _, p := range points {
			out = append(out, navEntry{href: p.Content.Src, label: p.Label})
			walk(p.Points)
		}
	}
	walk(doc.NavMap.Points)
	return out
}
