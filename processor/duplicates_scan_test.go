// SPDX-License-Identifier: MIT

package processor

import "testing"

func FuzzDuplicateCounts(f *testing.F) {
	fuzzDuplicateCounts(f, false)
}

func FuzzDuplicateCountsNoComplexity(f *testing.F) {
	fuzzDuplicateCounts(f, true)
}

// With duplicate detection on, requesting byte classification still selects
// codeStateSlow. Both scans must agree on all counts and the binary flag.
func fuzzDuplicateCounts(f *testing.F, noComplexity bool) {
	duplicates, complexity := Duplicates, Complexity
	Duplicates, Complexity = true, noComplexity
	ProcessConstants()
	f.Cleanup(func() {
		Duplicates, Complexity = duplicates, complexity
		ProcessConstants()
	})

	seedCounterTransitions(f)
	f.Add([]byte("x\x00y\n"))
	f.Add([]byte("cat <<EOF\n# text\nEOF\n"))
	f.Add([]byte("x.Remove(0) REM comment\r\n"))
	languages := append(counterLanguages(), "BASH", "Batch", "SQL", "Lua", "Perl", "YAML")
	f.Fuzz(func(t *testing.T, content []byte) {
		if len(content) > 64*1024 {
			t.Skip()
		}
		for _, language := range languages {
			job := FileJob{Language: language, Content: content, Bytes: int64(len(content))}
			classified := job
			classified.ClassifyContent = true
			CountStats(&job)
			CountStats(&classified)
			compareCounts(t, language, "duplicate detection with and without classification", job, classified)
		}
	})
}

// Measure counting in memory, excluding the unchanged whole-file hash.
func BenchmarkDuplicateCounts(b *testing.B) {
	previous := Duplicates
	Duplicates = true
	b.Cleanup(func() { Duplicates = previous })
	benchmarkCorpus(b, "C", "SCC_DIFF_C_CORPUS", ".c", false)
}
