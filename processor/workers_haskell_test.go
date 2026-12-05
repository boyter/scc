// SPDX-License-Identifier: MIT

package processor

import "testing"

// Haskell had no quotes, so a comment opener inside a string literal opened
// a real comment. "{-" in a string swallowed every line after it up to the
// next -}, or the rest of the file, as comments.
func TestCountStatsHaskellStrings(t *testing.T) {
	ProcessConstants()

	for _, test := range []struct {
		name    string
		content string
		code    int64
		comment int64
	}{
		{
			name:    "block comment opener in a string",
			content: "main = do\n  putStrLn \"{- not a comment\"\n  putStrLn \"hello\"\n  print 1\n-- a comment\n",
			code:    4,
			comment: 1,
		},
		{
			// '"' and '\"' are the double quote character, not the start of
			// a string. A lone ' stays code: it also ends names such as x'.
			name:    "double quote character literals",
			content: "q = '\"'\n-- a comment\ne = '\\\"'\n{- another -}\nf x' = x'\n",
			code:    3,
			comment: 2,
		},
	} {
		fileJob := FileJob{Language: "Haskell"}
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
