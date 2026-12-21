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
	sec2 := &Section{Content: []Block{para("2"), para("Another chapter.")}}
	keyword := &Section{Content: []Block{para("Глава 3"), para("Текст главы.")}}
	caps := &Section{Content: []Block{para("DEPARTMENT OF SOCIAL WORK"), para("Note of case meeting.")}}
	back := &Section{Content: []Block{para("About the Author"), para("Bio text.")}}
	named := &Section{
		Title:   []Block{para("Existing")},
		Content: []Block{para("1"), para("Body.")},
	}
	b := &Book{Bodies: []*Body{{Sections: []*Section{sec, sec2, keyword, caps, back, named}}}}
	PrepareHeadings(b)

	wantTitles := []string{"1", "2", "Глава 3", "", "About the Author", "Existing"}
	for i, want := range wantTitles {
		s := b.Bodies[0].Sections[i]
		if got := BlocksText(s.Title); got != want {
			t.Errorf("section %d title = %q, want %q", i, got, want)
		}
	}
	if len(sec.Content) != 1 || BlocksText(sec.Content) != "It was a long and ordinary Tuesday in the office." {
		t.Errorf("heading paragraph not removed from content: %+v", sec.Content)
	}
	if len(named.Content) != 2 {
		t.Errorf("named section content changed: %d blocks", len(named.Content))
	}
}

func TestPrepareHeadingsLeavesProseAndNoiseUntitled(t *testing.T) {
	cases := map[string][]Block{
		"long sentence":   {para("It was a long and ordinary Tuesday in the office.")},
		"quoted greeting": {para("‘Hello?’")},
		"all caps":        {para("HELLO")},
		"short caps":      {para("OK")},
		"caps sentence":   {para("WHEN I WAS BORN, MY MOTHER SAID.")},
		"keyword punct":   {para("Chapter one, continued.")},
		"image first":     {&Image{Href: "img1"}},
		"single letter":   {para("A"), para("Body.")},
	}
	for name, blocks := range cases {
		sec := &Section{Content: blocks}
		b := &Book{Bodies: []*Body{{Sections: []*Section{sec}}}}
		PrepareHeadings(b)
		if len(sec.Title) != 0 {
			t.Errorf("%s: wrongly got title %q", name, BlocksText(sec.Title))
		}
	}
}

func TestPrepareHeadingsNumberNeedsSequence(t *testing.T) {
	alone := &Section{Content: []Block{para("1987"), para("A year passed.")}}
	b := &Book{Bodies: []*Body{{Sections: []*Section{alone}}}}
	PrepareHeadings(b)
	if len(alone.Title) != 0 {
		t.Errorf("isolated number promoted: %q", BlocksText(alone.Title))
	}

	// Chapters 1, 2, then an insert numbered 1987, then 3: both real runs
	// (1,2) and (3) — wait, a single trailing 3 is not a run, so it stays.
	s1 := &Section{Content: []Block{para("1"), para("Body one.")}}
	s2 := &Section{Content: []Block{para("2"), para("Body two.")}}
	year := &Section{Content: []Block{para("1987"), para("Insert.")}}
	s3 := &Section{Content: []Block{para("3"), para("Body three.")}}
	b = &Book{Bodies: []*Body{{Sections: []*Section{s1, s2, year, s3}}}}
	PrepareHeadings(b)
	if BlocksText(s1.Title) != "1" || BlocksText(s2.Title) != "2" {
		t.Errorf("numeric run not promoted: %q, %q", BlocksText(s1.Title), BlocksText(s2.Title))
	}
	if len(year.Title) != 0 || len(s3.Title) != 0 {
		t.Errorf("isolated numbers promoted: %q, %q", BlocksText(year.Title), BlocksText(s3.Title))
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
	linked := &Section{Content: []Block{
		para("Table of Contents"),
		&Paragraph{Inlines: []Inline{&Link{Href: "#c1", Children: []Inline{&Text{Value: "Chapter 1"}}}}},
		&Paragraph{Inlines: []Inline{&Link{Href: "#c2", Children: []Inline{&Text{Value: "Chapter 2"}}}}},
		&Paragraph{Inlines: []Inline{&Link{Href: "#c3", Children: []Inline{&Text{Value: "Chapter 3"}}}}},
	}}
	ch := &Section{Content: []Block{para("1"), para("Body text.")}}
	b := &Book{Bodies: []*Body{{Sections: []*Section{toc, short, withImage, linked, ch}}}}
	PrepareHeadings(b)

	got := b.Bodies[0].Sections
	if len(got) != 4 {
		t.Fatalf("sections left = %d, want 4", len(got))
	}
	for _, s := range got {
		if s == toc {
			t.Errorf("plain TOC section not dropped: %+v", s)
		}
	}
	if got[0] != short || got[1] != withImage || got[2] != linked || got[3] != ch {
		t.Errorf("wrong sections kept: %+v", got)
	}
}
