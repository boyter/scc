// SPDX-License-Identifier: MIT

package processor

import "testing"

func TestCountStatsClojureReaderStrings(t *testing.T) {
	ProcessConstants()
	for _, language := range []string{"Clojure", "ClojureScript"} {
		for _, test := range []struct {
			name    string
			content string
			code    int64
			comment int64
		}{
			{"multiline", "(def text \"first\n; text, not a comment\")\n; comment\n", 2, 1},
			{"quote character", "(def quote-char \\\")\n; comment\n", 1, 1},
			{"semicolon character", "(str \\; \"first\n; still in the string\")\n", 2, 0},
			{"backslash before comment", "(str \\\\; a comment containing \"\n  \"x\")\n; comment\n", 2, 1},
			{"escaped quote", "(def text \"\\\"quoted\\\"\")\n; comment\n", 1, 1},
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
