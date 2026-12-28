package main

import (
	"testing"
	"time"
)

func TestExportFilename(t *testing.T) {
	day := time.Date(2026, 12, 28, 15, 4, 5, 0, time.Local)
	newYear := time.Date(2027, 1, 5, 0, 0, 0, 0, time.Local)

	cases := []struct {
		name, title, author, fallback string
		now                           time.Time
		want                          string
	}{
		{
			"date-author-title",
			"Серебряный ветер", "Аркадий Ветров", "silver_wind", day,
			"2026-12-28-Аркадий Ветров-Серебряный ветер.epub",
		},
		{
			"tags stripped from title and author",
			"Серебряный ветер [litres]", "Аркадий Ветров {fb2}", "src", day,
			"2026-12-28-Аркадий Ветров-Серебряный ветер.epub",
		},
		{
			"empty author is skipped",
			"Серебряный ветер", "", "src", day,
			"2026-12-28-Серебряный ветер.epub",
		},
		{
			"empty title falls back to source file name",
			"   ", "Аркадий Ветров", "silver_wind", day,
			"2026-12-28-Аркадий Ветров-silver_wind.epub",
		},
		{
			"nothing but date and fallback",
			"", "", "silver_wind", day,
			"2026-12-28-silver_wind.epub",
		},
		{
			"last resort when everything is empty",
			"", "", "", day,
			"2026-12-28-книга.epub",
		},
		{
			"illegal characters replaced and trailing dots trimmed",
			`Война: мир / том 2?`, `Л. Н. Толстой...`, "src", day,
			"2026-12-28-Л. Н. Толстой-Война мир том 2.epub",
		},
		{
			"zero-padded date",
			"Книга", "Автор", "src", newYear,
			"2027-01-05-Автор-Книга.epub",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := exportFilename(c.title, c.author, c.fallback, c.now); got != c.want {
				t.Errorf("exportFilename(%q, %q, %q) = %q, want %q", c.title, c.author, c.fallback, got, c.want)
			}
		})
	}
}
