// SPDX-License-Identifier: MIT

package processor

import "testing"

// Emacs Lisp had no quotes, so a line of a multi-line string that starts with
// ; was counted as a comment, as in Emacs's own initial-scratch-message. Its
// character literals ?" ?; and ?\; must not open a string or a comment. A
// complexity check spelled inside a string is not one either.
func TestCountStatsEmacsLispStrings(t *testing.T) {
	ProcessConstants()

	for _, test := range []struct {
		name    string
		content string
		code    int64
		comment int64
	}{
		{"line comment in a multi-line string", "(setq msg \"\\\n;; not a comment\n;; nor this\n\")\n; a comment\n", 4, 1},
		{"quote character", "(insert ?\")\n; a comment\n(setq x \"y\")\n", 2, 1},
		{"escaped quote character", "(insert ?\\\")\n; a comment\n(setq x \"y\")\n", 2, 1},
		{"semicolon character", "(list ?; \"first\n; still in the string\")\n; a comment\n", 2, 1},
		{"escaped semicolon character", "(list ?\\; \"first\n; still in the string\")\n; a comment\n", 2, 1},
		{"escaped quote in a string", "(setq s \"\\\"\n; still in the string\")\n; a comment\n", 2, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			job := FileJob{Language: "Emacs Lisp"}
			job.SetContent(test.content)
			CountStats(&job)
			if job.Code != test.code || job.Comment != test.comment {
				t.Errorf("got %d code, %d comments; want %d code, %d comments",
					job.Code, job.Comment, test.code, test.comment)
			}
		})
	}
}

func TestCountStatsEmacsLispComplexityInString(t *testing.T) {
	ProcessConstants()

	job := FileJob{Language: "Emacs Lisp"}
	job.SetContent("(message \"if \")\n")
	CountStats(&job)
	if job.Complexity != 0 {
		t.Errorf("got complexity %d; want 0", job.Complexity)
	}
}
