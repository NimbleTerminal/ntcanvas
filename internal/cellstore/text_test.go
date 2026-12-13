package cellstore

import (
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

func rawMerges(previous, text string) bool {
	cluster, _ := ansi.FirstGraphemeCluster(previous+text, ansi.GraphemeWidth)
	return len(cluster) > len(previous)
}

func TestStandaloneClusterBoundaryInvariants(t *testing.T) {
	leftProbes := [...]string{
		" \u200c",      // ZWNJ boundary (AttachesAfterBoundary)
		"a",            // ASCII base (Extend / ZWJ / SpacingMark)
		"😀",            // Emoji base (variation selectors / skin tones / ZWJ)
		"\r",           // CR (LF)
		"\u1100",       // Hangul L
		"\uac00",       // Hangul LV
		"\U0001f1fa",   // Regional Indicator
		"\u0915\u094d", // Indic Consonant + Virama/Linker
	}
	rightProbes := [...]string{
		"a",          // Prepend / ZWJ check
		"\u1161",     // Hangul V
		"\u11a8",     // Hangul T
		"\U0001f1f8", // Regional Indicator
		"💻",          // Extended_Pictographic
		"\u0915",     // Indic Consonant
	}

	tested := 0
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		s := string(r)
		if !isStandaloneCluster(s) {
			continue
		}
		tested++
		for _, prev := range leftProbes {
			if rawMerges(prev, s) {
				t.Fatalf("standalone rune %U merged after %q", r, prev)
			}
		}
		for _, next := range rightProbes {
			if rawMerges(s, next) {
				t.Fatalf("standalone rune %U absorbed following %q", r, next)
			}
		}
	}
	if tested == 0 {
		t.Fatal("no standalone runes tested")
	}

	samples := [...]string{" ", "A", "~", "\u00a0", "·", "\u02ff", "←", "─", "█", "●", "✅", "⣿", "界", "語", "\ufffd"}
	for _, a := range samples {
		if AttachesAfterBoundary(a) {
			t.Fatalf("AttachesAfterBoundary(%q) = true", a)
		}
		for _, b := range samples {
			if NeedsGraphemeBoundary(a, b) != rawMerges(a, b) {
				t.Fatalf("NeedsGraphemeBoundary(%q, %q) mismatch", a, b)
			}
		}
	}
}
