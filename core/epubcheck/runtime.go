package epubcheck

// Package epubcheck wraps the official EPUBCheck validator. Every build embeds
// a JRE and epubcheck.jar (core/epubcheck/epubcheck-runtime.zip) so validation
// works without a system Java. Build the runtime once with
// scripts/prepare-epubcheck-runtime.ps1.

import _ "embed"

//go:embed epubcheck-runtime.zip
var bundled []byte
