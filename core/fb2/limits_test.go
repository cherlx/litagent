package fb2

import (
	"strings"
	"testing"
)

func TestParseRejectsOversizedInput(t *testing.T) {
	old := maxFB2Bytes
	maxFB2Bytes = 64
	t.Cleanup(func() { maxFB2Bytes = old })

	if _, err := Parse(strings.NewReader("<FictionBook>" + strings.Repeat("x", 100) + "</FictionBook>")); err == nil || !strings.Contains(err.Error(), "размер") {
		t.Fatalf("Parse with oversized input = %v, want size error", err)
	}
}
