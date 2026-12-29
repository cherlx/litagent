package main

import (
	"embed"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

// version is injected at build time via -ldflags "-X main.version=YYYY.MM.DD"
// (release version = build date, e.g. 2026.12.29). The initializer must stay a
// constant string for -X; a plain build without ldflags gets the current date
// in init so every exe carries a date version, never "dev".
var version = "dev"

func init() { version = resolveVersion(version) }

func resolveVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || v == "dev" {
		return time.Now().Format("2006.01.02")
	}
	return v
}

func main() {
	// Create an instance of the app structure
	app := NewApp()

	// Create application with options
	err := wails.Run(&options.App{
		Title:     "litagent — редактор книг (FB2 → EPUB)",
		Width:     1200,
		Height:    820,
		MinWidth:  1024,
		MinHeight: 680,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 246, G: 243, B: 238, A: 1},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: true,
		},
		OnStartup: app.startup,
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
