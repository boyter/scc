// SPDX-License-Identifier: MIT

package processor

import (
	"bytes"
	"iter"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/boyter/gocodewalker"
	"golang.org/x/crypto/blake2b"
)

// The below are used as identifiers for the code state machine
const (
	SBlank             int64 = 1
	SCode              int64 = 2
	SComment           int64 = 3
	SCommentCode       int64 = 4 // Indicates comment after code
	SMulticomment      int64 = 5
	SMulticommentCode  int64 = 6 // Indicates multi comment after code
	SMulticommentBlank int64 = 7 // Indicates multi comment ended with blank afterward
	SString            int64 = 8
	SDocString         int64 = 9
)

// SheBang is a global constant for indicating a shebang file header
const SheBang string = "#!"

// UnknownLanguage is the category files are counted under when --count-unsupported
// is set and scc does not recognise the file's language. It has no language
// features so such files are counted as plain text (no comments or complexity).
const UnknownLanguage string = "Unknown"

// LineType what type of line are processing
type LineType int32

// These are not meant to be CAMEL_CASE but as it us used by an external project we cannot change it
const (
	LINE_BLANK LineType = iota
	LINE_CODE
	LINE_COMMENT
)

// ByteOrderMarks are taken from https://en.wikipedia.org/wiki/Byte_order_mark#Byte_order_marks_by_encoding
// These indicate that we cannot count the file correctly so we can at least warn the user
var ByteOrderMarks = [][]byte{
	{254, 255},            // UTF-16 BE
	{255, 254},            // UTF-16 LE
	{0, 0, 254, 255},      // UTF-32 BE
	{255, 254, 0, 0},      // UTF-32 LE
	{43, 47, 118, 56},     // UTF-7
	{43, 47, 118, 57},     // UTF-7
	{43, 47, 118, 43},     // UTF-7
	{43, 47, 118, 47},     // UTF-7
	{43, 47, 118, 56, 45}, // UTF-7
	{247, 100, 76},        // UTF-1
	{221, 115, 102, 115},  // UTF-EBCDIC
	{14, 254, 255},        // SCSU
	{251, 238, 40},        // BOCU-1
	{132, 49, 149, 51},    // GB-18030
}

var duplicates = CheckDuplicates{
	hashes: make(map[int64][][]byte),
}

// cleanDuplicates resets the duplicate-detection hashes between runs. scc was
// historically a one-shot CLI where this state died with the process, but the
// long-lived MCP server calls ProcessResult once per tool call: without the
// reset, every file in the second call matches a hash recorded by the first and
// the whole result comes back empty.
func cleanDuplicates() {
	duplicates.Clear()
}

func checkForMatchSingle(currentByte byte, index int, endPoint int, matches []byte, fileJob *FileJob) bool {
	potentialMatch := true
	if currentByte == matches[0] {
		for j := range matches {
			if index+j >= endPoint || matches[j] != fileJob.Content[index+j] {
				potentialMatch = false
				break
			}
		}

		if potentialMatch {
			return true
		}
	}

	return false
}

// isBlankRun marks the whitespace that carries no meaning at all to the
// counting loop. The newline is left out because a line ends on it, which is
// the one piece of whitespace the loop has to stop for.
var isBlankRun = [256]bool{' ': true, '\t': true, '\r': true}

func isWhitespace(currentByte byte) bool {
	if currentByte != ' ' && currentByte != '\t' && currentByte != '\n' && currentByte != '\r' {
		return false
	}

	return true
}

func isIdentifierContinue(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

// commentOpensHere reports whether a matched line comment token really opens a
// comment where it sits. A token spelled as a word, such as Batch's REM or
// Autoconf's dnl, ends where the word ends, so REMOVE is a command and not a
// comment. A token of a single byte is left alone because FORTRAN Legacy opens
// a comment with a C in the first column whatever follows it, which is how a
// rule of CCCCCCCC across the page is written.
// commentTokenOpens reports whether a line comment token found here actually
// opens a comment, for the languages that ask more of it than being present.
//
// Two rules, and a language may want either. A token ending in a letter needs
// an ordinary word boundary, so REM opens a comment and REMOVE does not; that
// is worked out from the token itself. A token spelled with something that is
// not a letter gets no boundary that way, and Forth needs one anyway, its
// comment being a backslash that is a word like any other: "\\ x" is a comment
// and "\\x" is not. That one is declared by the language.
func commentTokenOpens(langFeatures LanguageFeature, content []byte, index, offsetJump int) bool {
	if langFeatures.WordComments && !commentOpensHere(content, index, offsetJump) {
		return false
	}

	if langFeatures.CommentIsWord && !commentWordStandsAlone(content, index, offsetJump) {
		return false
	}

	return true
}

// commentWordStandsAlone reports whether the token at index is a whole word,
// which for a language of whitespace delimited words means nothing but
// whitespace or an edge of the file on either side of it.
func commentWordStandsAlone(content []byte, index, offsetJump int) bool {
	if index > 0 && !isWhitespace(content[index-1]) {
		return false
	}

	after := index + offsetJump

	return after >= len(content) || isWhitespace(content[after])
}

func commentOpensHere(content []byte, index, offsetJump int) bool {
	if offsetJump < 2 || !isIdentifierContinue(content[index+offsetJump-1]) {
		return true
	}

	if index > 0 && isIdentifierContinue(content[index-1]) {
		return false
	}

	after := index + offsetJump

	return after >= len(content) || !isIdentifierContinue(content[after])
}

func hasNonWhitespaceBefore(content []byte, index int) bool {
	for i := index - 1; i >= 0; i-- {
		if !isWhitespace(content[i]) {
			return true
		}
	}

	return false
}

func nextNonWhitespaceIndex(content []byte, index int) int {
	for index < len(content) && isWhitespace(content[index]) {
		index++
	}

	return index
}

func hasPostfixExclude(content []byte, index, offsetJump int, excludes [][]byte) bool {
	token := content[index : index+offsetJump]
	for _, exclude := range excludes {
		if len(exclude) < offsetJump || !bytes.Equal(token, exclude[:offsetJump]) {
			continue
		}

		remaining := exclude[offsetJump:]
		if len(remaining) == 0 {
			return true
		}

		next := nextNonWhitespaceIndex(content, index+offsetJump)
		if next+len(remaining) > len(content) || !bytes.Equal(content[next:next+len(remaining)], remaining) {
			continue
		}

		afterExclude := next + len(remaining)
		if isIdentifierContinue(remaining[len(remaining)-1]) {
			return afterExclude == len(content) || !isIdentifierContinue(content[afterExclude])
		}

		return true
	}

	return false
}

func countComplexityPostfix(fileJob *FileJob, index, offsetJump int, postfixExcludes [][]byte) {
	if index == 0 {
		return
	}

	content := fileJob.Content
	if isWhitespace(content[index-1]) && !hasNonWhitespaceBefore(content, index-1) {
		return
	}

	if len(postfixExcludes) > 0 && hasPostfixExclude(content, index, offsetJump, postfixExcludes) {
		return
	}

	fileJob.Complexity++
	fileJob.bumpComplexityLine()
	fileJob.bumpCognitive()
}

// markCode classifies the bytes from start to end, both included, as code. A
// complexity check is stepped over rather than walked a byte at a time, and the
// bytes after its first are code all the same.
func markCode(fileJob *FileJob, start, end int) {
	if fileJob.ContentByteType == nil {
		return
	}

	for i := start; i <= end; i++ {
		fileJob.ContentByteType[i] = ByteTypeCode
	}
}

// checkLength is how many bytes the complexity check found at index takes up.
// That is the length Match reported, except for a check that runs to the very
// end of the file, where Match comes up a byte short. Stepping that short left
// the last byte to be read again on its own, which in Zen C counts the second ?
// of a ?? that ends the file as a check of its own. It is also the length the
// RPG and CL word checks are made against: a byte short, the F of an IF that
// ends the file reads as the rest of a longer word and the IF is not counted.
func checkLength(tokens *Trie, content []byte, index, offsetJump int) int {
	if index+offsetJump == len(content)-1 && tokens.whole(content[index:]) {
		return offsetJump + 1
	}

	return max(offsetJump, 1)
}

// countCheckOnLastByte counts a complexity check that sits on the last byte of
// the file. The code scan stops a byte short of the end, leaving that byte to
// the caller as the end of the line, so a check of one byte there, Rust's ? with
// no newline after it, was never looked at. Only a check is looked for: a quote
// or a comment opener on the last byte has no line left to change.
func countCheckOnLastByte(fileJob *FileJob, index int, langFeatures LanguageFeature) {
	switch tokenType, offsetJump, _ := langFeatures.Tokens.Match(fileJob.Content[index:]); tokenType {
	case TComplexity:
		length := checkLength(langFeatures.Tokens, fileJob.Content, index, offsetJump)
		if (index == 0 || !isIdentifierContinue(fileJob.Content[index-1])) && ibmiComplexityToken(fileJob, index, length) {
			fileJob.Complexity++
			fileJob.bumpComplexityLine()
			fileJob.bumpCognitive()
		}

	case TComplexityPostfix:
		countComplexityPostfix(fileJob, index, offsetJump, langFeatures.PostfixExcludes)
	}
}

// bumpComplexityLine adds one complexity tick to the line currently being
// counted. No-op when TrackComplexityLines is off — ComplexityLine is left
// empty by CountStats in that case, so there is no slot to bump.
func (fileJob *FileJob) bumpComplexityLine() {
	if n := len(fileJob.ComplexityLine); n > 0 {
		fileJob.ComplexityLine[n-1]++
	}
}

// bumpCognitive weights a single complexity token by the nesting level of the
// line it appears on. An approximation of nested complexity, but with almost
// no calculation overhead.
func (fileJob *FileJob) bumpCognitive() {
	if Cognitive {
		weight := 1 + int64(fileJob.cognitiveNesting)
		fileJob.Cognitive += weight
		if n := len(fileJob.CognitiveLine); n > 0 {
			fileJob.CognitiveLine[n-1] += weight
		}
	}
}

// Check if this file is binary by checking for nul byte and if so bail out
// this is how GNU Grep, git and ripgrep check for binary files
func isBinary(index int, currentByte byte) bool {
	return index < 10000 && !DisableCheckBinary && currentByte == 0
}

func shouldProcess(currentByte, processBytesMask byte) bool {
	return currentByte&processBytesMask == currentByte
}

// newTokenFirst returns a stop table with nothing in it but the two bytes every
// language stops on whatever its tokens are: the newline that ends a line and
// the nul that marks the file binary.
func newTokenFirst() *[256]bool {
	t := &[256]bool{}
	t['\n'] = true
	t[0] = true

	return t
}

// emptyTokenFirst stands in for a language with no features at all, such as the
// Unknown bucket --count-unsupported puts files in, where there is no trie to
// build a table from.
var emptyTokenFirst = newTokenFirst()

func stateToByteType(state int64) byte {
	switch state {
	case SCode:
		return ByteTypeCode
	case SString:
		return ByteTypeString
	case SComment, SCommentCode, SMulticomment, SMulticommentCode, SMulticommentBlank, SDocString:
		return ByteTypeComment
	default: // SBlank
		return ByteTypeBlank
	}
}

func resetState(currentState int64) int64 {
	switch currentState {
	case SMulticomment, SMulticommentCode:
		currentState = SMulticomment
	case SString:
		currentState = SString
	default:
		currentState = SBlank
	}

	return currentState
}

// endsWithLineSplice reports whether the newline at index has a backslash
// immediately in front of it. C joins those two lines in translation phase 2,
// before it looks for a comment or a string, so the backslash splices whatever
// is in front of it and needs no escape counting of its own.
func endsWithLineSplice(content []byte, index int) bool {
	if index >= len(content) || content[index] != '\n' {
		return false
	}

	i := index - 1
	if i >= 0 && content[i] == '\r' {
		i--
	}

	return i >= 0 && content[i] == '\\'
}

// resetLineState is resetState for a language that splices lines. It differs on
// two counts, and on both the C family wants the opposite of everything else: a
// line comment ending in a splice carries on into the next line, and a string
// that does not end in one is over at the newline whatever it holds.
//
// A raw string runs over a newline with no splice behind it, so ending an
// unspliced string would break every one of them. ignoreEscape marks exactly
// the delimiters that have no escape mechanism, which is to say the raw ones,
// and they are left to resetState.
func resetLineState(currentState int64, spliced bool, ignoreEscape bool) int64 {
	switch currentState {
	case SComment, SCommentCode:
		if spliced {
			return SComment
		}
	case SString:
		if !spliced && !ignoreEscape {
			return SBlank
		}
	}

	return resetState(currentState)
}

func stringState(fileJob *FileJob, index int, endPoint int, endString []byte, currentState int64, ignoreEscape bool, escape byte, doubledQuote bool, closerEscapes []byte) (int, int64) {
	// A closer that starts with a newline is a heredoc's, which only a whole
	// line can match. The newline alone is the Zig line string, and is not.
	if len(endString) > 1 && endString[0] == '\n' {
		return heredocState(fileJob, index, endPoint, endString)
	}

	// It's not possible to enter this state without checking at least 1 byte so it is safe to check -1 here
	// without checking if it is out of bounds first
	for i := index; i < endPoint; i++ {
		index = i

		if fileJob.ContentByteType != nil {
			fileJob.ContentByteType[i] = ByteTypeString
		}

		// If we hit a newline, return because we want to count the stats but keep
		// the current state so we end up back in this loop when the outer
		// one calls again
		if fileJob.Content[i] == '\n' {
			return i, currentState
		}

		is_escaped := false
		// if there is an escape symbol before us, investigate
		if fileJob.Content[i-1] == escape {
			num_escapes := 0
			for j := i - 1; j > 0; j-- {
				if fileJob.Content[j] != escape {
					break
				}
				num_escapes++
			}

			// if number of escapes is even, all escapes are themselves escaped
			// otherwise the last escape does escape current string terminator
			if num_escapes%2 != 0 {
				is_escaped = true
			}
		}

		// If we are in a literal string we want to ignore escapes OR we aren't checking for special ones
		if ignoreEscape || !is_escaped {
			if checkForMatchSingle(fileJob.Content[i], index, endPoint, endString, fileJob) {
				if ignoreEscape && closerRunsOn(fileJob.Content, i, endPoint, endString) {
					continue
				}

				// A closer with one of the language's escape bytes after it is an
				// escape, such as the ''$ of a Nix indented string, so step over
				// the closer and the byte together and keep reading the string.
				if ignoreEscape && closerEscapedAt(fileJob.Content, i, endPoint, endString, closerEscapes) {
					for j := i + 1; j <= i+len(endString); j++ {
						if fileJob.ContentByteType != nil {
							fileJob.ContentByteType[j] = ByteTypeString
						}
					}
					i += len(endString)
					index = i
					continue
				}

				// A quote written twice is one quote of the string, so step over
				// the pair rather than closing on the first of them and opening a
				// new string on the second.
				if ignoreEscape && doubledQuote && doubledCloserAt(fileJob.Content, i, endPoint, endString) {
					i++
					index = i
					if fileJob.ContentByteType != nil {
						fileJob.ContentByteType[i] = ByteTypeString
					}
					continue
				}

				// Skip past the whole end delimiter. For multi byte terminators such
				// as the C++ raw string )" the trailing byte is itself a quote start,
				// so leaving the cursor on it would re-open a new string. See #175.
				return i + len(endString) - 1, SCode
			}
		}
	}

	return index, currentState
}

// closerRunsOn reports whether the closer that matched at index has one more of
// its own byte straight after it, for a closer that is three or more of the same
// byte, such as the """ of a Kotlin raw string. A string like that has no
// escape, so the only way it can end in a quote is a run of quotes longer than
// the closer, and it is the end of the run that closes it: """a"""" holds a".
// Closing at the start of the run would leave the extra quote to open a string
// that runs on to the next one in the file. The caller steps on a byte and
// matches again, which lands it on the end of the run.
func closerRunsOn(content []byte, index, endPoint int, closer []byte) bool {
	if len(closer) < 3 {
		return false
	}

	last := closer[len(closer)-1]
	for _, b := range closer {
		if b != last {
			return false
		}
	}

	next := index + len(closer)

	return next < endPoint && content[next] == last
}

// closerEscapedAt reports whether the closer that matched at index has one of
// the language's closer escape bytes straight after it, which makes the two an
// escape inside the string rather than its end. See Language.CloserEscapes.
func closerEscapedAt(content []byte, index, endPoint int, closer []byte, escapes []byte) bool {
	next := index + len(closer)

	return len(escapes) != 0 && next < endPoint && bytes.IndexByte(escapes, content[next]) != -1
}

// doubledCloserAt reports whether the closer of one byte that matched at index
// has a second one straight after it, which in a language that doubles its
// quotes is a quote inside the string rather than its end: @"say ""hi""" holds
// say "hi". A closer of more than one byte is never doubled, so the """ of a C#
// raw string still closes on a run of quotes. See closerRunsOn.
func doubledCloserAt(content []byte, index, endPoint int, closer []byte) bool {
	return len(closer) == 1 && index+1 < endPoint && content[index+1] == closer[0]
}

// This is a special state check pretty much only ever used by Python codebases
// but potentially it could be expanded to deal with other types
func docStringState(fileJob *FileJob, index int, endPoint int, endString []byte, currentState int64) (int, int64) {
	// It's not possible to enter this state without checking at least 1 byte so it is safe to check -1 here
	// without checking if it is out of bounds first
	for i := index; i < endPoint; i++ {
		index = i

		if fileJob.ContentByteType != nil {
			fileJob.ContentByteType[i] = ByteTypeComment
		}

		if fileJob.Content[i] == '\n' {
			return i, currentState
		}

		if fileJob.Content[i-1] != '\\' {
			if checkForMatchSingle(fileJob.Content[i], index, endPoint, endString, fileJob) {
				// So we have hit end of docstring at this point in which case check if only whitespace characters till the next
				// newline and if so we change to a comment otherwise to code
				// need to start the loop after ending definition of docstring, therefore adding the length of the string to
				// the index
				for j := index + len(endString); j <= endPoint; j++ {
					if fileJob.Content[j] == '\n' {
						printDebug("Found newline so docstring is comment")
						return i, SComment
					}

					if !isWhitespace(fileJob.Content[j]) {
						printDebugF("Found something not whitespace so is code: %s", string(fileJob.Content[j]))
						return i, SCode
					}
				}

				return i, SCode
			}
		}
	}

	return index, currentState
}

func codeState(
	fileJob *FileJob,
	index int,
	endPoint int,
	currentState int64,
	endString []byte,
	endComments [][]byte,
	langFeatures LanguageFeature,
) (int, int64, []byte, [][]byte, bool) {
	// Hacky fix to https://github.com/boyter/scc/issues/181
	if endPoint > len(fileJob.Content) {
		endPoint--
	}

	// Only byte classification needs to visit every byte. processFile hashes
	// the whole file for duplicate detection after CountStats returns.
	if fileJob.ContentByteType != nil {
		return codeStateSlow(fileJob, index, endPoint, currentState, endString, endComments, langFeatures)
	}

	content := fileJob.Content
	stop := langFeatures.TokenFirst
	start := index

	// The loop below stops a byte short of the end of the file, so the last
	// byte is handed back here on its own once the line has run that far.
	if index == endPoint && index == len(content)-1 {
		countCheckOnLastByte(fileJob, index, langFeatures)
		return index, currentState, endString, endComments, false
	}

	i := start
	for ; i < endPoint; i++ {
		curByte := content[i]

		// One load and one branch answers for the newline, the nul and every
		// byte that could open a token. Everything else is ordinary code and
		// the loop has no business looking at it.
		if !stop[curByte] {
			continue
		}

		index = i

		if curByte == '\n' {
			return i, currentState, endString, endComments, false
		}

		// The nul is the only byte that marks a file binary, so ask that of the
		// byte already in hand before reaching for the position and the global
		// that isBinary also wants. Reading them the other way round pays for
		// both on every token the scan stops on.
		if curByte == 0 && isBinary(i, curByte) {
			fileJob.Binary = true
			return i, currentState, endString, endComments, false
		}

		switch tokenType, offsetJump, endString := langFeatures.Tokens.Match(content[i:]); tokenType {
		case TString:
			// If we are in string state then check what sort of string so we know if docstring OR ignoreescape string
			i, ignoreEscape, stringEnd := prepareString(langFeatures, fileJob, index, offsetJump, endString)

			// It is safe to -1 here as to enter the code state we need to have
			// transitioned from blank to here hence i should always be >= 1
			// This check is to ensure we aren't in a character declaration
			// TODO this should use language features
			if content[i-1] != langFeatures.Escape {
				currentState = SString
			}

			return i, currentState, stringEnd, endComments, ignoreEscape

		case TSlcomment:
			// A line that already holds code counts as code whether the token
			// opened a comment on it or not, but a token spelled as a word still
			// needs its word boundary. Otherwise the REM in x.Remove(0) would
			// hide the rest of the line, its complexity and any string opened
			// there that runs on to the next line. The word is stepped over as a
			// code token is, falling out of the loop at the end rather than going
			// back to where it began.
			if langFeatures.WordComments && !commentOpensHere(content, index, offsetJump) {
				i += max(offsetJump, 1) - 1
				continue
			}
			currentState = SCommentCode
			return i, currentState, endString, endComments, false

		case TMlcomment:
			if langFeatures.Nested || len(endComments) == 0 {
				endComments = append(endComments, endString)
				currentState = SMulticommentCode
				// max(offsetJump, 1) because Trie.Match reports the depth its
				// walk reached, which is one short when the token runs to the
				// very end of the slice it was handed: there is no byte left to
				// stop on. For a token of a single byte that is zero, and the
				// step back by one drove the index to -1 and crashed the count
				// on a file ending in one. prepareString already clamps the same
				// way for the same reason.
				i += max(offsetJump, 1) - 1

				return i, currentState, endString, endComments, false
			}

		case TComplexity:
			length := checkLength(langFeatures.Tokens, content, i, offsetJump)
			if (index == 0 || !isIdentifierContinue(content[index-1])) && ibmiComplexityToken(fileJob, index, length) {
				fileJob.Complexity++
				fileJob.bumpComplexityLine()
				fileJob.bumpCognitive()
			}
			// Skip past the matched token so a shorter token overlapping it
			// (e.g. 為是 inside 恆為是) is not also counted. See #466.
			//
			// A jump to the end falls out of the loop rather than going back to
			// where the token began, which would have the next scan start inside
			// it and count the 為是 after all when 恆為是 ends the last line.
			i += length - 1

		case TComplexityPostfix:
			countComplexityPostfix(fileJob, index, offsetJump, langFeatures.PostfixExcludes)
			// Skip past it for the same reason, so the ? that ends a ?? is not
			// counted again in a language where ? is a check of its own.
			i += checkLength(langFeatures.Tokens, content, i, offsetJump) - 1

		case TCode:
			// Stepped over as a check is, falling out of the loop at the end
			// rather than going back to where the token began, which would have
			// the next scan count the If of an End If that ends the file.
			i += max(offsetJump, 1) - 1

		case THeredoc:
			if closer, last := heredocCloser(content, i+len(heredocOpener)); closer != nil {
				return last, SString, closer, endComments, true
			}
			i += len(heredocOpener) - 1
		}
	}

	// The byte at a time scan reports the last byte it looked at, which after a
	// run to the end is the one before endPoint, or endPoint itself when the
	// loop got there by stepping over a check, a code token or a word that only
	// looks like a comment, when one of them ends the file.
	if endPoint > start {
		index = min(i, endPoint+1) - 1
	}

	return index, currentState, endString, endComments, false
}

// codeStateSlow records a type for each byte during content classification.
func codeStateSlow(
	fileJob *FileJob,
	index int,
	endPoint int,
	currentState int64,
	endString []byte,
	endComments [][]byte,
	langFeatures LanguageFeature,
) (int, int64, []byte, [][]byte, bool) {
	// The last byte of the file, as in codeState.
	if index == endPoint && index == len(fileJob.Content)-1 {
		countCheckOnLastByte(fileJob, index, langFeatures)
		return index, currentState, endString, endComments, false
	}

	for i := index; i < endPoint; i++ {
		curByte := fileJob.Content[i]
		index = i

		if fileJob.ContentByteType != nil {
			fileJob.ContentByteType[i] = ByteTypeCode
		}

		if curByte == '\n' {
			return i, currentState, endString, endComments, false
		}

		if isBinary(i, curByte) {
			fileJob.Binary = true
			return i, currentState, endString, endComments, false
		}

		if shouldProcess(curByte, langFeatures.ProcessMask) {
			switch tokenType, offsetJump, endString := langFeatures.Tokens.Match(fileJob.Content[i:]); tokenType {
			case TString:
				// If we are in string state then check what sort of string so we know if docstring OR ignoreescape string
				i, ignoreEscape, stringEnd := prepareString(langFeatures, fileJob, index, offsetJump, endString)

				// It is safe to -1 here as to enter the code state we need to have
				// transitioned from blank to here hence i should always be >= 1
				// This check is to ensure we aren't in a character declaration
				// TODO this should use language features
				if fileJob.Content[i-1] != langFeatures.Escape {
					currentState = SString
				}

				return i, currentState, stringEnd, endComments, ignoreEscape

			case TSlcomment:
				// The same word boundary as codeState, see there. The word is
				// stepped over as a code token is, index and all, and its bytes
				// are code.
				if langFeatures.WordComments && !commentOpensHere(fileJob.Content, index, offsetJump) {
					end := i + max(offsetJump, 1) - 1
					markCode(fileJob, i+1, end)
					i, index = end, end
					continue
				}
				currentState = SCommentCode
				return i, currentState, endString, endComments, false

			case TMlcomment:
				if langFeatures.Nested || len(endComments) == 0 {
					endComments = append(endComments, endString)
					currentState = SMulticommentCode
					i += max(offsetJump, 1) - 1

					return i, currentState, endString, endComments, false
				}

			case TComplexity:
				length := checkLength(langFeatures.Tokens, fileJob.Content, i, offsetJump)
				if (index == 0 || !isIdentifierContinue(fileJob.Content[index-1])) && ibmiComplexityToken(fileJob, index, length) {
					fileJob.Complexity++
					fileJob.bumpComplexityLine()
					fileJob.bumpCognitive()
				}
				// Skip past the matched token so a shorter token overlapping it
				// (e.g. 為是 inside 恆為是) is not also counted. See #466. index
				// follows the jump, so a loop that ends here reports where it
				// landed, as codeState does. The bytes stepped over are code.
				end := i + length - 1
				markCode(fileJob, i+1, end)
				i, index = end, end

			case TComplexityPostfix:
				countComplexityPostfix(fileJob, index, offsetJump, langFeatures.PostfixExcludes)
				// Stepped over as in codeState. index follows the jump, so a loop
				// that ends here reports where it landed, as codeState does.
				end := i + checkLength(langFeatures.Tokens, fileJob.Content, i, offsetJump) - 1
				markCode(fileJob, i+1, end)
				i, index = end, end

			case TCode:
				// Stepped over as a check is, index and all, so a loop that ends
				// here does not have the next scan start inside the token. The
				// bytes stepped over are code.
				end := i + max(offsetJump, 1) - 1
				markCode(fileJob, i+1, end)
				i, index = end, end

			case THeredoc:
				if closer, last := heredocCloser(fileJob.Content, i+len(heredocOpener)); closer != nil {
					return last, SString, closer, endComments, true
				}
				i += len(heredocOpener) - 1
			}
		}
	}

	return index, currentState, endString, endComments, false
}

func commentState(fileJob *FileJob, index int, endPoint int, currentState int64, endComments [][]byte, endString []byte, langFeatures LanguageFeature) (int, int64, []byte, [][]byte) {
	for i := index; i < endPoint; i++ {
		curByte := fileJob.Content[i]
		index = i

		if fileJob.ContentByteType != nil {
			fileJob.ContentByteType[i] = ByteTypeComment
		}

		if curByte == '\n' {
			return i, currentState, endString, endComments
		}

		if checkForMatchSingle(curByte, index, endPoint, endComments[len(endComments)-1], fileJob) {
			// set offset jump here
			offsetJump := len(endComments[len(endComments)-1])
			endComments = endComments[:len(endComments)-1]

			if len(endComments) == 0 {
				// If we started as multiline code switch back to code so we count correctly
				// IE i := 1 /* for the lols */
				// TODO is that required? Might still be required to count correctly
				if currentState == SMulticommentCode {
					currentState = SCode // TODO pointless to change here, just set S_MULTICOMMENT_BLANK
				} else {
					currentState = SMulticommentBlank
				}
			}

			i += max(offsetJump, 1) - 1
			return i, currentState, endString, endComments
		}
		// Check if we are entering another multiline comment
		// This should come below check for match single as it speeds up processing
		if langFeatures.Nested || len(endComments) == 0 {
			if ok, offsetJump, endString := langFeatures.MultiLineComments.Match(fileJob.Content[i:]); ok != 0 {
				endComments = append(endComments, endString)
				i += max(offsetJump, 1) - 1

				return i, currentState, endString, endComments
			}
		}
	}

	return index, currentState, endString, endComments
}

func blankState(
	fileJob *FileJob,
	index int,
	currentState int64,
	endComments [][]byte,
	endString []byte,
	langFeatures LanguageFeature,
) (int, int64, []byte, [][]byte, bool) {
	// The first byte of a line that opens no token at all is the default case
	// below: ordinary code. The stop table answers that with one load, where
	// the trie walk that used to answer it started at the root of the tokens
	// and failed at its first step, and it is walked once for every line of
	// every file that starts with something the language has no token for.
	if !langFeatures.TokenFirst[fileJob.Content[index]] {
		currentState = SCode
		if fileJob.ContentByteType != nil {
			fileJob.ContentByteType[index] = ByteTypeCode
		}

		return index, currentState, endString, endComments, false
	}

	switch tokenType, offsetJump, endString := langFeatures.Tokens.Match(fileJob.Content[index:]); tokenType {
	case TMlcomment:
		if langFeatures.Nested || len(endComments) == 0 {
			endComments = append(endComments, endString)
			currentState = SMulticomment
			index += max(offsetJump, 1) - 1
			if fileJob.ContentByteType != nil {
				fileJob.ContentByteType[index] = ByteTypeComment
			}
			return index, currentState, endString, endComments, false
		}

	case TSlcomment:
		if commentTokenOpens(langFeatures, fileJob.Content, index, offsetJump) {
			currentState = SComment
			if fileJob.ContentByteType != nil {
				fileJob.ContentByteType[index] = ByteTypeComment
			}
			return index, currentState, endString, endComments, false
		}
		currentState = SCode
		if fileJob.ContentByteType != nil {
			fileJob.ContentByteType[index] = ByteTypeCode
		}

	case TString:
		index, ignoreEscape, endString := prepareString(langFeatures, fileJob, index, offsetJump, endString)

		for _, v := range langFeatures.Quotes {
			if v.End == string(endString) && v.DocString {
				currentState = SDocString
				if fileJob.ContentByteType != nil {
					fileJob.ContentByteType[index] = ByteTypeComment
				}
				return index, currentState, endString, endComments, ignoreEscape
			}
		}
		currentState = SString
		if fileJob.ContentByteType != nil {
			fileJob.ContentByteType[index] = ByteTypeString
		}
		return index, currentState, endString, endComments, ignoreEscape

	case TComplexity:
		currentState = SCode
		if fileJob.ContentByteType != nil {
			fileJob.ContentByteType[index] = ByteTypeCode
		}
		length := checkLength(langFeatures.Tokens, fileJob.Content, index, offsetJump)
		if (index == 0 || !isIdentifierContinue(fileJob.Content[index-1])) && ibmiComplexityToken(fileJob, index, length) {
			fileJob.Complexity++
			fileJob.bumpComplexityLine()
			fileJob.bumpCognitive()
		}
		// Skip past the matched token so a shorter token overlapping it
		// (e.g. 為是 inside 恆為是) is not also counted. See #466. The bytes
		// stepped over are code.
		end := index + length - 1
		markCode(fileJob, index, end)
		index = end

	case TComplexityPostfix:
		currentState = SCode
		countComplexityPostfix(fileJob, index, offsetJump, langFeatures.PostfixExcludes)
		end := index + checkLength(langFeatures.Tokens, fileJob.Content, index, offsetJump) - 1
		markCode(fileJob, index, end)
		index = end

	case TCode:
		currentState = SCode
		// The bytes stepped over are code, as for a check above.
		end := index + max(offsetJump, 1) - 1
		markCode(fileJob, index, end)
		index = end

	case THeredoc:
		if closer, last := heredocCloser(fileJob.Content, index+len(heredocOpener)); closer != nil {
			currentState = SString
			if fileJob.ContentByteType != nil {
				fileJob.ContentByteType[index] = ByteTypeString
			}
			return last, currentState, closer, endComments, true
		}
		currentState = SCode
		if fileJob.ContentByteType != nil {
			fileJob.ContentByteType[index] = ByteTypeCode
		}
		index += len(heredocOpener) - 1

	default:
		currentState = SCode
		if fileJob.ContentByteType != nil {
			fileJob.ContentByteType[index] = ByteTypeCode
		}
	}

	return index, currentState, endString, endComments, false
}

// maxRawStringDelimiter is the longest delimiter a C++ raw string may name,
// which the standard puts at 16 characters.
const maxRawStringDelimiter = 16

// rawStringEnd reads the delimiter a raw string names for itself and builds the
// closer from it. index points at the first byte after the start token, so for
// R"tag( it points at the t, and the closer that comes back is )tag". The
// second return is the index of the opening bracket, or -1 when there is no
// delimiter to be had, which is not valid C++ and is left to the plain string
// that the quote of the start token opens.
func rawStringEnd(content []byte, index int, terminator byte) ([]byte, int) {
	// The delimiter may be up to maxRawStringDelimiter bytes, so the bracket
	// that ends it sits one past that at the longest, and the bound has to
	// reach it. Stopping a byte short left a raw string with a full length
	// delimiter unrecognised, and the plain quote it fell back to opened a
	// string that ran to the end of the file.
	limit := index + maxRawStringDelimiter + 1
	if limit > len(content) {
		limit = len(content)
	}

	for i := index; i < limit; i++ {
		switch content[i] {
		case '(':
			end := make([]byte, 0, (i-index)+2)
			end = append(end, ')')
			end = append(end, content[index:i]...)

			return append(end, terminator), i
		case ')', '\\', ' ', '\t', '\n', '\r':
			// none of these may appear in a delimiter, so there is no raw string here
			return nil, -1
		}
	}

	return nil, -1
}

const heredocOpener = "<<"

// heredocCloser reads the word a heredoc names for its closer. after is the
// first byte past the <<. The closer that comes back is the word behind a
// newline, or behind a newline and a tab for the <<- form that lets the closer
// be indented with tabs, and stringState hands a closer of that shape to
// heredocState. The second return is the last byte of the word as written,
// quote included, or -1 when there is no heredoc here.
//
// A << with no word after it is a shift in an arithmetic expansion, and a third
// < makes a here-string, so neither is one. A word with no line anywhere below
// it to close it is not taken either: $((1 << n)) reads like a heredoc named n,
// and opening one there would count the rest of the file as a string.
func heredocCloser(content []byte, after int) ([]byte, int) {
	if after >= len(content) || content[after] == '<' {
		return nil, -1
	}

	tabs := false
	if content[after] == '-' {
		tabs = true
		after++
	}

	for after < len(content) && (content[after] == ' ' || content[after] == '\t') {
		after++
	}

	if after >= len(content) {
		return nil, -1
	}

	var word []byte
	last := -1
	switch content[after] {
	case '\'', '"':
		quote := content[after]
		for i := after + 1; i < len(content) && content[i] != '\n'; i++ {
			if content[i] == quote {
				word, last = content[after+1:i], i
				break
			}
		}
	default:
		start := after
		if content[start] == '\\' {
			start++
		}
		// A word that opens with a digit is a shift by a number, as in 1<<2.
		if start < len(content) && isIdentifierContinue(content[start]) && (content[start] < '0' || content[start] > '9') {
			i := start
			for i < len(content) && isIdentifierContinue(content[i]) {
				i++
			}
			word, last = content[start:i], i-1
		}
	}

	if len(word) == 0 || !heredocClosedBelow(content, last+1, word, tabs) {
		return nil, -1
	}

	closer := make([]byte, 0, len(word)+2)
	closer = append(closer, '\n')
	if tabs {
		closer = append(closer, '\t')
	}

	return append(closer, word...), last
}

// heredocClosedBelow reports whether a line from index on holds the closer
// word and nothing else.
func heredocClosedBelow(content []byte, index int, word []byte, tabs bool) bool {
	for index < len(content) {
		found := bytes.Index(content[index:], word)
		if found == -1 {
			return false
		}

		index += found
		if heredocClosesAt(content, index, word, tabs) {
			return true
		}
		index++
	}

	return false
}

// heredocClosesAt reports whether the word at index is a heredoc closer: alone
// on its line, with nothing before it, or only tabs for the <<- form, and
// nothing after it but the line ending.
func heredocClosesAt(content []byte, index int, word []byte, tabs bool) bool {
	if !bytes.HasPrefix(content[index:], word) {
		return false
	}

	before := index - 1
	for tabs && before >= 0 && content[before] == '\t' {
		before--
	}
	if before >= 0 && content[before] != '\n' {
		return false
	}

	end := index + len(word)
	if end < len(content) && content[end] == '\r' {
		end++
	}

	return end >= len(content) || content[end] == '\n'
}

// heredocState is stringState for the body of a heredoc, whose closer can only
// be a whole line. A line that is not the closer is all string, so the scan
// runs to its newline in one step, stopping where stringState would.
func heredocState(fileJob *FileJob, index int, endPoint int, closer []byte) (int, int64) {
	word, tabs := closer[1:], false
	if word[0] == '\t' {
		word, tabs = word[1:], true
	}

	closes := heredocClosesAt(fileJob.Content, index, word, tabs)

	// Where stringState would stop: on the last byte of the closer, on the
	// newline, or on the byte before endPoint when the line runs to it.
	stop := index
	switch {
	case closes:
		stop = index + len(word) - 1
	case index < endPoint:
		stop = endPoint - 1
		if j := bytes.IndexByte(fileJob.Content[index:endPoint], '\n'); j >= 0 {
			stop = index + j
		}
	}

	if fileJob.ContentByteType != nil {
		for i := index; i <= stop; i++ {
			fileJob.ContentByteType[i] = ByteTypeString
		}
	}

	if closes {
		return stop, SCode
	}

	return stop, SString
}

// Advance over a string prefix and report whether escapes are literal. The
// third return is a closer read out of the file, which is nil for every string
// whose closer the language already knows.
func prepareString(langFeatures LanguageFeature, fileJob *FileJob, index, tokenLength int, endString []byte) (int, bool, []byte) {
	ignoreEscape := false

	// loop over the string states and if we have the special flag match, and if so we need to ensure we can handle them
	for i := 0; i < len(langFeatures.Quotes); i++ {
		if langFeatures.Quotes[i].DocString || langFeatures.Quotes[i].IgnoreEscape || langFeatures.Quotes[i].Delimited {
			// If so we need to check if where we are falls into these conditions
			isMatch := true
			for j := 0; j < len(langFeatures.Quotes[i].Start); j++ {
				if len(fileJob.Content) <= index+j || fileJob.Content[index+j] != langFeatures.Quotes[i].Start[j] {
					isMatch = false
					break
				}
			}

			// If we have a match then jump ahead enough so we don't pick it up again for cases like @"
			if isMatch {
				ignoreEscape = true
				afterStart := index + len(langFeatures.Quotes[i].Start)

				// A raw string naming its own closer has that closer read out of
				// the file here, the cursor landing on the opening bracket so the
				// delimiter is not walked again. A start token with nothing that
				// can follow it is not a raw string, and falls through to the
				// plain string its own quote opens.
				if langFeatures.Quotes[i].Delimited {
					end := langFeatures.Quotes[i].End
					if rawEnd, bracket := rawStringEnd(fileJob.Content, afterStart, end[len(end)-1]); bracket != -1 {
						return bracket, ignoreEscape, rawEnd
					}
				}

				// Report the last byte of the opening token, the same as the plain
				// path below does with tokenLength. The caller steps on one byte
				// before it looks again, so returning the byte after the token
				// instead would step over the first byte of the string: for a one
				// byte quote that is the closer of an empty string, and '' would
				// swallow every line under it until something else closed it.
				index = afterStart - 1

				// Clamp to the last byte when the start token ends the file, such as a
				// Python file whose final bytes are """ with no trailing newline. Left
				// unbounded the caller lands on len(Content) and blankState writes past
				// the end of ContentByteType, and the final line is never counted.
				if index >= len(fileJob.Content) {
					index = len(fileJob.Content) - 1
				}
				return index, ignoreEscape, endString
			}
		}
	}

	return index + max(tokenLength, 1) - 1, ignoreEscape, endString
}

// headerComments tracks comment-only lines before the first code line.
// Unique-line and character statistics also need their physical line numbers.
type headerComments struct {
	count  int64
	ranges []LineRange
}

func (h *headerComments) record(code, first, count int64) {
	if h == nil || code != 0 {
		return
	}
	h.count += count
	if UlocMode || MaxMean {
		h.recordRange(int(first), int(count))
	}
}

func (h *headerComments) recordRange(first, count int) {
	if n := len(h.ranges); n > 0 {
		previous := &h.ranges[n-1]
		if previous.Start+previous.Count == first {
			previous.Count += count
			return
		}
	}
	h.ranges = append(h.ranges, LineRange{Start: first, Count: count})
}

func (job *FileJob) reportedLines() iter.Seq[string] {
	content := string(job.Content)
	if h := job.headerComments; h != nil && len(h.ranges) > 0 {
		ranges := h.ranges
		var blanks strings.Builder
		lineNumber := 0
		for line := range strings.Lines(content) {
			lineNumber++
			content = content[len(line):]
			if lineNumber < ranges[0].Start {
				blanks.WriteString(line)
			} else if lineNumber+1 == ranges[0].Start+ranges[0].Count {
				ranges = ranges[1:]
				if len(ranges) == 0 {
					break
				}
			}
		}
		if blanks.Len() > 0 {
			blanks.WriteString(content)
			content = blanks.String()
		}
		if len(content) == 0 {
			return strings.Lines("")
		}
	}
	return strings.SplitSeq(strings.TrimRight(content, "\n"), "\n")
}

// normalizeGeneratedDir normalizes a directory specification for generated
// directory matching, converting separators to forward slashes and stripping
// leading/trailing slashes and degenerate path segments.
func normalizeGeneratedDir(raw string) string {
	d := strings.TrimSpace(filepath.ToSlash(raw))
	if d == "" {
		return ""
	}
	d = path.Clean(d)
	d = strings.Trim(d, "/")
	if d == "" || d == "." || d == ".." {
		return ""
	}
	return d
}

// normalizeGeneratedDirs normalizes a slice of directory specifications and
// drops empty or degenerate entries.
func normalizeGeneratedDirs(dirs []string) []string {
	fixed := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		if normalized := normalizeGeneratedDir(dir); normalized != "" {
			fixed = append(fixed, normalized)
		}
	}
	return fixed
}

// dirMatchesSuffix reports whether dir ends with suffix on a path segment boundary.
func dirMatchesSuffix(dir, suffix string) bool {
	if len(dir) < len(suffix) || !strings.HasSuffix(dir, suffix) {
		return false
	}
	return len(dir) == len(suffix) || dir[len(dir)-len(suffix)-1] == '/'
}

// isGeneratedDir reports whether location resides within any directory matching
// an entry in dirs (matching whole directory-segment suffixes).
// Entries in dirs are expected to be pre-normalized (via normalizeGeneratedDirs).
func isGeneratedDir(location string, dirs []string) bool {
	if len(dirs) == 0 || location == "" {
		return false
	}

	baseDir := path.Dir(filepath.ToSlash(location))
	if baseDir == "." || baseDir == "" || baseDir == "/" {
		return false
	}

	for _, d := range dirs {
		if d == "" {
			continue
		}
		for dir := baseDir; ; {
			if dirMatchesSuffix(dir, d) {
				return true
			}
			idx := strings.LastIndexByte(dir, '/')
			if idx <= 0 {
				break
			}
			dir = dir[:idx]
		}
	}
	return false
}

// CountStats will process the fileJob
// If the file contains anything even just a newline its line count should be >= 1.
// If the file has a size of 0 its line count should be 0.
// Newlines belong to the line they started on so a file of \n means only 1 line
// This is the 'hot' path for the application and needs to be as fast as possible
func CountStats(fileJob *FileJob) {
	fileJob.headerComments = nil
	// If the file has a length of 0 it is empty then we say it has no lines
	if fileJob.Bytes == 0 {
		fileJob.Lines = 0
		if Generated && isGeneratedDir(fileJob.Location, GeneratedDirs) {
			fileJob.Generated = true
			fileJob.Language = fileJob.Language + " (gen)"
			printWarnF("%s identified as isGenerated by directory name", fileJob.Filename)
		}
		return
	}

	endPoint := int(fileJob.Bytes - 1)
	currentState := SBlank
	endComments := [][]byte{}
	endString := []byte{}

	// TODO needs to be set via langFeatures.Quotes[0].IgnoreEscape for the matching feature
	ignoreEscape := false
	if fileJob.TrackComplexityLines {
		fileJob.ComplexityLine = append(fileJob.ComplexityLine, 0)
		if Cognitive {
			fileJob.CognitiveLine = append(fileJob.CognitiveLine, 0)
		}
	}

	if fileJob.ClassifyContent {
		fileJob.ContentByteType = make([]byte, fileJob.Bytes)
	}

	if IgnoreHeaderComments {
		fileJob.headerComments = &headerComments{}
		// Keep physical line numbers for callbacks, per-line complexity and the
		// large-file cutoff. A file stopped by the cutoff has nil Content.
		defer func() {
			if fileJob.Content != nil {
				fileJob.Lines -= fileJob.headerComments.count
				fileJob.Comment -= fileJob.headerComments.count
			}
		}()
	}

	bomSkip := checkBomSkip(fileJob)

	// The main loop lives in its own function so a language with a counter of
	// its own can stand in for it while everything after it stays shared. It
	// reports whether it ran to the end of the file: a binary marker, a large
	// file cut short or a callback asking to stop all end the count there and
	// the work below is not wanted.
	if count := counterFor(fileJob); count != nil {
		if !count(fileJob, bomSkip, endPoint) {
			return
		}
	} else {
		// Specialised counters have their own tables and never need this lock.
		LanguageFeaturesMutex.Lock()
		langFeatures := LanguageFeatures[fileJob.Language]
		LanguageFeaturesMutex.Unlock()

		if langFeatures.TokenFirst == nil {
			langFeatures.TokenFirst = emptyTokenFirst
		}
		if langFeatures.Complexity == nil {
			langFeatures.Complexity = &Trie{}
		}
		if langFeatures.SingleLineComments == nil {
			langFeatures.SingleLineComments = &Trie{}
		}
		if langFeatures.MultiLineComments == nil {
			langFeatures.MultiLineComments = &Trie{}
		}
		if langFeatures.Strings == nil {
			langFeatures.Strings = &Trie{}
		}
		if langFeatures.Tokens == nil {
			langFeatures.Tokens = &Trie{}
		}

		if fileJob.Language != "IBM i DDS" && noTokensAtAll(langFeatures) && specialisedCounterEligible(fileJob) {
			if !countLoopNoTokens(fileJob, bomSkip, endPoint) {
				return
			}
		} else if !countLoopGeneric(fileJob, langFeatures, bomSkip, endPoint, currentState, endString, endComments, ignoreEscape) {
			return
		}
	}

	if UlocMode {
		uloc := map[string]struct{}{}
		for l := range fileJob.reportedLines() {
			uloc[l] = struct{}{}
		}
		fileJob.Uloc = len(uloc)
	}

	if MaxMean {
		for l := range fileJob.reportedLines() {
			fileJob.LineLength = append(fileJob.LineLength, len(l))
		}
	}

	isGenerated := false

	if Generated {
		if isGeneratedDir(fileJob.Location, GeneratedDirs) {
			fileJob.Generated = true
			fileJob.Language = fileJob.Language + " (gen)"
			isGenerated = true
			printWarnF("%s identified as isGenerated by directory name", fileJob.Filename)
		} else {
			headLen := min(1000, len(fileJob.Content))
			head := bytes.ToLower(fileJob.Content[0:headLen])
			for _, marker := range GeneratedMarkers {
				if bytes.Contains(head, bytes.ToLower([]byte(marker))) {
					fileJob.Generated = true
					fileJob.Language = fileJob.Language + " (gen)"
					isGenerated = true
					printWarnF("%s identified as isGenerated with heading comment", fileJob.Filename)
					break
				}
			}
		}
	}

	// check if 0 as well to avoid divide by zero https://github.com/boyter/scc/issues/223
	if !isGenerated && Minified && fileJob.Lines != 0 {
		avgLineByteCount := len(fileJob.Content) / int(fileJob.Lines)
		minifiedGeneratedCheck(avgLineByteCount, fileJob)
	}

	if fileJob.TrackComplexityLines {
		fileJob.ComplexityLine = fileJob.ComplexityLine[:fileJob.Lines]
		if Cognitive {
			fileJob.CognitiveLine = fileJob.CognitiveLine[:fileJob.Lines]
		}
	}
}

func minifiedGeneratedCheck(avgLineByteCount int, fileJob *FileJob) {
	if avgLineByteCount >= MinifiedGeneratedLineByteLength {
		fileJob.Minified = true
		fileJob.Language = fileJob.Language + " (min)"
		printWarnF("%s identified as minified/generated with average line byte length of %d >= %d", fileJob.Filename, avgLineByteCount, MinifiedGeneratedLineByteLength)
	} else {
		printDebugF("%s not identified as minified/generated with average line byte length of %d < %d", fileJob.Filename, avgLineByteCount, MinifiedGeneratedLineByteLength)
	}
}

// Check if we have any Byte Order Marks (BOM) in front of the file
func checkBomSkip(fileJob *FileJob) int {
	// UTF-8 BOM which if detected we should skip the BOM as we can then count correctly
	// []byte is UTF-8 BOM taken from https://en.wikipedia.org/wiki/Byte_order_mark#Byte_order_marks_by_encoding
	if bytes.HasPrefix(fileJob.Content, []byte{239, 187, 191}) {
		printWarnF("UTF-8 BOM found for file %s skipping 3 bytes", fileJob.Filename)
		return 3
	}

	// If we have one of the other BOM then we might not be able to count correctly so if verbose let the user know
	if Verbose {
		for _, v := range ByteOrderMarks {
			if bytes.HasPrefix(fileJob.Content, v) {
				printWarnF("BOM found for file %s indicating it is not ASCII/UTF-8 and may be counted incorrectly or ignored as a binary file", fileJob.Filename)
			}
		}
	}

	return 0
}

func pathExcluded(location string, excludePathRegexes []*regexp.Regexp) bool {
	for _, re := range excludePathRegexes {
		if re.MatchString(location) {
			return true
		}
	}
	return false
}

// atLeastOneWorker keeps a pool size sane. A count of zero, which the flags
// accept, would start no goroutines at all: nothing would drain the queue, the
// stage below would see it closed and the run would report a tree of no files
// and exit successfully. A run that counts nothing and says so quietly is worse
// than one that is slow, so the floor is one worker.
func atLeastOneWorker(workers int) int {
	if workers < 1 {
		return 1
	}

	return workers
}

// A channel send copies the array, so the producer can immediately reuse
// its buffer. The first nil ends a partial batch. See FILE_JOB_BATCHES.md
// for the measurements behind the 16-job cap.
type fileJobBatch [16]*FileJob

// Flush after adding the file that reaches this threshold. A single large
// file can exceed it and should be handed to a reader immediately.
const fileJobBatchBytes = 128 << 10

// Callers without a guarantee of distinct paths always check for repeats.
func startFileJobProducer(potentialFilesQueue chan []*gocodewalker.File, filePaths []string, excludePathRegexes []*regexp.Regexp, fileListQueue chan fileJobBatch) {
	produceJobs(potentialFilesQueue, filePaths, excludePathRegexes, fileListQueue, false)
}

// produceJobs stats what the walker found and turns it into the
// FileJobs the readers consume, closing fileListQueue once the walk is done and
// every path has been handled.
//
// The stat is done by a pool rather than by one goroutine. A single goroutine
// could not keep up with the walker in front of it or the readers behind it, so
// it sat between a queue that was always full and one that was always empty:
// the readers spent the run parked, and every file the stat goroutine produced
// had to wake a sleeping thread to hand it over. On the Linux kernel that cost
// 100,000 futex calls and roughly a third of the wall clock. A pool keeps the
// read queue non-empty, so the readers stay on their cores and the wakes go
// away — futex calls drop to about 6,000 and the count runs 1.5x faster.
func produceJobs(potentialFilesQueue chan []*gocodewalker.File, filePaths []string, excludePathRegexes []*regexp.Regexp, fileListQueue chan fileJobBatch, uniquePaths bool) {
	var wg sync.WaitGroup

	if potentialFilesQueue != nil {
		for i := 0; i < atLeastOneWorker(FileListJobWorkers); i++ {
			wg.Go(func() {
				builder := fileJobBuilder{uniquePaths: uniquePaths}
				if isLazy {
					builder.loaded = make(map[string]bool)
				}

				// Send the first job immediately, then double the target on
				// each send so short walks can use several readers too.
				var jobs fileJobBatch
				var size int64
				used, limit := 0, 1
				for fis := range potentialFilesQueue {
					for _, fi := range fis {
						if pathExcluded(fi.Location, excludePathRegexes) {
							continue
						}

						// Ask the name first. Whether a file is one this run counts
						// at all is settled by its extension and the include and
						// exclude lists, none of which need a system call, so a run
						// told to count one language does not stat the rest of the
						// tree to find that out.
						guess, ok := detectForJob(fi.Location, fi.Filename)
						if !ok {
							continue
						}

						fileInfo, err := os.Lstat(fi.Location)
						if err != nil || fileInfo.IsDir() {
							continue
						}

						job := builder.newFileJobGuessed(fi.Location, fi.Filename, fileInfo, guess)
						if job == nil {
							continue
						}

						jobs[used] = job
						used++
						size += job.Bytes
						if used == limit || size >= fileJobBatchBytes {
							fileListQueue <- jobs
							jobs = fileJobBatch{}
							used, size = 0, 0
							limit = min(len(jobs), limit*2)
						}
					}
				}
				if used > 0 {
					fileListQueue <- jobs
				}
			})
		}
	}

	go func() {
		for _, f := range filePaths {
			fileInfo, err := os.Lstat(f)
			if err != nil {
				continue
			}

			if fileJob := newFileJob(f, filepath.Base(f), fileInfo); fileJob != nil {
				fileListQueue <- fileJobBatch{fileJob}
			}
		}

		wg.Wait()
		close(fileListQueue)
	}()
}

// Reads and processes files from input chan in parallel, and sends results to
// output chan
func (ctx processorContext) fileProcessorWorker(input chan fileJobBatch, output chan *FileJob) {
	var startTime, fileCount atomic.Int64
	var gcEnabled atomic.Bool
	var wg sync.WaitGroup

	for i := 0; i < atLeastOneWorker(FileProcessJobWorkers); i++ {
		wg.Go(func() {
			reader := NewFileReader()

			// Each worker folds into totals of its own, which nothing else
			// touches for the length of the run, and merges them once when it
			// is done. See summariseInWorkers.
			var totals *summaryTotals
			if ctx.summary != nil {
				totals = newSummaryTotals(false, false, false)
				defer func() { ctx.summary.mergeLocked(totals) }()
			}

			for jobs := range input {
				for _, job := range jobs {
					if job == nil {
						break
					}

					if Debug && startTime.Load() == 0 {
						startTime.CompareAndSwap(0, makeTimestampMilli())
					}

					if IgnoreGenerated && isGeneratedDir(job.Location, GeneratedDirs) {
						printWarnF("skipping generated file: %s", job.Location)
						continue
					}

					loc := job.Location
					if job.Symlocation != "" {
						loc = job.Symlocation
					}

					var fileStartTime int64
					if Trace {
						fileStartTime = makeTimestampNano()
					}
					content, err := reader.ReadFile(loc, int(job.Bytes))
					// Stop updating the shared count once a worker claims the threshold.
					if !gcEnabled.Load() && fileCount.Add(1) >= int64(GcFileCount) &&
						gcEnabled.CompareAndSwap(false, true) {
						debug.SetGCPercent(gcPercent)
						printWarn("read file limit exceeded GC re-enabled")
					}

					if Trace {
						printTraceF("nanoseconds read into memory: %s: %d", job.Location, makeTimestampNano()-fileStartTime)
					}

					if err == nil {
						job.Content = content
						if ctx.processFile(job) {
							if totals != nil {
								totals.add(job)
							} else {
								output <- job
							}
						}
					} else {
						printWarnF("error reading: %s %s", job.Location, err)
					}
				}
			}
		})
	}

	go func() {
		wg.Wait()
		close(output)

		printDebugF("milliseconds reading files into memory: %d", makeTimestampMilli()-startTime.Load())
	}()
}

// Process a single file
// File must have been read to job.Content already
func (ctx processorContext) processFile(job *FileJob) bool {
	var fileStartTime int64
	if Trace {
		fileStartTime = makeTimestampNano()
	}

	// UTF-16 with a BOM is counted as the UTF-8 it decodes to, from language
	// detection on, so every step sees the same text. The counters walk
	// job.Bytes as the content length, so it follows the decoded text while
	// counting and goes back to the size on disk for the report.
	if decoded, ok := decodeUTF16BOM(job.Content); ok {
		diskBytes := job.Bytes
		job.Content = decoded
		job.Bytes = int64(len(decoded))
		defer func() { job.Bytes = diskBytes }()
	}

	contents := job.Content

	// Needs to always run to ensure the language is set
	job.Language = DetermineLanguage(job.Filename, job.Language, job.PossibleLanguages, job.Content)

	remapped := false
	if len(ctx.remap.all) != 0 {
		ctx.hardRemapLanguage(job)
	}

	// If the type is #! we should check to see if we can identify
	if job.Language == SheBang {
		if len(ctx.remap.unknown) != 0 {
			remapped = ctx.unknownRemapLanguage(job)
		}

		// if we didn't remap we then want to see if it's a #! map
		if !remapped {
			cutoff := min(200, len(contents))

			lang, err := DetectSheBang(contents[:cutoff])
			if err != nil {
				printWarnF("unable to determine #! language for %s", job.Location)
				return false
			}

			printWarnF("detected #! %s for %s", lang, job.Location)
			job.Language = lang
			LoadLanguageFeature(lang)
		}
	}

	CountStats(job)

	if Duplicates {
		// Over the whole of the file, not the bytes the counter happened to
		// look at. The digest used to be fed a byte at a time from codeState,
		// which skipped comments and whitespace, so two files with the same
		// code and different comments hashed alike without counting alike.
		// Which of them survived was then whichever worker got here first, and
		// the totals moved from run to run: the same tree answered ten
		// different line counts in ten runs.
		//
		// The language goes in with the bytes because the bytes alone do not
		// say what they count as. examples/language holds test.tf and
		// test.tofu, which are byte for byte the same file, and Terraform reads
		// 23 branches in it where OpenTofu reads 25. Hashing content alone made
		// them duplicates of each other and kept whichever arrived first, so
		// one run in ten reported the other one's complexity. With the language
		// in the digest a duplicate set is a set of files that count
		// identically, which is what lets it not matter which one is kept.
		sum := blake2b.Sum256(job.Content)
		keyed := blake2b.Sum256(append([]byte(job.Language+"\x00"), sum[:]...))
		jobHash := keyed[:]

		duplicates.mux.Lock()
		if duplicates.Check(job.Bytes, jobHash) {
			printWarnF("skipping duplicate file: %s", job.Location)
			duplicates.mux.Unlock()
			return false
		}

		duplicates.Add(job.Bytes, jobHash)
		duplicates.mux.Unlock()
	}

	if IgnoreMinified && job.Minified {
		printWarnF("skipping minified file: %s", job.Location)
		return false
	}

	if IgnoreGenerated && job.Generated {
		printWarnF("skipping generated file: %s", job.Location)
		return false
	}

	if NoLarge && job.Lines >= LargeLineCount {
		printWarnF("skipping large file due to line length: %s", job.Location)
		return false
	}

	if Trace {
		printTraceF("nanoseconds process: %s: %d", job.Location, makeTimestampNano()-fileStartTime)
	}

	if job.Binary {
		printWarnF("skipping file identified as binary: %s", job.Location)
		return false
	}

	// This needs to be at the end so we can ensure duplicate detection et.al run first
	// avoiding inflating the counts
	if UlocMode {
		ulocMutex.Lock()

		for l := range job.reportedLines() {
			ulocGlobalCount[l] = struct{}{}

			_, ok := ulocLanguageCount[job.Language]
			if !ok {
				ulocLanguageCount[job.Language] = map[string]struct{}{}
			}
			ulocLanguageCount[job.Language][l] = struct{}{}
		}
		ulocMutex.Unlock()
	}

	return true
}

func (ctx processorContext) hardRemapLanguage(job *FileJob) bool {
	remapped := false
	cutoff := min(1000, len(job.Content)) // at most 1000 bytes into the file to look

	for _, rule := range ctx.remap.all {
		if bytes.Contains(job.Content[:cutoff], rule.pattern) {
			job.Language = rule.language
			remapped = true
			printWarnF("hard remapping: %s to %s", job.Location, job.Language)
		}
	}

	return remapped
}

func (ctx processorContext) unknownRemapLanguage(job *FileJob) bool {
	remapped := false
	cutoff := min(1000, len(job.Content)) // at most 1000 bytes into the file to look

	for _, rule := range ctx.remap.unknown {
		if bytes.Contains(job.Content[:cutoff], rule.pattern) {
			job.Language = rule.language
			remapped = true
			printWarnF("unknown remapping: %s to %s", job.Location, job.Language)
		}
	}

	return remapped
}

// In a literate Haskell file only Bird tracks and LaTeX code blocks
// contain source. Keep the original bytes for callbacks and line lengths.
func literateHaskellLine(content []byte, inBlock *bool) (prose, bird bool) {
	line, _, _ := bytes.Cut(content, []byte{'\n'})
	line = bytes.TrimRight(line, " \t\r")
	switch {
	case *inBlock:
		if !bytes.Equal(line, []byte("\\end{code}")) {
			return false, false
		}
		*inBlock = false
	case bytes.Equal(line, []byte("\\begin{code}")):
		*inBlock = true
	case len(line) == 0:
		return false, false
	case line[0] == '>':
		return false, true
	}
	return true, false
}

// countLoopGeneric walks a file byte by byte for any language, driven by the
// tries built from its entry in languages.json. It returns false when it ended
// the count early, which leaves the work after the loop undone.
func countLoopGeneric(fileJob *FileJob, langFeatures LanguageFeature, bomSkip, endPoint int, currentState int64, endString []byte, endComments [][]byte, ignoreEscape bool) bool {
	//We want to track cognitive complexity nesting. Cognitive complexity
	//means we assign higher complexity to nested branch conditions, so
	//
	//if something:
	//    if otherthing:
	//
	//would be assigned a higher complexity than
	//
	//if something:
	//if otherthing:
	//
	//because the nested if requires more mental overhead. To do this we need to track
	//how nested each condition is when we hit it. We do this by counting the number of
	//whitespace characters are in front of the condition.
	//This is an appoximation, true for languages like Python, and probably true for anything
	//else. However, the benefit of this approach is that it's almost free from a CPU point of view
	//and the increase in spotting complex code, is genuinely useful.
	var indentStack []int
	lineStart := bomSkip
	needIndent := true

	content := fileJob.Content
	// A language a custom file replaced counts under the user's rules only:
	// the fixed-column handling below is keyed on the built-in language
	// names, so it stands down for overrides.
	overridden := customOverriddenNames[fileJob.Language]
	literate := !overridden && fileJob.Language == "Haskell" && fileJob.Extension == "lhs"
	inBlock := false
	var resume int64
	rpg := !overridden && (fileJob.Language == "RPG" || fileJob.Language == "RPGLE" || fileJob.Language == "SQLRPGLE")
	cobol := !overridden && fileJob.Language == "COBOL"
	fixedColumns := cobol || (!overridden && fileJob.Language == "IBM i DDS") || (rpg && (fileJob.Language == "RPG" || !rpgFullyFree(content[bomSkip:])))
	sequenceColumns := 5
	if cobol {
		sequenceColumns = 6
	}
	nextFixed, formatChanged := false, false
	rpgData := false
	// Hoisted because neither changes for the life of the loop and both are
	// read on every byte of the file.
	byteType := fileJob.ContentByteType
	total := int(fileJob.Bytes)

	for index := bomSkip; index < total; index++ {
		curByte := content[index]
		if index == lineStart {
			if literate {
				// Prose must not close a comment spanning two code sections.
				if resume != 0 {
					currentState, resume = resume, 0
				}
				prose, bird := literateHaskellLine(content[index:], &inBlock)
				if prose {
					resume = currentState
					currentState = SComment
				} else if bird {
					curByte = ' '
				}
			}
			if cobol {
				nextFixed, formatChanged = cobolSourceFormat(content[index:])
			}
			if rpg && (index != bomSkip || fixedColumns) && bytes.HasPrefix(content[index:], []byte("**")) {
				rpgData = true
				fixedColumns = false
			}
		}
		if fixedColumns {
			if index == lineStart && currentState == SBlank && ((!cobol && rpgCommentLine(content[index:])) || (cobol && cobolCommentLine(content[index:]))) {
				currentState = SComment
			}
			// Ignore the sequence area; COBOL also reserves column 7 for indicators.
			if (index-lineStart < sequenceColumns || (cobol && (index-lineStart >= 72 || (index-lineStart == 6 && currentState != SComment)))) && curByte != '\n' {
				curByte = ' '
			}
		}

		if byteType != nil {
			byteType[index] = stateToByteType(currentState)
		} else if !fixedColumns && index < endPoint && isBlankRun[curByte] {
			// A run of spaces, tabs and carriage returns changes nothing: no
			// state moves, no line ends, and the only byte of it the loop has
			// anything to say about is the last. Walking it a byte at a time
			// costs the whole of the loop body for each one, so find the end of
			// the run and carry on from there. The newline is deliberately not
			// in the table, because a line ends on it.
			next := index + 1
			for next < endPoint && isBlankRun[content[next]] {
				next++
			}
			index = next
			curByte = content[index]
		}

		// Based on our current state determine if the state should change by checking
		// what the character is. The below is very CPU bound so need to be careful if
		// changing anything in here and profile/measure afterwards!
		// NB that the order of the if statements matters and has been set to what in benchmarks is most efficient
		if !isWhitespace(curByte) {
			if rpgData {
				currentState = SCode
			}

			// At the first non-whitespace byte of a code-bearing line, update the
			// indent stack so complexity tokens on this line are weighted by their
			// nesting depth. Lines that begin a comment must not move the stack;
			// lines inside a multiline comment/string never reach here in a
			// blank-derived state so they are excluded automatically.
			if Cognitive && needIndent && (currentState == SBlank || currentState == SMulticommentBlank) {
				if tokenType, _, _ := langFeatures.Tokens.Match(fileJob.Content[index:]); tokenType != TSlcomment && tokenType != TMlcomment {
					indent := index - lineStart
					for len(indentStack) > 0 && indent < indentStack[len(indentStack)-1] {
						indentStack = indentStack[:len(indentStack)-1]
					}
					if len(indentStack) == 0 || indent > indentStack[len(indentStack)-1] {
						indentStack = append(indentStack, indent)
					}
					nesting := len(indentStack) - 1
					if nesting < 0 {
						nesting = 0
					}
					fileJob.cognitiveNesting = nesting
					needIndent = false
				}
			}

			switch currentState {
			case SCode:
				if rpgData {
					break
				}
				index, currentState, endString, endComments, ignoreEscape = codeState(
					fileJob,
					index,
					endPoint,
					currentState,
					endString,
					endComments,
					langFeatures,
				)
			case SString:
				index, currentState = stringState(fileJob, index, endPoint, endString, currentState, ignoreEscape, langFeatures.Escape, langFeatures.DoubledQuote, langFeatures.CloserEscapes)
			case SDocString:
				// For a docstring we can either move into blank in which case we count it as a docstring
				// or back into code in which case it should be counted as code
				index, currentState = docStringState(fileJob, index, endPoint, endString, currentState)
			case SMulticomment, SMulticommentCode:
				index, currentState, endString, endComments = commentState(
					fileJob,
					index,
					endPoint,
					currentState,
					endComments,
					endString,
					langFeatures,
				)
			case SComment, SCommentCode:
				// A line comment runs to the end of the line and nothing in it
				// can move the state, so the only byte of it the loop has
				// anything to say about is the newline that ends it. Before
				// this case existed the switch had none for either comment
				// state and every byte of a line comment walked the whole loop
				// body to do nothing at all, which on a tree of LLVM IR was
				// nine tenths of every iteration the loop ran.
				// byteType wants a classification written for every byte
				// of the file, so the skip is only for a plain count.
				if byteType == nil {
					if j := bytes.IndexByte(content[index:endPoint], '\n'); j >= 0 {
						index += j
					} else {
						// endPoint is Bytes-1, so landing on it lands on the
						// last byte of the file and the line-end test below
						// takes it. This is only here to save the iterations
						// between here and there - dropping it answers the
						// same, a byte at a time - but it is the one line that
						// puts index somewhere the walk did not. Were endPoint
						// ever to become len(content), it would jump the loop
						// past its own bound and the count would stop early
						// with no error, so the two have to move together.
						index = endPoint
					}
				}
			case SBlank, SMulticommentBlank:
				// From blank we can move into comment, move into a multiline comment
				// or move into code but we can only do one.
				index, currentState, endString, endComments, ignoreEscape = blankState(
					fileJob,
					index,
					currentState,
					endComments,
					endString,
					langFeatures,
				)
			}

			// Only a state above moves the index or marks the file binary, so
			// both of the checks that follow belong here rather than on the
			// whitespace the loop walked over to get to one.

			// We shouldn't normally need this, but unclosed strings or comments
			// might leave the index past the end of the file when we reach this
			// point.
			if index >= len(content) {
				return false
			}

			// Only check the first 10000 characters for null bytes indicating a binary file
			// and if we find it then we return otherwise carry on and ignore binary markers
			if index < 10000 && fileJob.Binary {
				return false
			}

			curByte = content[index]
		}

		// This means the end of processing the line so calculate the stats according to what state
		// we are currently in
		if curByte == '\n' || index >= endPoint {
			if rpg && fixedColumns && !rpgData && !Complexity && currentState != SComment && fixedRPGDecision(fileJob.Language, content[lineStart:index+1]) {
				fileJob.Complexity++
				fileJob.bumpComplexityLine()
				fileJob.bumpCognitive()
			}
			fileJob.Lines++
			if cobol && formatChanged {
				fixedColumns = nextFixed
			}
			if Cognitive || fixedColumns || rpg || cobol || literate {
				lineStart = index + 1
				needIndent = true
			}
			if fileJob.TrackComplexityLines {
				fileJob.ComplexityLine = append(fileJob.ComplexityLine, 0)
				if Cognitive {
					fileJob.CognitiveLine = append(fileJob.CognitiveLine, 0)
				}
			}

			// Whether this line hands its state to the next one changes for a
			// language that splices, so work out once whether it ends in a splice
			// and let resetLineState answer for both of the branches below.
			spliced := false
			if langFeatures.LineSplice {
				spliced = endsWithLineSplice(fileJob.Content, index)
			}

			if NoLarge && fileJob.Lines >= LargeLineCount {
				// Save memory by unsetting the content as we no longer require it
				fileJob.Content = nil
				return false
			}

			switch currentState {
			case SCode, SString, SCommentCode, SMulticommentCode:
				fileJob.Code++
				if langFeatures.LineSplice {
					currentState = resetLineState(currentState, spliced, ignoreEscape)
				} else {
					currentState = resetState(currentState)
				}
				// A string that the newline closes, such as a Zig \\ line, ends
				// with its line. stringState stops on every newline before it
				// looks for a closer, so it never closes one itself.
				if currentState == SString && len(endString) == 1 && endString[0] == '\n' {
					currentState = SBlank
				}
				if fileJob.Callback != nil {
					if !fileJob.Callback.ProcessLine(fileJob, fileJob.Lines, LINE_CODE) {
						return false
					}
				}
				if Trace {
					// Don't remove the outside if-statements, for performance
					printTraceF("%s line %d ended with state: %d: counted as code", fileJob.Location, fileJob.Lines, currentState)
				}
			case SComment, SMulticomment, SMulticommentBlank:
				fileJob.headerComments.record(fileJob.Code, fileJob.Lines, 1)
				fileJob.Comment++
				if langFeatures.LineSplice {
					currentState = resetLineState(currentState, spliced, ignoreEscape)
				} else {
					currentState = resetState(currentState)
				}
				if fileJob.Callback != nil {
					if !fileJob.Callback.ProcessLine(fileJob, fileJob.Lines, LINE_COMMENT) {
						return false
					}
				}
				if Trace {
					// Same as above
					printTraceF("%s line %d ended with state: %d: counted as comment", fileJob.Location, fileJob.Lines, currentState)
				}
			case SBlank:
				fileJob.Blank++
				if fileJob.Callback != nil {
					if !fileJob.Callback.ProcessLine(fileJob, fileJob.Lines, LINE_BLANK) {
						return false
					}
				}
				if Trace {
					// Same as above
					printTraceF("%s line %d ended with state: %d: counted as blank", fileJob.Location, fileJob.Lines, currentState)
				}
			case SDocString:
				fileJob.headerComments.record(fileJob.Code, fileJob.Lines, 1)
				fileJob.Comment++
				if fileJob.Callback != nil {
					if !fileJob.Callback.ProcessLine(fileJob, fileJob.Lines, LINE_COMMENT) {
						return false
					}
				}
				if Trace {
					// Same as above
					printTraceF("%s line %d ended with state: %d: counted as comment", fileJob.Location, fileJob.Lines, currentState)
				}
			}
			// COBOL literal continuation is indicated on the next source record;
			// it must not hide that record's comment or blank indicator.
			if cobol && currentState == SString {
				currentState = SBlank
			}
		}
	}

	return true
}
