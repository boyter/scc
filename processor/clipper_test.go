// SPDX-License-Identifier: MIT

package processor

import "testing"

func TestClipper(t *testing.T) {
	ProcessConstants()

	for _, tc := range []struct {
		name, content             string
		code, comment, complexity int64
	}{
		{"star opens a comment at the start of a line", "* IF a .AND. b\n   * indented\n\t*joined\n*\nx := 1\n", 1, 4, 0},
		{"star after code multiplies", "x := a * b\nIF a * b > 5 .AND. c\nENDIF\n", 3, 0, 2},
		{"star multiplies on a continued line", "x := a ;\n   * b ; // price\n   * c ; && rate\n   * d\n* comment\n", 4, 1, 0},
		{"semicolon in the comment after a continued line", "x := a ; // price; net\n   * b\n", 2, 0, 0},
		{"semicolon in the comment after a finished line", "x := 1 // done; // old\n* comment\n", 1, 1, 0},
		{"comment ending in a semicolon continues nothing", "* x := a ;\n* y\nx := 1 // done;\n* z\n", 1, 3, 0},
		{"blank and comment lines end a continuation", "x := a ;\n\n* b\ny := a ;\n// c\n* d\n", 2, 3, 0},
		{"star inside a block comment", "/*\n * IF a\n text\n */\nx := 1\n", 1, 4, 0},
		{"note opens a comment in any case", "NOTE IF a\nnote b\nx := 1\n  Note", 1, 3, 0},
		{"note is a word of its own", "notes := 1\nnote_id := 2\nx := note + 1 .OR. y\n", 3, 0, 1},
		{"double ampersand is only a comment", "&& IF a\nx := 1 && IF a .AND. b\n", 1, 1, 0},
		{"lower case keywords", "if a\nelseif b\ndo while c\nfor i := 1 to 2\ncase d\nbegin sequence with e\notherwise // f\n", 7, 0, 7},
		{"upper case keywords", "IF a\nELSEIF b\nDO WHILE c\nFOR i := 1 TO 2\nCASE d\nBEGIN SEQUENCE WITH e\nOTHERWISE // f\n", 7, 0, 7},
		{"mixed case keywords", "If a\nElseIf b\nDo While c\nFor i := 1 To 2\nCase d\nBegin Sequence With e\nOtherwise // f\n", 7, 0, 7},
		{"logical operators", "x := a .AND. b .or. c\ny := (a).And.(b) .OR.;\n   c\n", 3, 0, 4},
		{"code block bars are not an or", "b := {|| x }\n", 1, 0, 0},
		{"backslash does not escape a quote", "p := \"C:\\TEMP\\\"\n// a\nq := 'D:\\'\n// b\n", 2, 2, 0},
		{"backslash escapes a quote in an e string", "p := e\"{\\\"a\\\"\"\n// a\nq := E\"\\\"\"\n// b\n", 2, 2, 0},
		{"BOM, CRLF and no final newline", "\xef\xbb\xbf* a\r\nx := a ;\r\n  * b\r\n*", 2, 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, classify := range []bool{false, true} {
				job := &FileJob{Language: "Clipper", Content: []byte(tc.content), Bytes: int64(len(tc.content)), ClassifyContent: classify}
				CountStats(job)
				if job.Code != tc.code || job.Comment != tc.comment || job.Complexity != tc.complexity {
					t.Errorf("classify=%v: got code=%d comment=%d complexity=%d, want %d/%d/%d",
						classify, job.Code, job.Comment, job.Complexity, tc.code, tc.comment, tc.complexity)
				}
			}
		})
	}
}

func TestOverriddenClipperUsesCustomRules(t *testing.T) {
	clearOverrideFlag(t, "Clipper")
	customOverriddenNames["Clipper"] = true

	_, code, comment, _ := countOne(t, "Clipper", "* not a comment here\n")
	if code != 1 || comment != 0 {
		t.Errorf("name-keyed Clipper rules ignored the override: got code=%d comment=%d, want 1/0", code, comment)
	}
}
