// SPDX-License-Identifier: MIT

package processor

import (
	"bytes"
	"encoding/binary"
	"math/bits"
)

// Thirty-three of the 369 languages declare no comment, no string and no
// complexity check: Plain Text, Markdown, JSON, CSV, ReStructuredText, AsciiDoc,
// Patch, the lock and manifest formats. Nothing in one of their files can change
// the state of the scan, so counting one is deciding, for each line, whether it
// holds a byte that is not whitespace. The generic loop arrives at the same
// answer the long way, walking every byte through a state machine, a blank-run
// skip and a trie that has nothing in it to match.
//
// This is not a counter in the sense the other eighteen are. There is no
// language in it and nothing to get wrong per language, so one function answers
// for all thirty-three and for any language that later declares nothing either.
// It is reached on ProcessMask being zero, which is the same thing said in the
// form the loop already holds.
func noTokensAtAll(langFeatures LanguageFeature) bool {
	return langFeatures.ProcessMask == 0
}

// countLoopNoTokens counts complete lines before any binary marker. Search
// for NUL once across the binary window, instead of once per nonblank line.
func countLoopNoTokens(fileJob *FileJob, bomSkip, endPoint int) bool {
	content := fileJob.Content[bomSkip:fileJob.Bytes]
	binaryFile := false
	if end := min(endPoint, 10000) - bomSkip; !DisableCheckBinary && end > 0 {
		if at := binaryLineStart(content[:end]); at >= 0 {
			content = content[:at]
			binaryFile = true
			fileJob.Binary = true
		}
	}
	lines, blank := countTextLines(content)
	fileJob.Lines += lines
	fileJob.Blank += blank
	fileJob.Code += lines - blank
	return !binaryFile
}

// The generic loop never tests the first nonblank byte of a line for NUL.
// Its caller also excludes the final byte of the file from the search.
func binaryLineStart(window []byte) int {
	for start := 0; start < len(window); {
		next := bytes.IndexByte(window[start:], 0)
		if next < 0 {
			break
		}
		at := start + next
		line := bytes.LastIndexByte(window[:at], '\n') + 1
		for _, b := range window[line:at] {
			if !isBlankRun[b] {
				return line
			}
		}
		start = at + 1
	}
	return -1
}

// Count short lines in blocks. On longer lines a vector search per newline
// costs less than checking every word for blank lines. A leading indent suggests many
// lines will need individual checks too. Both heuristics affect speed only.
func countTextLines(content []byte) (lines, blank int64) {
	const blockSize = 4096
	i := 0
	for len(content)-i > 512 && !isBlankRun[content[i]] {
		// Leave at least one byte for lookahead. Every LF in the block
		// starts another line, including one whose body extends past end.
		end := i + (min(len(content)-i-1, blockSize) &^ 7)
		n := bytes.Count(content[i:end], newlineByte)
		if n*18 < end-i {
			break
		}
		lines += int64(n + 1)
		if textLineBlank(content[i:]) {
			blank++
		}
		blank += countBlankAfterLF(content[i:], end-i)
		// The last line has already been classified. Resume after its LF.
		next := bytes.IndexByte(content[end:], '\n')
		if next < 0 {
			return lines, blank
		}
		i = end + next + 1
	}
	for i < len(content) {
		lines++
		i += textIndent(content[i:])
		if i == len(content) || content[i] == '\n' {
			blank++
			i++
			continue
		}
		next := bytes.IndexByte(content[i:], '\n')
		if next < 0 {
			break
		}
		i += next + 1
	}
	return lines, blank
}

// Skip indentation in both the dense and sparse paths. Eight spaces
// cover a common indentation depth in formatted data.
func textIndent(line []byte) int {
	i := 0
	if len(line) > 0 && line[0] == ' ' {
		for len(line)-i >= 8 && binary.LittleEndian.Uint64(line[i:]) == 0x2020202020202020 {
			i += 8
		}
	}
	for i < len(line) && isBlankRun[line[i]] {
		i++
	}
	return i
}

func textLineBlank(line []byte) bool {
	i := textIndent(line)
	return i == len(line) || line[i] == '\n'
}

// countBlankAfterLF checks eight possible line starts at a time. size is a
// multiple of eight and content includes the byte after the last window.
func countBlankAfterLF(content []byte, size int) int64 {
	const low = 0x7f7f7f7f7f7f7f7f
	var blank int64
	for i := 0; i < size; i += 8 {
		c := content[i : i+9]
		// XOR makes LF zero. Adding 127 to each low seven bits sets
		// the high bit for nonzero values without carrying between bytes.
		x := binary.LittleEndian.Uint64(c) ^ 0x0a0a0a0a0a0a0a0a
		lf := ^(((x & low) + low) | x | low)
		// Adding 95 instead excludes following bytes above ASCII space.
		// Check the remaining candidates using the usual whitespace rules.
		y := binary.LittleEndian.Uint64(c[1:])
		candidates := lf &^ (((y & low) + 0x5f5f5f5f5f5f5f5f) | y)
		for candidates != 0 {
			at := i + bits.TrailingZeros64(candidates)/8 + 1
			if textLineBlank(content[at:]) {
				blank++
			}
			candidates &= candidates - 1
		}
	}
	return blank
}
