// SPDX-License-Identifier: MIT

package processor

import "bytes"

// clipperCommentLine reports whether a statement opens with * or NOTE, which
// makes the whole line a comment. Neither can be a line_comment token, because
// further along a line * multiplies and note is a name like any other.
func clipperCommentLine(content []byte) bool {
	content = bytes.TrimLeft(content, " \t")
	if len(content) > 0 && content[0] == '*' {
		return true
	}

	return len(content) >= 4 && bytes.EqualFold(content[:4], []byte("NOTE")) &&
		(len(content) == 4 || !isIdentifierContinue(content[4]))
}

// clipperContinues reports whether the code of a line, without the comment that
// may trail it, ends in the semicolon that carries its statement on to the next
// line, where a leading * multiplies.
func clipperContinues(code []byte) bool {
	return bytes.HasSuffix(bytes.TrimSpace(code), []byte(";"))
}
