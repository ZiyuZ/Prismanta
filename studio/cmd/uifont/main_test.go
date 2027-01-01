package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestFirmwareGlyphCoverage(t *testing.T) {
	t.Chdir("../../..")
	header := source("src/prismanta_ui_font.h")
	var missing []rune
	for _, r := range requiredGlyphs() {
		if !strings.Contains(header, fmt.Sprintf("{ 0x%04Xu,", r)) {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("missing firmware glyphs %q, regenerate prismanta_ui_font.h with uifont", string(missing))
	}
}
