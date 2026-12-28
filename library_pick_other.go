//go:build !windows

package main

import (
	"context"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

func pickBookFiles(ctx context.Context) ([]string, error) {
	p, err := wailsruntime.OpenFileDialog(ctx, wailsruntime.OpenDialogOptions{
		Title: "Добавить книгу в библиотеку",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Книги FB2 и EPUB (*.fb2; *.epub)", Pattern: "*.fb2;*.epub"},
			{DisplayName: "FB2 (*.fb2)", Pattern: "*.fb2"},
			{DisplayName: "EPUB (*.epub)", Pattern: "*.epub"},
		},
	})
	if err != nil || p == "" {
		return []string{}, err
	}
	return []string{p}, nil
}
