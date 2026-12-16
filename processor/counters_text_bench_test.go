// SPDX-License-Identifier: MIT

package processor

import (
	"bytes"
	"strings"
	"testing"
)

func BenchmarkTextLines(b *testing.B) {
	for _, tc := range []struct{ name, line string }{
		{"Short", "dictionary\n"},
		{"CRLF", "dictionary\r\n"},
		{"Prose", "A longer line of prose with blank lines between paragraphs.\n\n"},
		{"Indented", "        \"a\": 1,\n"},
		{"Spaces", strings.Repeat(" ", 1024)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			content := bytes.Repeat([]byte(tc.line), 1<<20/len(tc.line))
			b.SetBytes(int64(len(content)))
			for b.Loop() {
				job := FileJob{Content: content, Bytes: int64(len(content))}
				countLoopNoTokens(&job, 0, len(content)-1)
			}
		})
	}
}
