// SPDX-License-Identifier: MIT

package processor

import "testing"

func TestCountStatsPureScriptStrings(t *testing.T) {
	ProcessConstants()

	for _, test := range []struct {
		name    string
		content string
		code    int64
		comment int64
	}{
		{
			name:    "block comment opener in a string",
			content: "module M where\n\nx = \"{-\"\ny = 1\nz = 2\n-- a comment\n",
			code:    4,
			comment: 1,
		},
		{
			name:    "block comment opener in a raw string",
			content: "x = \"\"\"{-\nstill raw\n\"\"\"\ny = 1\n-- a comment\n",
			code:    4,
			comment: 1,
		},
		{
			name:    "raw string holds a double quote and a backslash",
			content: "x = \"\"\"say \"{-\" \\\n\"\"\"\ny = 1\n{- real -}\n",
			code:    3,
			comment: 1,
		},
		{
			name:    "backslash before the closing triple quote",
			content: "x = \"\"\"a\\\"\"\"\ny = 1\n{- a comment -}\n",
			code:    2,
			comment: 1,
		},
		{
			name:    "escaped quote does not end the string",
			content: "x = \"a\\\"{-\"\ny = 1\n-- a comment\n",
			code:    2,
			comment: 1,
		},
		{
			name:    "empty string then code",
			content: "x = \"\" <> \"{-\"\ny = 1\n-- a comment\n",
			code:    2,
			comment: 1,
		},
		{
			name:    "double quote character literal",
			content: "q = '\"'\n-- a comment\nf x' = x'\n{- another -}\n",
			code:    2,
			comment: 2,
		},
		{
			name:    "real nested block comment still works",
			content: "{- outer {- inner -} still -}\nx = 1\n",
			code:    1,
			comment: 1,
		},
	} {
		fileJob := FileJob{Language: "PureScript"}
		fileJob.SetContent(test.content)

		CountStats(&fileJob)

		if fileJob.Code != test.code {
			t.Errorf("%s: expected %d code got %d", test.name, test.code, fileJob.Code)
		}
		if fileJob.Comment != test.comment {
			t.Errorf("%s: expected %d comments got %d", test.name, test.comment, fileJob.Comment)
		}
	}
}
