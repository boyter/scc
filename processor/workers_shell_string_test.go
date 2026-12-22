// SPDX-License-Identifier: MIT

package processor

import "testing"

// A backslash inside single quotes is just a backslash to a POSIX shell, so the
// quote after it closes the string. Read as an escape it kept the string open
// and counted the comments below as code. Only $'...' has escapes.
func TestCountStatsShellSingleQuotes(t *testing.T) {
	for _, language := range []string{"Shell", "BASH", "Korn Shell", "Zsh"} {
		for _, test := range []struct {
			name          string
			content       string
			code, comment int64
		}{
			{"lone backslash", "tr '\\' / <in\n# c\n# d\necho 'done'\n", 2, 2},
			{"backslash at the end", "dir='C:\\temp\\'\n# c\necho \"$dir\"\n", 2, 1},
			{"two backslashes", "sep='\\\\'\n# c\n", 1, 1},
			{"escaped quote between strings", "echo 'it'\\''s'\n# c\n", 1, 1},
			{"backslash before an escaped quote", "echo 'a\\'\\''b'\n# c\n", 1, 1},
			{"string over two lines", "awk '{ print \"\\\\\" }\n# still awk \\'\n# c\n", 2, 1},
			{"escaped quote in an ANSI-C string", "echo $'it\\'s'\n# c\n", 1, 1},
			{"escaped backslash in an ANSI-C string", "IFS=$'\\\\'\n# c\n", 1, 1},
			{"escaped dollar before a string", "echo \\$'a\\'\n# c\n", 1, 1},
			{"double quotes keep their escapes", "echo \"it's \\\"\n# not a comment\"\n# c\n", 2, 1},
		} {
			t.Run(language+"/"+test.name, func(t *testing.T) {
				_, code, comment, _ := countOne(t, language, test.content)
				if code != test.code || comment != test.comment {
					t.Errorf("got code=%d comment=%d, want code=%d comment=%d", code, comment, test.code, test.comment)
				}
			})
		}
	}
}
