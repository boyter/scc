// SPDX-License-Identifier: MIT

package processor

import (
	"encoding/binary"
	"math/bits"
	"sync"
)

// counterScanner holds the same tables and spellings used by the conformance
// tests. C and C++ each share their scanner with their header counter.
type counterScanner struct {
	Stop, StopNoComplexity *[256]bool
	Anchors                map[string]byte
	once                   sync.Once
	pairs                  *pairTable
}

func newCounterScanner(stop, structural *[256]bool, anchors map[string]byte) *counterScanner {
	return &counterScanner{Stop: stop, StopNoComplexity: structural, Anchors: anchors}
}

// Select once per file. Only languages counted with complexity need a pair
// table. A nil table selects the single-byte scanner. The caller can branch
// directly to either scanner without an indirect call on every stop.
func (s *counterScanner) forMode(noComplexity bool) (*pairTable, *[256]uint8) {
	if noComplexity {
		return nil, stopMask(s.StopNoComplexity)
	}
	s.once.Do(func() {
		table := buildPairs(s.StopNoComplexity, s.Anchors)
		s.pairs = &table
	})
	return s.pairs, stopMask(s.Stop)
}

// Keep the whole anchor byte and six bits of its neighbour. Collisions
// only cause an extra stop. The caller still checks the full spelling and
// word boundary. Each table takes 16 KiB instead of 64 KiB.
const pairCount = 1 << 14

type pairTable [pairCount]uint8

func buildPairs(always *[256]bool, anchors map[string]byte) (t pairTable) {
	// Quotes, comment openers, newline and NUL always stop the scan.
	for i := range t {
		if always[byte(i)] {
			t[i] = 1
		}
	}

	// For example, the f in "if " needs a space and the f in "for " needs
	// an o. Keep every occurrence in repeated anchors such as "== ".
	for token, anchor := range anchors {
		for i := 0; i < len(token); i++ {
			if token[i] != anchor {
				continue
			}
			if i+1 == len(token) {
				// A final anchor places no restriction on the next byte.
				for j := int(anchor); j < len(t); j += 256 {
					t[j] = 1
				}
			} else {
				t[(int(anchor)|int(token[i+1])<<8)&(pairCount-1)] = 1
			}
		}
	}
	return
}

// scan checks eight overlapping pairs in nine bytes. Use the original
// single-byte mask for the tail so the last anchor can match even when
// its next byte lies outside the scan range.
func (pairs *pairTable) scan(content []byte, i, end int, mask *[256]uint8) int {
	for i+8 < end {
		c := content[i : i+9 : i+9]
		// Each lookup returns zero or one, so the shifted bits never carry.
		// Addition lets the compiler combine a shift and an add on amd64.
		m := uint(pairs[binary.LittleEndian.Uint16(c[0:])&(pairCount-1)]) +
			uint(pairs[binary.LittleEndian.Uint16(c[1:])&(pairCount-1)])<<1 +
			uint(pairs[binary.LittleEndian.Uint16(c[2:])&(pairCount-1)])<<2 +
			uint(pairs[binary.LittleEndian.Uint16(c[3:])&(pairCount-1)])<<3 +
			uint(pairs[binary.LittleEndian.Uint16(c[4:])&(pairCount-1)])<<4 +
			uint(pairs[binary.LittleEndian.Uint16(c[5:])&(pairCount-1)])<<5 +
			uint(pairs[binary.LittleEndian.Uint16(c[6:])&(pairCount-1)])<<6 +
			uint(pairs[binary.LittleEndian.Uint16(c[7:])&(pairCount-1)])<<7
		if m != 0 {
			return i + bits.TrailingZeros(m)
		}
		i += 8
	}
	for ; i < end; i++ {
		if mask[content[i]] != 0 {
			return i
		}
	}
	return -1
}
