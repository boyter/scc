// SPDX-License-Identifier: MIT

package processor

import (
	"bytes"
	"testing"
)

// Check all 65,536 inputs against the token spellings, independently of
// the table builder. Every high-bit alias must be conservative too.
func TestPairScanner(t *testing.T) {
	for _, tc := range []struct {
		name         string
		pairs        *pairTable
		always, stop *[256]bool
		anchors      map[string]byte
	}{
		{"C", &cPairs, &cStopNoComplexity, &cStop, cComplexityAnchors},
		{"Go", &goPairs, &goStopNoComplexity, &goStop, goComplexityAnchors},
		{"Java", &javaPairs, &javaStopNoComplexity, &javaStop, javaComplexityAnchors},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mask := stopMask(tc.stop)
			buf := bytes.Repeat([]byte{'x'}, 9)
			for first := range 256 {
				buf[7] = byte(first)
				for second := range 256 {
					buf[8] = byte(second)
					want := tc.always[first] || matchesAnchorPair(tc.anchors, buf[7], buf[8])
					got := tc.pairs.scan(buf, 0, len(buf), mask)
					if (got == 7) != want {
						t.Fatalf("pair %x: stop at 7 = %t, got index %d", buf[7:], want, got)
					}
				}
			}
			// Put a real stop at each offset across multiple windows, including
			// a last byte with no lookahead. A later stop must never win.
			for _, token := range []string{"\n", "fo", "ls", "== ", "&& ", "|| ", "f "} {
				for offset := range 25 {
					data := bytes.Repeat([]byte{'x'}, 36)
					copy(data[1+offset:], token)
					data[34] = '\n'
					for end := 1; end <= len(data); end++ {
						want := -1
						if end > offset+1 {
							want = offset + 1
						}
						if got := tc.pairs.scan(data[:end:end], 1, end, mask); got != want {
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
