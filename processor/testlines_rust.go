// SPDX-License-Identifier: MIT

package processor

import (
	"bytes"
	"unicode/utf8"
)

// Finding the tests a Rust file keeps beside the code they test.
//
// Rust's unit tests live in the file they test, in a module the compiler only
// builds for a test run:
//
//	#[cfg(test)]
//	mod tests {
//	    #[test]
//	    fn adds() { assert_eq!(add(1, 2), 3); }
//	}
//
// No path says any of that, so the file is read for the attributes that mark
// an item as test only, the item each one applies to is measured, and the
// lines of code in it are counted by the same loop that counted the file.
//
// This is a lexer and not a parser. It knows what a comment, a string and a
// character literal look like, which is what it takes to never read an
// attribute or a brace out of one, and it finds the end of an item by counting
// brackets. That is exact for every item that ends in a block or a semicolon,
// which is all of the ones tests are written in.

// rustItemKeywords are the words an item starts with once its visibility is
// out of the way. An attribute in front of one of these applies to something
// that runs to a block or a semicolon. In front of anything else it is on a
// field, an enum variant or a match arm, which ends at a comma.
var rustItemKeywords = map[string]bool{
	"fn":     true,
	"mod":    true,
	"impl":   true,
	"use":    true,
	"struct": true,
	"enum":   true,
	"trait":  true,
	"type":   true,
	"const":  true,
	"static": true,
	"unsafe": true,
	"async":  true,
	"extern": true,
}

// rustInlineTests returns the lines of code a Rust file spends on tests that
// sit in the file itself.
func rustInlineTests(fileJob *FileJob) int64 {
	content := fileJob.Content

	// Every attribute looked for spells the word, so a file without it has
	// nothing to find and is not read a second time.
	if !bytes.Contains(content, []byte("test")) {
		return 0
	}

	var tests int64
	// counted is how far into the file the regions found so far reach. A
	// region is widened to whole lines, so a second test item on the line the
	// first one ended on starts where that one stopped.
	counted := 0

	for i := 0; i < len(content); {
		next := bytes.IndexAny(content[i:], "#/\"'")
		if next < 0 {
			break
		}
		i += next

		if content[i] != '#' {
			i = rustSkipLiteral(content, i)
			continue
		}

		end, inner, isTest := rustAttribute(content, i)
		if !isTest {
			i = end
			continue
		}

		itemEnd := rustItemEnd(content, end, inner)

		start := bytes.LastIndexByte(content[:i], '\n') + 1
		start = max(start, counted)

		// The item is measured to its last byte or to the bracket that closes
		// whatever it sits in, so step back over the white space before that
		// and take the rest of the line the item really ended on.
		stop := itemEnd
		for stop > 0 && isWhitespace(content[stop-1]) {
			stop--
		}
		if newline := bytes.IndexByte(content[stop:], '\n'); newline >= 0 {
			stop += newline + 1
		} else {
			stop = len(content)
		}

		if stop > start {
			tests += countRegionCode(fileJob, content[start:stop])
			counted = stop
		}

		// Carry on from the end of the item and not the end of its line, so
		// a comment or a string opened after it is still read as one.
		i = max(itemEnd, end)
	}

	return tests
}

// rustSkipLiteral returns the index after whatever starts at i: a comment, a
// string, a character literal, or failing all of those the one byte. Called
// only on a slash or a quote, and always moves forward.
func rustSkipLiteral(content []byte, i int) int {
	switch content[i] {
	case '/':
		if i+1 >= len(content) {
			return i + 1
		}

		switch content[i+1] {
		case '/':
			if newline := bytes.IndexByte(content[i:], '\n'); newline >= 0 {
				return i + newline
			}
			return len(content)
		case '*':
			// Block comments nest in Rust.
			depth := 1
			j := i + 2
			for j < len(content) && depth > 0 {
				switch {
				case content[j] == '/' && j+1 < len(content) && content[j+1] == '*':
					depth++
					j += 2
				case content[j] == '*' && j+1 < len(content) && content[j+1] == '/':
					depth--
					j += 2
				default:
					j++
				}
			}
			return j
		}
	case '"':
		if hashes, raw := rustRawPrefix(content, i); raw {
			// A raw string has no escapes and ends on a quote followed by as
			// many hashes as it opened with.
			for j := i + 1; j < len(content); j++ {
				if content[j] != '"' {
					continue
				}
				closed := true
				for h := 1; h <= hashes; h++ {
					if j+h >= len(content) || content[j+h] != '#' {
						closed = false
						break
					}
				}
				if closed {
					return j + hashes + 1
				}
			}
			return len(content)
		}

		for j := i + 1; j < len(content); j++ {
			switch content[j] {
			case '\\':
				j++
			case '"':
				return j + 1
			}
		}
		return len(content)
	case '\'':
		// A character literal, or the tick of a lifetime or a loop label,
		// which opens nothing. '{' and '"' are why this cannot be skipped.
		if i+1 >= len(content) {
			return i + 1
		}

		if content[i+1] == '\\' {
			for j := i + 3; j < len(content) && content[j] != '\n'; j++ {
				if content[j] == '\'' {
					return j + 1
				}
			}
			return i + 1
		}

		_, size := utf8.DecodeRune(content[i+1:])
		if content[i+1] != '\'' && i+1+size < len(content) && content[i+1+size] == '\'' {
			return i + size + 2
		}
	}

	return i + 1
}

// rustRawPrefix reports whether the quote at i opens a raw string, r"..." or
// r#"..."#, and how many hashes it carries. The r and the hashes are behind the
// quote, so they are read backwards from it.
func rustRawPrefix(content []byte, i int) (int, bool) {
	k := i - 1
	for k >= 0 && content[k] == '#' {
		k--
	}
	hashes := i - 1 - k

	if k < 0 || content[k] != 'r' {
		return 0, false
	}

	// br"..." and cr"..." are raw as well. Any other letter in front makes
	// the r the end of a name, and the quote an ordinary one.
	k--
	if k >= 0 && (content[k] == 'b' || content[k] == 'c') {
		k--
	}
	if k >= 0 && rustIdentByte(content[k]) {
		return 0, false
	}

	return hashes, true
}

func rustIdentByte(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b >= utf8.RuneSelf
}

// rustAttribute reads the attribute that starts at the # at i. It returns the
// index after its closing bracket, whether it is an inner attribute, #![...],
// which applies to what it sits in and not what follows it, and whether it
// marks test only code. What is not an attribute at all returns the index
// after the #.
func rustAttribute(content []byte, i int) (end int, inner bool, isTest bool) {
	j := i + 1
	if j < len(content) && content[j] == '!' {
		inner = true
		j++
	}
	if j >= len(content) || content[j] != '[' {
		return i + 1, false, false
	}

	body := j + 1
	depth := 1
	for j = body; j < len(content); {
		switch content[j] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return j + 1, inner, rustAttributeIsTest(content[body:j])
			}
		case '/', '"', '\'':
			j = rustSkipLiteral(content, j)
			continue
		}
		j++
	}

	return len(content), inner, false
}

// rustAttributeIsTest reports whether the body of an attribute, the part
// between its brackets, marks what it is on as test only.
func rustAttributeIsTest(body []byte) bool {
	body = bytes.TrimSpace(body)

	name := body
	var arguments []byte
	if cut := bytes.IndexAny(body, "(= \t\r\n"); cut >= 0 {
		name = body[:cut]
		arguments = body[cut:]
	}

	if string(name) == "cfg" {
		return rustCfgIsTest(arguments)
	}

	// The test attribute of the standard library, and the ones test
	// frameworks put in its place: tokio::test, rstest, wasm_bindgen_test.
	if last := bytes.LastIndex(name, []byte("::")); last >= 0 {
		name = name[last+2:]
	}
	switch string(name) {
	case "test", "rstest", "test_case":
		return true
	}

	return bytes.HasSuffix(name, []byte("_test"))
}

// rustCfgIsTest reports whether the arguments of a cfg attribute, the brackets
// and what is in them, can only be met by a test build. cfg(test) is, and so is
// cfg(all(test, unix)), which needs test and more.
//
// cfg(any(test, feature = "std")) is not. It is how code that ships is also
// made available to the tests, and it is a line of the program whichever way
// it was built. cfg(not(test)) is the code a test build leaves out.
func rustCfgIsTest(arguments []byte) bool {
	open := bytes.IndexByte(arguments, '(')
	closer := bytes.LastIndexByte(arguments, ')')
	if open < 0 || closer < open {
		return false
	}

	isTest, _ := rustCfgPredicate(arguments[open+1:closer], 0)
	return isTest
}

// rustCfgPredicate reads the one predicate at i and returns whether it implies
// test, with the index after it. all() implies test when anything in it does,
// any() when everything in it does, and nothing else can.
func rustCfgPredicate(predicate []byte, i int) (bool, int) {
	for i < len(predicate) && isWhitespace(predicate[i]) {
		i++
	}

	start := i
	for i < len(predicate) && rustIdentByte(predicate[i]) {
		i++
	}
	word := string(predicate[start:i])

	for i < len(predicate) && isWhitespace(predicate[i]) {
		i++
	}

	if i >= len(predicate) {
		return word == "test", i
	}

	switch predicate[i] {
	case '(':
		i++
		// Nothing has failed to imply test yet, which for an any() is the
		// answer so far, and nothing has implied it either.
		every, some := true, false
		for i < len(predicate) && predicate[i] != ')' {
			if predicate[i] == ',' || isWhitespace(predicate[i]) {
				i++
				continue
			}

			implies, next := rustCfgPredicate(predicate, i)
			// What is not a predicate at all is stepped over, so a cfg this
			// does not understand costs a wrong answer and never a hang.
			i = max(next, i+1)
			every = every && implies
			some = some || implies
		}
		if i < len(predicate) {
			i++
		}

		switch word {
		case "all":
			return some, i
		case "any":
			return every && some, i
		}
		return false, i
	case '=':
		// A key and its value, feature = "test", which is never the test
		// predicate whatever the value says.
		i++
		for i < len(predicate) && isWhitespace(predicate[i]) {
			i++
		}
		if i < len(predicate) && predicate[i] == '"' {
			i = rustSkipLiteral(predicate, i)
		}
		return false, i
	case '"':
		return false, rustSkipLiteral(predicate, i)
	}

	return word == "test", i
}

// rustItemEnd returns the index after the item a test attribute applies to,
// reading from the end of the attribute at i.
//
// An outer attribute applies to what follows it. That runs to the brace that
// closes its block, mod tests { ... }, or to a semicolon outside any bracket,
// mod tests; and use super::*;. An attribute on a field, a variant or a match
// arm applies to that alone, which ends at a comma.
//
// An inner attribute applies to whatever it sits in, so everything up to the
// bracket that closes that is test only, and at the top of a file that is all
// of it.
//
// A bracket that closes something opened before the attribute ends the item
// whatever it was, which is what keeps a mistake here inside the block it was
// made in.
func rustItemEnd(content []byte, i int, inner bool) int {
	commaEnds := !inner && !rustStartsItem(content, i)
	depth := 0
	angle := 0

	for i < len(content) {
		switch content[i] {
		case '/', '"', '\'':
			i = rustSkipLiteral(content, i)
			continue
		case '(', '[', '{':
			depth++
		case ')', ']':
			if depth == 0 {
				return i
			}
			depth--
		case '}':
			if depth == 0 {
				return i
			}
			depth--
			if depth == 0 && !inner {
				return i + 1
			}
		case ';':
			if depth == 0 && !inner {
				return i + 1
			}
		case ',':
			// Generic arguments are the one place a comma sits outside every
			// bracket counted here without ending anything, HashMap<K, V>.
			if depth == 0 && angle == 0 && commaEnds {
				return i + 1
			}
		case '<':
			if depth == 0 {
				angle++
			}
		case '>':
			// Not the arrow of a return type or a match arm.
			if depth == 0 && angle > 0 && content[i-1] != '-' && content[i-1] != '=' {
				angle--
			}
		}
		i++
	}

	return len(content)
}

// rustStartsItem reports whether what follows i, past any more attributes,
// comments and a visibility, starts with a word an item starts with.
func rustStartsItem(content []byte, i int) bool {
	seenVisibility := false

	for i < len(content) {
		c := content[i]
		switch {
		case isWhitespace(c):
			i++
		case c == '/':
			next := rustSkipLiteral(content, i)
			if next == i+1 {
				return false
			}
			i = next
		case c == '#':
			end, _, _ := rustAttribute(content, i)
			if end == i+1 {
				return false
			}
			i = end
		case c == '(' && seenVisibility:
			// The scope of a visibility, pub(crate).
			closer := bytes.IndexByte(content[i:], ')')
			if closer < 0 {
				return false
			}
			i += closer + 1
		case rustIdentByte(c):
			j := i
			for j < len(content) && rustIdentByte(content[j]) {
				j++
			}
			word := string(content[i:j])
			if word == "pub" && !seenVisibility {
				seenVisibility = true
				i = j
				continue
			}
			return rustItemKeywords[word]
		default:
			return false
		}
	}

	return false
}
