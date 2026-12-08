//go:build epubcheck

// Package epubcheck wraps the official EPUBCheck validator. This build embeds
// a JRE and epubcheck.jar so validation works without a system Java.
package epubcheck

import _ "embed"

//go:embed epubcheck-runtime.zip
var bundled []byte
