// SPDX-License-Identifier: MIT

package processor

import (
	"strings"
	"testing"
)

func BenchmarkConcurrentSmallCounter(b *testing.B) {
	previous := SpecialisedCounters
	b.Cleanup(func() { SpecialisedCounters = previous })
	ProcessConstants()
	SpecialisedCounters = true
	LoadLanguageFeature("Java")
	for _, n := range []int{1, 32} {
		line := "if (x) { return \"hello\"; } // test\n"
		data := []byte(strings.Repeat(line, n))
		name := "one-line"
		if n == 32 {
			name = "32-lines"
		}
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					job := FileJob{Content: data, Bytes: int64(len(data)), Language: "Java"}
					CountStats(&job)
					if job.Code != int64(n) {
						b.Errorf("got %d code lines, want %d", job.Code, n)
						return
					}
				}
			})
		})
	}
}
