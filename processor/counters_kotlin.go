// SPDX-License-Identifier: MIT

package processor

// A counter written for Kotlin, on the same terms as the others: it must agree
// with the generic loop to the line, and where the two differ the generic one
// is right by definition.
//
// Kotlin is Java with two differences that matter here. It spells its multi-way
// branch when rather than switch, and its block comments nest, so /* a /* b */
// still runs until a second closer. The nesting is the shared comment state's
// job; this file is the stop table and the matcher.
//
// Three quotes with the ordinary backslash escape: the plain ", the ' of a
// character literal, and the backtick that wraps an identifier, which is there
// so the apostrophe in a name like `it doesn't crash` does not open a character
// literal. And the raw string, which opens and closes with three of the plain
// quote and has no escape at all, so a backslash in front of its closer does not
// carry it on and a run of more than three quotes closes on the last three.
//
// Everything that is not the stop table and the complexity matcher lives in
// counters_shared.go.

// kotlinStop marks every byte the scan has to stop on: the slash of both
// comment forms, the three quote bytes, one anchor byte out of every complexity
// check, and the newline and the null that end a line and a file of bytes
// rather than text.
var kotlinStop = buildKotlinStop()

// kotlinStopNoComplexity is kotlinStop without the bytes that only a complexity
// check is spelled with. It is what a file counted with --no-complexity is
// scanned with, the generic loop leaving the checks out of its trie under the
// same flag.
var kotlinStopNoComplexity = buildKotlinStopNoComplexity()

// The quotes of Kotlin, held here so the shared string state is handed a slice
// rather than building one per string.
var (
	kotlinDoubleQuote = []byte{'"'}
	kotlinSingleQuote = []byte{'\''}
	kotlinBacktick    = []byte{'`'}
	kotlinRawQuote    = []byte(`"""`)
)

// kotlinComplexityAnchors is the byte each complexity check of Kotlin is
// stopped on. It is what the structural conformance test holds against
// kotlinStop, and it is the written form of the argument in buildKotlinStop.
var kotlinComplexityAnchors = map[string]byte{
	"for ": 'f', "for(": 'f',
	"if ": 'f', "if(": 'f',
	"finally ": 'f', "finally{": 'f',
	"when ": 'w', "when(": 'w',
	"while ": 'w', "while(": 'w',
	"else ": 'l', "else{": 'l',
	"try ": 'y', "try{": 'y',
	"catch ": 'h', "catch(": 'h',
	"|| ": '|',
	"&& ": '&',
	"!= ": '=',
	"== ": '=',
}

// buildKotlinStop marks the anchor of every complexity check of Kotlin.
//
//	f   if, for, finally   the f of if is read backwards, the other two forwards
//	w   when, while        told apart forwards, on the byte after their shared wh
//	l   else
//	y   try
//	h   catch
//	|   ||
//	&   &&
//	=   ==, and the = of != read backwards, so ! is not needed at all
//
// Each anchor is the rarest byte of its own check. Measured over 10.0MB of
// Kotlin, w is 0.42% of all bytes against i at 3.68% and e at 7.64%; y is 0.71%
// against t at 5.72%; f is 0.88% against i at 3.68% and o at 3.46%; h is 1.16%
// against c at 2.11% and a at 4.37%; l is 2.88% against e at 7.64%.
//
// The bytes are chosen so that no check holds the anchor of another check in a
// position where reading back from it can match, which is what lets the scan
// carry on through a matched token rather than stepping over it the way the
// generic loop does:
//
//   - finally carries two l and a y, but else wants an e in front of its l and
//     finds an a and then an l, and try wants an r in front of its y and finds
//     an l.
//   - when and while both carry an h, but catch wants the four bytes catc in
//     front of its h and finds neither.
//   - while carries an l, but else wants an e in front of it and finds an i.
//
// So the scan never counts a check twice and never counts one that is not
// there.
func buildKotlinStop() [256]bool {
	table := buildKotlinStopNoComplexity()
	for _, b := range []byte{'f', 'w', 'l', 'y', 'h', '|', '&', '='} {
		table[b] = true
	}

	return table
}

func buildKotlinStopNoComplexity() [256]bool {
	var table [256]bool
	for _, b := range []byte{'/', '"', '\'', '`', '\n', 0} {
		table[b] = true
	}

	return table
}

var kotlinScanner = newCounterScanner(&kotlinStop, &kotlinStopNoComplexity, kotlinComplexityAnchors)

// kotlinComplexityAnchored reports whether a complexity check of Kotlin sits on
// the anchor byte at index, which is what kotlinStop stopped the scan on.
//
// Where the anchor is not the first byte of the check the bytes in front of it
// are read back, and the word boundary is tested at the front of the check
// rather than at the anchor. A check can never begin before a quote, a slash or
// a newline, since none of those is a byte any check of Kotlin is spelled with,
// so reading back never crosses out of the code the scan is in. Nor can it read
// in front of the region the counter owns, every backwards read being clamped
// to floor.
func kotlinComplexityAnchored(content []byte, index, floor int) bool {
	switch content[index] {
	case 'f':
		if byteBefore(content, index, floor) == 'i' {
			return wordStartsAt(content, index-1, floor) && cOpens(content, index+1)
		}
		if !wordStartsAt(content, index, floor) {
			return false
		}

		return (hasPrefixAt(content, index+1, floor, "or") && cOpens(content, index+3)) ||
			(hasPrefixAt(content, index+1, floor, "inally") && braceOpens(content, index+7))
	case 'w':
		if !wordStartsAt(content, index, floor) {
			return false
		}

		// when and while share their first two bytes and part on the third.
		return (hasPrefixAt(content, index+1, floor, "hen") && cOpens(content, index+4)) ||
			(hasPrefixAt(content, index+1, floor, "hile") && cOpens(content, index+5))
	case 'l':
		if byteBefore(content, index, floor) != 'e' {
			return false
		}

		return wordStartsAt(content, index-1, floor) &&
			hasPrefixAt(content, index+1, floor, "se") && braceOpens(content, index+3)
	case 'y':
		if byteBefore(content, index, floor) != 'r' {
			return false
		}

		return wordStartsAt(content, index-2, floor) &&
			hasPrefixAt(content, index-2, floor, "try") && braceOpens(content, index+1)
	case 'h':
		return wordStartsAt(content, index-4, floor) &&
			hasPrefixAt(content, index-4, floor, "catch") && cOpens(content, index+1)
	case '=':
		if b := byteBefore(content, index, floor); b != '=' && b != '!' {
			return false
		}

		return wordStartsAt(content, index-1, floor) &&
			index+1 < len(content) && content[index+1] == ' '
	case '|':
		return wordStartsAt(content, index, floor) && hasPrefixAt(content, index+1, floor, "| ")
	case '&':
		return wordStartsAt(content, index, floor) && hasPrefixAt(content, index+1, floor, "& ")
	}

	return false
}

// kotlinComplexityAtLineStart is kotlinComplexityAnchored for the first byte of
// code on a line, which has nothing in front of it to read back to. Only the
// checks anchored on their own first byte are looked for here; the rest are
// anchored on a byte the code scan reaches, since that begins on the byte after
// this one and no check that is anchored on its first byte holds an anchor of
// its own anywhere else that can match.
//
// Nothing carries a word into the first byte of code on a line — whitespace or
// the slash of a closed block comment is all that can sit in front of it — so
// the word boundary needs no test.
//
// This is not an optimisation that can be left out. Without it for, finally,
// when, while, || and && are never counted when they open a line, and it is the
// reason the backwards reads above can be written as reads rather than as
// searches. The two are one thing.
func kotlinComplexityAtLineStart(content []byte, index, floor int) bool {
	switch content[index] {
	case 'f':
		return (hasPrefixAt(content, index+1, floor, "or") && cOpens(content, index+3)) ||
			(hasPrefixAt(content, index+1, floor, "inally") && braceOpens(content, index+7))
	case 'w':
		return (hasPrefixAt(content, index+1, floor, "hen") && cOpens(content, index+4)) ||
			(hasPrefixAt(content, index+1, floor, "hile") && cOpens(content, index+5))
	case '|':
		return hasPrefixAt(content, index+1, floor, "| ")
	case '&':
		return hasPrefixAt(content, index+1, floor, "& ")
	}

	return false
}

// kotlinRawAt reports whether the quote at index opens a raw string, which is
// three of them in a row. The generic loop takes the longest quote it can match,
// and does not test what sits in front of one of three bytes for an escape,
// since the byte it tests is the second quote of the three.
func kotlinRawAt(content []byte, index int) bool {
	return index+2 < len(content) && content[index+1] == '"' && content[index+2] == '"'
}

// kotlinBlankState looks at the first byte of content on a line.
func kotlinBlankState(content []byte, tally *counterTally, index, floor int) (int, counterState, []byte) {
	switch content[index] {
	case '/':
		if index+1 < len(content) {
			switch content[index+1] {
			case '/':
				return index, SComment, nil
			case '*':
				return index + 1, SMulticomment, nil
			}
		}
	case '"':
		// The cursor is left on the last quote of the three, so the scan begins
		// after them rather than reading the second as closing an empty string.
		if kotlinRawAt(content, index) {
			return index + 2, SString, kotlinRawQuote
		}

		return index, SString, kotlinDoubleQuote
	case '\'':
		return index, SString, kotlinSingleQuote
	case '`':
		return index, SString, kotlinBacktick
	}

	if !Complexity && kotlinComplexityAtLineStart(content, index, floor) {
		tally.Complexity++
	}

	return index, SCode, nil
}

// kotlinAnchorBit gives each anchor byte of Kotlin a bit; kotlinAnchorPrev[prev]
// holds the bits of every anchor whose first test could still pass with prev in
// front of it. The AND of the two is zero exactly where kotlinComplexityAnchored
// would have returned false on its own first test, so a zero skips a call that
// could only have said no.
//
// The table is a conservative superset: a bit that need not be set costs a call
// that would have been paid anyway, while a bit wrongly cleared loses a count.
// TestAnchorPrefilterIsConservative holds every cleared pair to being a pair the
// function really does reject, over all 256 bytes and every anchor.
const (
	kotlinAnchorBitF uint8 = 1 << iota
	kotlinAnchorBitW
	kotlinAnchorBitL
	kotlinAnchorBitY
	kotlinAnchorBitH
	kotlinAnchorBitEq
	kotlinAnchorBitPipe
	kotlinAnchorBitAmp
)

var kotlinAnchorBit = buildKotlinAnchorBit()

var kotlinAnchorPrev = buildKotlinAnchorPrev()

func buildKotlinAnchorBit() [256]uint8 {
	var table [256]uint8
	table['f'] = kotlinAnchorBitF
	table['w'] = kotlinAnchorBitW
	table['l'] = kotlinAnchorBitL
	table['y'] = kotlinAnchorBitY
	table['h'] = kotlinAnchorBitH
	table['='] = kotlinAnchorBitEq
	table['|'] = kotlinAnchorBitPipe
	table['&'] = kotlinAnchorBitAmp

	return table
}

func buildKotlinAnchorPrev() [256]uint8 {
	var table [256]uint8
	for value := range 256 {
		previous := byte(value)
		boundary := !isIdentifierContinue(previous)

		var mask uint8
		// if reads its f backwards over the i, so an i in front keeps it; every
		// other check anchored on f is read forwards from a word boundary.
		if previous == 'i' || boundary {
			mask |= kotlinAnchorBitF
		}
		// else, whose l is read back over the e.
		if previous == 'e' {
			mask |= kotlinAnchorBitL
		}
		// try, whose y is read back over the r.
		if previous == 'r' {
			mask |= kotlinAnchorBitY
		}
		// catch, whose h is read back over catc, so the byte in front of the
		// anchor is the second c and nothing else.
		if previous == 'c' {
			mask |= kotlinAnchorBitH
		}
		// == and != are both read back over their first byte.
		if previous == '=' || previous == '!' {
			mask |= kotlinAnchorBitEq
		}
		// when, while, || and && all begin on the byte they are anchored on,
		// so for all four the word boundary is the whole of the first test.
		// Kotlin's w is here rather than with the backwards reads because
		// unlike the rest of the family it carries no switch.
		if boundary {
			mask |= kotlinAnchorBitW | kotlinAnchorBitPipe | kotlinAnchorBitAmp
		}
		table[value] = mask
	}

	return table
}

// kotlinCodeState runs to the end of the line or to whatever token takes it out
// of code.
func kotlinCodeState(content []byte, tally *counterTally, index, endPoint, floor int, pairs *pairTable, mask *[256]uint8) (int, counterState, []byte) {
	if endPoint > len(content) {
		endPoint--
	}

	for i := index; i < endPoint; i++ {
		var at int
		if pairs == nil {
			at = scanToStop(content, i, endPoint, mask)
		} else {
			at = pairs.scan(content, i, endPoint, mask)
		}
		if at < 0 {
			break
		}
		i = at
		curByte := content[i]

		switch curByte {
		case '\n':
			next := skipBlankRun(content, i, endPoint)
			if next+1 >= endPoint || kotlinStopNoComplexity[content[next]] {
				return i, SCode, nil
			}
			tally.Lines++
			tally.Code++
			i = next - 1
			continue
		case 0:
			if isBinary(i, curByte) {
				tally.Binary = true
				return i, SCode, nil
			}
		case '/':
			if i+1 < len(content) {
				switch content[i+1] {
				case '/':
					return i, SCommentCode, nil
				case '*':
					return i + 1, SMulticommentCode, nil
				}
			}
		case '"', '\'', '`':
			if curByte == '"' && kotlinRawAt(content, i) {
				return i + 2, SString, kotlinRawQuote
			}

			// The generic loop tests the byte in front rather than counting the
			// run of them, so a quote behind a backslash opens nothing and the
			// line carries on as code. A quote on the floor has nothing in front
			// of it and so is not escaped; the state machine cannot reach here
			// on it, having started blank, but the check does not depend on that
			// holding.
			if byteBefore(content, i, floor) == '\\' {
				continue
			}
			quote := content[i : i+1]
			closeAt, state := scanInlineString(content, i, endPoint, floor, quote, false)
			if state == SString {
				return closeAt, state, quote
			}
			i = closeAt
		default:
			// Reject impossible preceding bytes before calling the full matcher.
			if kotlinAnchorPrev[byteBefore(content, i, floor)]&kotlinAnchorBit[curByte] == 0 {
				continue
			}

			if kotlinComplexityAnchored(content, i, floor) {
				tally.Complexity++
			}
		}
	}

	// The generic loop leaves the cursor on the last byte it looked at, which is
	// the one before endPoint when it got that far.
	if index < endPoint {
		return endPoint - 1, SCode, nil
	}

	return index, SCode, nil
}

// countLoopKotlin stands in for countLoopGeneric where the language is Kotlin
// and none of the extra outputs are wanted. It returns false when it ended the
// count early, the same way the generic loop does.
func countLoopKotlin(fileJob *FileJob, bomSkip, endPoint int) bool {
	content := fileJob.Content
	pairs, mask := kotlinScanner.forMode(Complexity)
	floor := bomSkip
	lastByte := int(fileJob.Bytes) - 1

	var tally counterTally

	// How deep the block comment the scan is inside runs. Kotlin nests them, so a
	// comment left open at the end of a line is open to a depth the next line
	// has to know; the generic loop keeps the same count in endComments.
	commentDepth := 1

	// The quote the string state is looking for, and whether it is the raw one,
	// which has no escape. Kotlin has four and the code and blank states say
	// which one opened, so both are carried across calls. The states hand back a
	// quote only when they opened a string, and anything else leaves the last
	// one in place.
	endQuote := kotlinDoubleQuote
	rawString := false
	openQuote := func(quote []byte) {
		if quote != nil {
			endQuote = quote
			rawString = len(quote) == len(kotlinRawQuote)
		}
	}

	step := func(index int, state counterState) (int, counterState) {
		switch state {
		case SCode:
			index, state, quote := kotlinCodeState(content, &tally, index, endPoint, floor, pairs, mask)
			openQuote(quote)
			if state == SMulticommentCode {
				commentDepth = 1
			}

			return index, state
		case SString:
			return counterStringState(content, index, endPoint, floor, endQuote, rawString)
		case SComment, SCommentCode:
			// Nothing inside a line comment can change the state, so the rest of
			// the line is of no interest and IndexByte finds where it ends a
			// vector at a time rather than a byte.
			if next := bytesIndexNewline(content[index:]); next >= 0 {
				return index + next, state
			}

			return lastByte, state
		case SMulticomment, SMulticommentCode:
			// Kotlin nests its block comments, so the closer that ends this one is
			// the one that brings the depth back to zero.
			index, state, commentDepth = counterNestedCommentState(content, index, endPoint, state, slashStarOpen, slashStarClose, commentDepth)

			return index, state
		default: // SBlank and SMulticommentBlank
			state = SCode
			var quote []byte
			if mask[content[index]] != 0 {
				index, state, quote = kotlinBlankState(content, &tally, index, floor)
			}
			if state == SCode && index+1 < endPoint {
				index, state, quote = kotlinCodeState(content, &tally, index+1, endPoint, floor, pairs, mask)
			}
			openQuote(quote)
			if state == SMulticomment || state == SMulticommentCode {
				commentDepth = 1
			}

			return index, state
		}
	}

	// Kotlin does not splice lines, so a line hands its state on unchanged.
	return countLoopShared(fileJob, &tally, bomSkip, endPoint, spliceRule{}, step)
}
