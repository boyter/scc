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
			scan, mask := tc.forMode(false)
			buf := bytes.Repeat([]byte{' '}, 9)
			for first := range 256 {
				buf[7] = byte(first)
				for second := range 256 {
					buf[8] = byte(second)
					want := tc.StopNoComplexity[first] || matchesAnchorPair(tc.Anchors, buf[7], buf[8])
					got := scan(buf, 0, len(buf), mask)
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
						if got := scan(data[:end:end], 1, end, mask); got != want {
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
	scan, mask := s.forMode(true)
	if s.scan != nil || scan(content, 0, len(content), mask) != len(content)-1 {
		t.Fatal("expected the structural scanner only")
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			scan, mask := s.forMode(false)
			if got := scan(content, 0, len(content), mask); got != 0 {
				t.Errorf("first anchor at %d, want 0", got)
			}
		})
	}
	wg.Wait()
}
