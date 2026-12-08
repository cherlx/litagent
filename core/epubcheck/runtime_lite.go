//go:build !epubcheck

// Package epubcheck wraps the official EPUBCheck validator. This build relies
// on a Java runtime and epubcheck.jar already present on the machine.
package epubcheck

// bundled is empty in the default build; see runtime_full.go.
var bundled []byte
