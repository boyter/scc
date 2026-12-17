// SPDX-License-Identifier: MIT

package processor

// A counter written for TypeScript. It shares the quotes, the postfix checks
// and the regular expression disambiguation of counters_ecmascript.go with
// JavaScript, and differs from it in exactly one place: TypeScript carries
// === and !== as well as == and !=, and those four overlap.
//
// That overlap is the whole of what is interesting here. Everywhere else a
// counter anchors on the rarest byte of a check and reads backwards, because no
// two checks can match at the same place. The equality family can: === holds
// == inside it, and the generic loop resolves that by taking the longest match
// at the first byte and stepping the cursor past what it matched. An anchored
// read cannot see that, so for these four the counter does what the generic
// loop does, at the same position, with the same skip. See tsEqualityToken.
//
// Everything that is not the stop table and the complexity matcher lives in
// counters_shared.go and counters_ecmascript.go.

// tsStop marks every byte the scan has to stop on: the slash of both comment
// forms and of a regex literal, the three quotes, one anchor byte out of every
// complexity check, and the newline and the null that end a line and a file of
// bytes rather than text.
var tsStop = buildTsStop()

// tsStopNoComplexity is tsStop without the bytes that only a complexity check
// is spelled with. It is what a file counted with --no-complexity is scanned
// with, the generic loop leaving the checks out of its trie under the same
// flag.
var tsStopNoComplexity = buildTsStopNoComplexity()

// tsComplexityAnchors is the byte each complexity check of TypeScript is
// stopped on, the postfix three included. It is what the structural conformance
// test holds against tsStop, and it is the written form of the argument in
// buildTsStop.
var tsComplexityAnchors = map[string]byte{
	"for ": 'f', "for(": 'f',
	"if ": 'f', "if(": 'f',
	"switch ": 'w',
	"while ":  'w',
	"else ":   'l',
	"case ":   'c', "case(": 'c',
	"|| ":  '|',
	"&& ":  '&',
	"!= ":  '!',
	"!== ": '!',
	"== ":  '=',
	"=== ": '=',
	"?.":   '?',
	"??":   '?',
	"??=":  '?',
}

// buildTsStop marks the anchor of every complexity check of TypeScript.
//
//	f   if, for      the f of if is read backwards, the f of for forwards
//	w   while, switch
//	l   else
//	c   case
//	|   ||
//	&   &&
//	!   != and !==, matched forwards at the first byte
//	=   == and ===, matched forwards at the first byte
//	?   ?. ?? ??=, the three postfix checks, all spelled with ? first
//
// Each anchor is the rarest byte of its own check, measured over 28MB of the
// TypeScript compiler: f 1.24% against i 3.69% and o 4.02% for if and for,
// w 0.31% against s 3.51% and h 0.98% for switch and while, l 2.28% against e
// at nearly 8% for else, c 2.16% against a 4.01% and s 3.51% for case. The
// operators are already their own rarest byte: & 0.09%, ? 0.12%, | 0.20%,
// = 0.65%, and ! at 0.06% is the rarest byte in the language bar q.
//
// The bytes are chosen so that no check holds the anchor of another check in a
// position where reading back from it can match:
//
//   - while carries the l of else, but else wants an e in front of its l and
//     finds an i.
//   - switch carries the c of case, but case wants a word boundary in front of
//     its c and finds the t of switch.
//   - the second | of || and the second & of && are read as the start of
//     another check and fail, there being no third byte to match.
//
// The equality family is the exception and does not read backwards at all.
func buildTsStop() [256]bool {
	table := buildTsStopNoComplexity()
	for _, b := range []byte{'f', 'w', 'l', 'c', '|', '&', '=', '!', '?'} {
		table[b] = true
	}

	return table
}

func buildTsStopNoComplexity() [256]bool {
	var table [256]bool
	for _, b := range []byte{'/', '"', '\'', '`', '\n', 0} {
		table[b] = true
	}

	return table
}

var tsScanner = newCounterScanner(&tsStop, &tsStopNoComplexity, tsComplexityAnchors)

// tsEqualityToken reports the length of the equality check that begins at
// index, or zero where none does, taking the longest of the four the way the
// trie the generic loop asks does.
//
// The four are == , === , != and !== , each ending in a space. === holds == and
// !== holds != , so the length matters: matching the shorter one and carrying
// on would count the same operator twice.
//
// The bound is the whole content and not endPoint, because the trie the generic
// loop asks is handed content[i:] and reads to the end of the file. A check
// whose trailing space is the very last byte therefore matches for the generic
// loop, and has to match here too. What endPoint governs is only whether the
// caller may step the cursor past it, which is the caller's business.
func tsEqualityToken(content []byte, index int) int {
	if index+2 >= len(content) {
		return 0
	}

	switch content[index] {
	case '!':
		if content[index+1] != '=' {
			return 0
		}
	case '=':
		if content[index+1] != '=' {
			return 0
		}
	default:
		return 0
	}

	if content[index+2] == '=' {
		if index+3 < len(content) && content[index+3] == ' ' {
			return 4
		}

		return 0
	}

	if content[index+2] == ' ' {
		return 3
	}

	return 0
}

// tsComplexityAnchored reports whether a complexity check of TypeScript sits on
// the anchor byte at index, for the checks that are read backwards. The
// equality family is not among them; it is handled where the cursor can be
// moved, since matching it needs the same forward step the generic loop takes.
func tsComplexityAnchored(content []byte, index, floor int) bool {
	switch content[index] {
	case 'f':
		if byteBefore(content, index, floor) == 'i' {
			return wordStartsAt(content, index-1, floor) && cOpens(content, index+1)
		}

		return wordStartsAt(content, index, floor) &&
			hasPrefixAt(content, index+1, floor, "or") && cOpens(content, index+3)
	case 'w':
		if byteBefore(content, index, floor) == 's' {
			return wordStartsAt(content, index-1, floor) &&
				hasPrefixAt(content, index+1, floor, "itch") && spaceOpens(content, index+5)
		}

		return wordStartsAt(content, index, floor) &&
			hasPrefixAt(content, index+1, floor, "hile") && spaceOpens(content, index+5)
	case 'l':
		if byteBefore(content, index, floor) != 'e' {
			return false
		}

		return wordStartsAt(content, index-1, floor) &&
			hasPrefixAt(content, index+1, floor, "se") && spaceOpens(content, index+3)
	case 'c':
		return wordStartsAt(content, index, floor) &&
			hasPrefixAt(content, index+1, floor, "ase") && cOpens(content, index+4)
	case '|':
		return wordStartsAt(content, index, floor) && hasPrefixAt(content, index+1, floor, "| ")
	case '&':
		return wordStartsAt(content, index, floor) && hasPrefixAt(content, index+1, floor, "& ")
	}

	return false
}

// tsAnchorBit gives each anchor byte of TypeScript a bit; tsAnchorPrev[prev]
// holds the bits of every anchor whose first test could still pass with prev in
// front of it. The AND of the two is zero exactly where tsComplexityAnchored
// would have returned false on its own first test, so the code scan can skip
// the call outright where it is zero.
//
// A bit may be cleared ONLY where that first test cannot pass, and where there
// is any doubt it is set: a spare bit costs a call that would have been paid
// anyway, a missing bit silently loses a complexity count. The obligation is
// discharged by enumeration rather than by reading, in
// counters_anchorprev_js_php_ruby_test.go.
//
// Measured over 15,712 files of TypeScript, 27MB reaching the code scan: it
// stops on 12.1% of the bytes it looks at, 61% of those stops are complexity
// anchors, and 98.5% of the anchor stops count nothing. That is 7.2% of every
// byte the code loop reads, spent reaching a call that says no. The byte in
// front settles three quarters of them.
//
// The equality family has no bit and needs none. === holds == inside it, so
// TypeScript matches all four forwards in a switch arm of its own, where the
// cursor can be stepped past what matched; neither = nor ! ever reaches the
// default arm this table stands in front of.
const (
	tsAnchorBitF uint8 = 1 << iota
	tsAnchorBitL
	tsAnchorBitW
	tsAnchorBitC
	tsAnchorBitAmp
	tsAnchorBitPipe
)

var tsAnchorBit = buildTsAnchorBit()

var tsAnchorPrev = buildTsAnchorPrev()

func buildTsAnchorBit() [256]uint8 {
	var table [256]uint8
	table['f'] = tsAnchorBitF
	table['l'] = tsAnchorBitL
	table['w'] = tsAnchorBitW
	table['c'] = tsAnchorBitC
	table['&'] = tsAnchorBitAmp
	table['|'] = tsAnchorBitPipe

	return table
}

func buildTsAnchorPrev() [256]uint8 {
	var table [256]uint8
	for value := range 256 {
		previous := byte(value)
		boundary := !isIdentifierContinue(previous)

		var mask uint8
		// if is read backwards from its f, so an i in front keeps it alive; for is
		// read forwards and wants only a word boundary.
		if previous == 'i' || boundary {
			mask |= tsAnchorBitF
		}
		// else is read backwards from its l and has nothing but the e.
		if previous == 'e' {
			mask |= tsAnchorBitL
		}
		// switch is read backwards from its w, while forwards.
		if previous == 's' || boundary {
			mask |= tsAnchorBitW
		}
		// The rest begin at their anchor and ask only for a word boundary.
		if boundary {
			mask |= tsAnchorBitC | tsAnchorBitAmp | tsAnchorBitPipe
		}
		table[value] = mask
	}

	return table
}

// tsComplexityAtLineStart is tsComplexityAnchored for the first byte of code on
// a line, which has nothing in front of it to read back to. Only the checks
// anchored on their own first byte are looked for here; the rest are anchored
// on a byte the code scan reaches.
//
// The equality family is not here either. A line can open with one, and the
// caller looks for it separately, because a match has to step the cursor past
// what it matched and this reports only whether there was one.
func tsComplexityAtLineStart(content []byte, index, floor int) bool {
	switch content[index] {
	case 'f':
		return hasPrefixAt(content, index+1, floor, "or") && cOpens(content, index+3)
	case 'w':
		return hasPrefixAt(content, index+1, floor, "hile") && spaceOpens(content, index+5)
	case 'c':
		return hasPrefixAt(content, index+1, floor, "ase") && cOpens(content, index+4)
	case '|':
		return hasPrefixAt(content, index+1, floor, "| ")
	case '&':
		return hasPrefixAt(content, index+1, floor, "& ")
	}

	return false
}

// tsBlankState looks at the first byte of content on a line.
func tsBlankState(content []byte, tally *counterTally, index, endPoint, floor int) (int, counterState, []byte) {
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

		// A line can open with a pattern, as in /^a/.test(s), and the token that
		// says so is on a line above. Reading it here rather than leaving it to
		// the code scan is what stops a quote inside that pattern opening a
		// string.
		if end := ecmaSkipRegex(content, index, endPoint, floor); end >= 0 {
			return end, SCode, nil
		}

		return index, SCode, nil
	case '"':
		return index, SString, ecmaDoubleQuote
	case '\'':
		return index, SString, ecmaSingleQuote
	case '`':
		return index, SString, ecmaBacktick
	case '?':
		// Stepped over for the same reason as the equality family below.
		if length := ecmaPostfixToken(content, index); !Complexity && length != 0 {
			if ecmaPostfixCounts(content, index) {
				tally.Complexity++
			}

			return index + length - 1, SCode, nil
		}

		return index, SCode, nil
	case '!', '=':
		// The generic loop counts the check here and steps the cursor past it,
		// so the line-start case has to move the index too. Without the step the
		// code scan would start inside === and read the == that overlaps it as a
		// second check.
		if length := tsEqualityToken(content, index); length != 0 {
			if !Complexity && wordStartsAt(content, index, floor) {
				tally.Complexity++
			}

			return index + length - 1, SCode, nil
		}

		return index, SCode, nil
	}

	if !Complexity && tsComplexityAtLineStart(content, index, floor) {
		tally.Complexity++
	}

	return index, SCode, nil
}

// tsCodeState runs to the end of the line or to whatever token takes it out of
// code.
func tsCodeState(content []byte, tally *counterTally, index, endPoint, floor int, pairs *pairTable, mask *[256]uint8) (int, counterState, []byte) {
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
			if next+1 >= endPoint || tsStopNoComplexity[content[next]] || content[next] == '!' || content[next] == '=' {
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

			// Neither comment opens here, so the slash divides or it opens a
			// pattern. Where it opens one the scan carries on from the byte
			// after the pattern closes, and the quotes and slashes inside it are
			// never read as anything.
			if end := ecmaSkipRegex(content, i, endPoint, floor); end >= 0 {
				i = end
			}
		case '"', '\'', '`':
			// The generic loop tests the byte in front rather than counting the
			// run of them, so a quote behind a backslash opens nothing and the
			// line carries on as code.
			if byteBefore(content, i, floor) == '\\' {
				continue
			}
			quote := content[i : i+1]
			closeAt, state := scanInlineString(content, i, endPoint, floor, quote, false)
			if state == SString {
				return closeAt, state, quote
			}
			i = closeAt
		case '?':
			// Stepped over the same way as the equality family below, so the ?.
			// in a??.5 is not read as a second check. A step to the end falls
			// out of the loop rather than going back to where it matched, the
			// same as the generic loop does for a postfix check.
			if length := ecmaPostfixToken(content, i); length != 0 {
				if ecmaPostfixCounts(content, i) {
					tally.Complexity++
				}

				i += length - 1
			}
		case '!', '=':
			// The equality family, matched forwards at its first byte and
			// stepped over, which is what the generic loop does and the only way
			// to keep === from being counted twice once as itself and once as
			// the == inside it.
			if length := tsEqualityToken(content, i); length != 0 {
				if wordStartsAt(content, i, floor) {
					tally.Complexity++
				}

				// A step to the end falls out of the loop, the same as the
				// generic loop does, so the == inside a === that ends the file
				// is not read again.
				i += length - 1
			}
		default:
			// Reject impossible preceding bytes before calling the full matcher.
			if tsAnchorPrev[byteBefore(content, i, floor)]&tsAnchorBit[curByte] == 0 {
				continue
			}

			if tsComplexityAnchored(content, i, floor) {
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

// countLoopTypeScript stands in for countLoopGeneric where the language is
// TypeScript and none of the extra outputs are wanted. It returns false when it
// ended the count early, the same way the generic loop does.
func countLoopTypeScript(fileJob *FileJob, bomSkip, endPoint int) bool {
	content := fileJob.Content
	pairs, mask := tsScanner.forMode(Complexity)
	floor := bomSkip
	lastByte := int(fileJob.Bytes) - 1

	var tally counterTally

	endQuote := ecmaDoubleQuote
	openQuote := func(quote []byte) {
		if quote != nil {
			endQuote = quote
		}
	}

	step := func(index int, state counterState) (int, counterState) {
		switch state {
		case SCode:
			index, state, quote := tsCodeState(content, &tally, index, endPoint, floor, pairs, mask)
			openQuote(quote)

			return index, state
		case SString:
			return counterStringState(content, index, endPoint, floor, endQuote, false)
		case SComment, SCommentCode:
			if next := bytesIndexNewline(content[index:]); next >= 0 {
				return index + next, state
			}

			return lastByte, state
		case SMulticomment, SMulticommentCode:
			return counterCommentState(content, index, endPoint, state, slashStarClose, &tally)
		default: // SBlank and SMulticommentBlank
			state = SCode
			var quote []byte
			if mask[content[index]] != 0 || content[index] == '!' || content[index] == '=' {
				index, state, quote = tsBlankState(content, &tally, index, endPoint, floor)
			}
			if state == SCode && index+1 < endPoint {
				index, state, quote = tsCodeState(content, &tally, index+1, endPoint, floor, pairs, mask)
			}
			openQuote(quote)

			return index, state
		}
	}

	// TypeScript does not splice lines, so a line hands its state on unchanged.
	return countLoopShared(fileJob, &tally, bomSkip, endPoint, spliceRule{}, step)
}
