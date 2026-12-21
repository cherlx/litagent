package model

import "testing"

func para(s string) *Paragraph {
	return &Paragraph{Inlines: []Inline{&Text{Value: s}}}
}

func TestPrepareHeadingsInfersChapterTitles(t *testing.T) {
	sec := &Section{Content: []Block{
		&EmptyLine{},
		para("1"),
		para("It was a long and ordinary Tuesday in the office."),
	}}
	other := &Section{Content: []Block{para("Глава 3"), para("Текст главы.")}}
	allCaps := &Section{Content: []Block{para("DEPARTMENT OF SOCIAL WORK"), para("Note of case meeting.")}}
	back := &Section{Content: []Block{para("About the Author"), para("Bio text.")}}
	named := &Section{
		Title:   []Block{para("Existing")},
		Content: []Block{para("1"), para("Body.")},
	}
	b := &Book{Bodies: []*Body{{Sections: []*Section{sec, other, allCaps, back, named}}}}
	PrepareHeadings(b)

	wantTitles := []string{"1", "Глава 3", "DEPARTMENT OF SOCIAL WORK", "About the Author", "Existing"}
	for i, want := range wantTitles {
		s := b.Bodies[0].Sections[i]
		if got := blocksText(s.Title); got != want {
			t.Errorf("section %d title = %q, want %q", i, got, want)
		}
	}
	if len(sec.Content) != 1 || blocksText(sec.Content) != "It was a long and ordinary Tuesday in the office." {
		t.Errorf("heading paragraph not removed from content: %+v", sec.Content)
	}
	// Existing title must not pull the leading "1" out of content.
	if len(named.Content) != 2 {
		t.Errorf("named section content changed: %d blocks", len(named.Content))
	}
}

func TestPrepareHeadingsLeavesProseUntitled(t *testing.T) {
	secs := []*Section{
		{Content: []Block{para("It was a long and ordinary Tuesday in the office.")}},
		{Content: []Block{para("‘Hello?’")}},
		{Content: []Block{para("WHEN I WAS BORN, MY MOTHER SAID.")}},
		{Content: []Block{&Image{Href: "img1"}}},
		{Content: []Block{para("A"), para("Body.")}},
	}
	b := &Book{Bodies: []*Body{{Sections: secs}}}
	PrepareHeadings(b)
	for i, s := range secs {
		if len(s.Title) != 0 {
			t.Errorf("section %d wrongly got title %q", i, blocksText(s.Title))
		}
	}
}

func TestPrepareHeadingsDropsPlainTOC(t *testing.T) {
	toc := &Section{Content: []Block{
		para("Table of Contents"),
		para("Chapter 1"),
		para("Chapter 2"),
		para("Chapter 3"),
	}}
	short := &Section{Content: []Block{
		para("Table of Contents"),
		para("Chapter 1"),
		para("Chapter 2"),
	}}
	withImage := &Section{Content: []Block{
		para("Table of Contents"),
		para("Chapter 1"),
		para("Chapter 2"),
		para("Chapter 3"),
		&Image{Href: "x"},
	}}
	ch := &Section{Content: []Block{para("1"), para("Body text.")}}
	b := &Book{Bodies: []*Body{{Sections: []*Section{toc, short, withImage, ch}}}}
	PrepareHeadings(b)

	got := b.Bodies[0].Sections
	if len(got) != 3 {
		t.Fatalf("sections left = %d, want 3", len(got))
	}
	for _, s := range got {
		if s == toc {
			t.Errorf("plain TOC section not dropped: %+v", s)
		}
	}
	if got[0] != short || got[1] != withImage || got[2] != ch {
		t.Errorf("wrong sections kept: %+v", got)
	}
}
