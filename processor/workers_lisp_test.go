// SPDX-License-Identifier: MIT

package processor

import "testing"

// Lisp and Scheme had no quotes, so a comment opener inside a string opened a
// real comment: "#|" in a string swallowed the rest of the file. Their
// character literals #\" #\; and #\\ must not open a string or a comment
// either, which Racket, already reading strings, got wrong for #\;.
func TestCountStatsLispFamilyStrings(t *testing.T) {
	ProcessConstants()

	for _, language := range []string{"Lisp", "Scheme", "Racket"} {
		for _, test := range []struct {
			name    string
			content string
			code    int64
			comment int64
		}{
			{"block comment opener in a string", "(define s \"#| not a comment\")\n(display s)\n; a comment\n", 2, 1},
			{"line comment in a multi-line string", "(define s \"first\n; not a comment\")\n; a comment\n", 2, 1},
			{"quote character", "(define q #\\\")\n; a comment\n(define x 1)\n", 2, 1},
			{"semicolon character", "(string #\\; \"first\n; still in the string\")\n; a comment\n", 2, 1},
			{"backslash character", "(string #\\\\ \"x\")\n; a comment\n(define y 2)\n", 2, 1},
			{"escaped quote", "(define s \"\\\"#|\\\"\")\n; a comment\n", 1, 1},
		} {
			t.Run(language+"/"+test.name, func(t *testing.T) {
				job := FileJob{Language: language}
				job.SetContent(test.content)
				CountStats(&job)
				if job.Code != test.code || job.Comment != test.comment {
					t.Errorf("got %d code, %d comments; want %d code, %d comments",
						job.Code, job.Comment, test.code, test.comment)
				}
			})
		}
	}
}
