// SPDX-License-Identifier: MIT

package processor

import (
	"bytes"
	"strings"
	"sync"
	"testing"
)

// Check all 65,536 inputs against the token spellings, independently of
// the table builder. Every high-bit alias must be conservative too.
func TestPairScanner(t *testing.T) {
	for _, tc := range counterSpecs() {
		t.Run(tc.Language, func(t *testing.T) {
			pairs, mask := tc.forMode(false)
			// The packed mask adds shifted entries. A value above one could
			// carry into the bit for the next position.
			for i, entry := range pairs {
				if entry > 1 {
					t.Fatalf("pair %x has non-bit value %d", i, entry)
				}
			}
			buf := bytes.Repeat([]byte{' '}, 9)
			for first := range 256 {
				buf[7] = byte(first)
				for second := range 256 {
					buf[8] = byte(second)
					want := tc.StopNoComplexity[first] || matchesAnchorPair(tc.Anchors, buf[7], buf[8])
					got := pairs.scan(buf, 0, len(buf), mask)
					if (got == 7) != want {
						t.Fatalf("pair %x: stop at 7 = %t, got index %d", buf[7:], want, got)
					}
				}
			}
			// Put a real stop at each offset across multiple windows, including
			// a last byte with no lookahead. A later stop must never win.
			tokens := []string{"\n"}
			for spelling, anchor := range tc.Anchors {
				tokens = append(tokens, spelling[strings.IndexByte(spelling, anchor):])
			}
			for _, token := range tokens {
				for offset := range 25 {
					data := bytes.Repeat([]byte{' '}, 36)
					copy(data[1+offset:], token)
					data[34] = '\n'
					for end := 1; end <= len(data); end++ {
						want := -1
						if end > offset+1 {
							want = offset + 1
						}
						if got := pairs.scan(data[:end:end], 1, end, mask); got != want {
							t.Fatalf("%q at %d, end %d: got %d, want %d", token, offset+1, end, got, want)
						}
					}
				}
			}
		})
	}
}

// Look for a spelling that can produce this pair, allowing the two
// high bits of the following byte to differ.
func matchesAnchorPair(anchors map[string]byte, first, second byte) bool {
	for token, anchor := range anchors {
		if anchor != first {
			continue
		}
		for k := range len(token) {
			if token[k] != anchor {
				continue
			}
			if k+1 == len(token) || token[k+1]&63 == second&63 {
				return true
			}
		}
	}
	return false
}

// A no-complexity run must not pay for a pair table. The first files of
// the same language may arrive concurrently on several workers.
func TestCounterScannerFirstUse(t *testing.T) {
	s := newCounterScanner(&phpStop, &phpStopNoComplexity, phpComplexityAnchors)
	content := []byte("for example\n")
	pairs, mask := s.forMode(true)
	if s.pairs != nil || pairs != nil || scanToStop(content, 0, len(content), mask) != len(content)-1 {
		t.Fatal("expected the structural scanner only")
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			pairs, mask := s.forMode(false)
			if got := pairs.scan(content, 0, len(content), mask); got != 0 {
				t.Errorf("first anchor at %d, want 0", got)
			}
		})
	}
	wg.Wait()
}

// The first nonblank byte may enter code directly. Check ordinary bytes,
// structural tokens and line-start complexity checks against the generic loop.
func TestCounterLineStarts(t *testing.T) {
	previous := Complexity
	t.Cleanup(func() {
		Complexity = previous
		ProcessConstants()
	})
	for _, noComplexity := range []bool{false, true} {
		Complexity = noComplexity
		ProcessConstants()
		for _, language := range counterLanguages() {
			for _, input := range []string{
				"ordinary\n  if (x) {}\n\tfor (;;) {}\n",
				"  // comment\n/* block */ while (x) {}\n",
				"  \"quoted\"\n  # comment\n  ; comment\n",
				"  r\"\"\"raw\ntext\"\"\"\n  f\"\"\"value\ntext\"\"\"\n",
				"  === x\n\t!== y\n  ??= z\n",
				"  x\x00y\n",
			} {
				fast, generic := countBothWays(t, language, []byte(input))
				if countsDiffer(fast, generic) {
					t.Logf("noComplexity=%t, input %q", noComplexity, input)
					compareCounts(t, language, "first nonblank byte", fast, generic)
				}
			}
		}
	}
}

// A scanner that stays in code across a newline must still see the
// first byte of a complexity token, including after indentation.
func TestConsecutiveLineTokens(t *testing.T) {
	previous := Complexity
	t.Cleanup(func() {
		Complexity = previous
		ProcessConstants()
	})
	for _, off := range []bool{false, true} {
		Complexity = off
		ProcessConstants()
		for _, spec := range counterSpecs() {
			for token := range spec.Anchors {
				input := "ordinary\n" + token + "x\n\t " + token + "x\n"
				fast, generic := countBothWays(t, spec.Language, []byte(input))
				compareCounts(t, spec.Language, input, fast, generic)
			}
		}
	}
}

// A newline in code can keep the scanner running. Check every pair of
// bytes it might resume on, including bytes that must return to SBlank.
func TestConsecutiveCodeLines(t *testing.T) {
	// Match the fuzz targets by disabling the intentional differences
	// from the generic counter for regex and character literals.
	regex, chars := ecmaRegexLiterals, rustCharLiterals
	ecmaRegexLiterals, rustCharLiterals = false, false
	t.Cleanup(func() { ecmaRegexLiterals, rustCharLiterals = regex, chars })
	previousComplexity, previousCounters := Complexity, SpecialisedCounters
	t.Cleanup(func() {
		Complexity, SpecialisedCounters = previousComplexity, previousCounters
		ProcessConstants()
	})

	for _, noComplexity := range []bool{false, true} {
		Complexity = noComplexity
		ProcessConstants()
		for _, language := range counterLanguages() {
			// Avoid registering a cleanup per input in countBothWays.
			check := func(content string) {
				fast, generic := FileJob{Language: language}, FileJob{Language: language}
				fast.SetContent(content)
				generic.SetContent(content)
				SpecialisedCounters = true
				CountStats(&fast)
				SpecialisedCounters = false
				CountStats(&generic)
				if countsDiffer(fast, generic) {
					t.Logf("noComplexity=%t, input %q", noComplexity, content)
					compareCounts(t, language, "consecutive code lines", fast, generic)
				}
			}

			const prefix = "foo\n \t"
			buf := []byte(prefix + "XY if (a) /* x */\nwhile (x)\n")
			for pair := range 1 << 16 {
				buf[len(prefix)] = byte(pair)
				buf[len(prefix)+1] = byte(pair >> 8)
				check(string(buf))
			}

			// Put EOF on both sides of each transition and inside tokens.
			for _, line := range []string{
				"for (i)", "if(x)", "switch(a)", "case 1:", "while (x)", "else{",
				"|| x", "&& x", "!= x", "== x", "//x\\\nfoo", "/*foo*/", "\x00abc", "\"x\"", "\r\n",
			} {
				input := "x\ny\n\t" + line + "\nfoo\n"
				for end := 0; end <= len(input); end++ {
					check(input[:end])
				}
			}
		}
	}
}
